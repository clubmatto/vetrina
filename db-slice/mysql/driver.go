package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/slice"
	"matto.club/vetrina/db-slice/transfer"
	"matto.club/vetrina/schema"
)

// sampleSeedMask keeps the recorded seed in MySQL's RAND argument range.
const sampleSeedMask = 0xffffffff

type mysqlDriver struct{}

func (mysqlDriver) Name() string { return "mysql" }

func (mysqlDriver) Session(ctx context.Context, conn *sql.Conn, _ transfer.ExportOptions) error {
	if _, err := conn.ExecContext(ctx, "SET time_zone = '+00:00'"); err != nil {
		return fmt.Errorf("set session time zone: %w", err)
	}

	return nil
}

func (mysqlDriver) PortableColumn(column schema.Column) (bundle.Column, error) {
	return mysqlPortableColumn(column)
}

func (mysqlDriver) PortableValue(column bundle.Column, value any) (any, error) {
	return mysqlPortableValue(column, value)
}

func (mysqlDriver) Cursor(cat *schema.Catalog, table *schema.Table) ([]string, error) {
	if primary := cat.PrimaryKey(table.Key()); len(primary) > 0 {
		return primary, nil
	}

	byName := make(map[string]schema.Column, len(table.Columns))
	for _, column := range table.Columns {
		byName[column.Name] = column
	}

	for _, index := range table.Indexes {
		if !index.Unique || len(index.Columns) == 0 {
			continue
		}

		usable := true
		for _, name := range index.Columns {
			column, ok := byName[name]
			if !ok || column.Nullable {
				usable = false

				break
			}
		}
		if usable {
			return index.Columns, nil
		}
	}

	return nil, nil
}

func (mysqlDriver) CreateKeyTable(ctx context.Context, conn *sql.Conn,
	table string, columns []schema.Column,
) error {
	parts := make([]string, 0, len(columns)+1)
	names := make([]string, len(columns))

	for i, column := range columns {
		names[i] = column.Name
		parts = append(parts, fmt.Sprintf("%s %s",
			quoteIdentifier(column.Name), column.Type))
	}

	parts = append(parts, "PRIMARY KEY ("+quotedList(names)+")")

	query := fmt.Sprintf("CREATE TEMPORARY TABLE %s (%s)",
		quoteIdentifier(table), strings.Join(parts, ", "))

	if _, err := conn.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create key table: %w", err)
	}

	return nil
}

func (mysqlDriver) InsertKeys(ctx context.Context, exec transfer.Execer,
	table string, columns []schema.Column, rows [][]any,
) error {
	names := make([]string, len(columns))
	for i, column := range columns {
		names[i] = quoteIdentifier(column.Name)
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES ",
		quoteIdentifier(table), strings.Join(names, ", "))

	args := make([]any, 0, len(rows)*len(columns))
	values := make([]string, 0, len(rows))

	for _, key := range rows {
		placeholders := make([]string, len(key))
		for i, value := range key {
			args = append(args, value)
			placeholders[i] = "?"
		}

		values = append(values, "("+strings.Join(placeholders, ", ")+")")
	}

	query += strings.Join(values, ", ") +
		" ON DUPLICATE KEY UPDATE " + names[0] + " = " + names[0]

	if _, err := exec.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("fill keys: %w", err)
	}

	return nil
}

func (mysqlDriver) TableOptions(ctx context.Context, conn *sql.Conn, table *schema.Table) (string, error) {
	var name, create string

	query := "SHOW CREATE TABLE " + quoteTable(table.Key())
	if err := conn.QueryRowContext(ctx, query).Scan(&name, &create); err != nil {
		return "", fmt.Errorf("read table options for %q: %w", table.Key(), err)
	}

	return tableOptions(create)
}

//nolint:cyclop // The paging loop and its cursor state live together.
func (mysqlDriver) ReadTable(ctx context.Context, conn *sql.Conn,
	plan *transfer.ReadPlan, sink transfer.RowSink,
) error {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("start transaction for %q: %w", plan.Table.Key, err)
	}
	defer func() { _ = tx.Rollback() }()

	var cursor []any

	for {
		query, args, names := mysqlReadQuery(plan, cursor)

		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("read %q: %w", plan.Table.Key, err)
		}

		count, last, err := mysqlWriteChunk(ctx, plan, sink, names, rows)
		closeErr := rows.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return fmt.Errorf("close rows of %q: %w", plan.Table.Key, closeErr)
		}

		if err := sink.Flush(ctx, tx); err != nil {
			return err
		}

		if len(plan.Table.Cursor) == 0 || count < plan.Chunk {
			break
		}
		if len(last) == 0 {
			return fmt.Errorf("read %q: pagination made no progress", plan.Table.Key)
		}

		cursor = last
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %q: %w", plan.Table.Key, err)
	}

	return nil
}

func mysqlReadQuery(plan *transfer.ReadPlan, cursor []any) (string, []any, []string) {
	table := plan.Table
	selected := make([]string, 0, len(table.Read)+len(table.Cursor))
	names := make([]string, 0, len(table.Read)+len(table.Cursor))
	seen := make(map[string]bool, len(table.Read)+len(table.Cursor))

	for _, name := range table.Cursor {
		selected = append(selected, "t."+quoteIdentifier(name))
		names = append(names, name)
		seen[name] = true
	}

	for _, name := range table.Read {
		if seen[name] {
			continue
		}

		selected = append(selected, "t."+quoteIdentifier(name))
		names = append(names, name)
	}

	where, args := mysqlReadFilter(plan)
	if len(cursor) > 0 {
		where = append(where, mysqlCursorFilter(table, len(args)))
		args = append(args, cursor...)
	}

	if plan.Sample < slice.FullSample && table.Role == closure.RoleRoot {
		args = append(args, float64(plan.Sample)/float64(slice.FullSample))
		where = append(where, fmt.Sprintf("RAND(%d) < ?", uint32(plan.Seed)&sampleSeedMask))
	}

	query := "SELECT " + strings.Join(selected, ", ") +
		" FROM " + quoteTable(table.Key) + " AS t"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}

	if len(table.Cursor) > 0 {
		query += " ORDER BY " + mysqlOrderBy(table)
		query += fmt.Sprintf(" LIMIT %d", plan.Chunk)
	}

	return query, args, names
}

func mysqlReadFilter(plan *transfer.ReadPlan) ([]string, []any) {
	switch plan.Table.Role {
	case closure.RoleRoot:
		if plan.Table.RootPredicate != "" {
			return []string{"(" + plan.Table.RootPredicate + ")"}, nil
		}

		return nil, nil
	case closure.RoleReference:
		return nil, nil
	}

	clauses := mysqlEdgeClauses(plan)
	if len(clauses) == 0 {
		return nil, nil
	}

	return []string{"(" + strings.Join(clauses, " OR ") + ")"}, nil
}

func mysqlEdgeClauses(plan *transfer.ReadPlan) []string {
	edges := plan.Table.Entry
	target := func(e *transfer.Edge) []string { return e.ChildColumns }

	if plan.Table.Role == closure.RoleParent {
		edges = plan.Table.Incoming
		target = func(e *transfer.Edge) []string { return e.ParentColumns }
	}

	clauses := make([]string, 0, len(edges))
	for _, index := range edges {
		e := plan.Edges[index]
		conditions := make([]string, 0, len(target(e)))
		for i, name := range target(e) {
			conditions = append(conditions, fmt.Sprintf("k.%s = t.%s",
				quoteIdentifier(e.ParentColumns[i]), quoteIdentifier(name)))
		}

		clauses = append(clauses, fmt.Sprintf("EXISTS (SELECT 1 FROM %s AS k WHERE %s)",
			quoteIdentifier(e.Table), strings.Join(conditions, " AND ")))
	}

	return clauses
}

func mysqlCursorFilter(table *transfer.TablePlan, offset int) string {
	if len(table.Cursor) == 1 {
		return fmt.Sprintf("t.%s > ?", quoteIdentifier(table.Cursor[0]))
	}

	placeholders := make([]string, len(table.Cursor))
	for i := range placeholders {
		placeholders[i] = "?"
	}

	return fmt.Sprintf("(t.%s) > (%s)",
		quotedList(table.Cursor), strings.Join(placeholders, ", "))
}

func mysqlOrderBy(table *transfer.TablePlan) string {
	columns := make([]string, len(table.Cursor))
	for i, name := range table.Cursor {
		columns[i] = "t." + quoteIdentifier(name)
	}

	return strings.Join(columns, ", ")
}

func mysqlWriteChunk(ctx context.Context, plan *transfer.ReadPlan, sink transfer.RowSink,
	names []string, rows *sql.Rows,
) (int, []any, error) {
	destinations := make([]any, len(names))
	pointers := make([]any, len(destinations))
	for i := range destinations {
		pointers[i] = &destinations[i]
	}

	count := 0
	var cursor []any

	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return 0, nil, fmt.Errorf("scan %q: %w", plan.Table.Key, err)
		}

		if len(plan.Table.Cursor) > 0 {
			cursor = make([]any, len(plan.Table.Cursor))
			for i := range plan.Table.Cursor {
				cursor[i] = cloneValue(destinations[i])
			}
		}

		values := make(map[string]any, len(names))
		for i, name := range names {
			values[name] = cloneValue(destinations[i])
		}

		if err := sink.Write(ctx, values); err != nil {
			return 0, nil, err
		}

		count++
	}

	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("read %q: %w", plan.Table.Key, err)
	}

	if count == 0 {
		return 0, nil, nil
	}

	return count, cursor, nil
}

func cloneValue(value any) any {
	switch v := value.(type) {
	case []byte:
		return append([]byte(nil), v...)
	case sql.RawBytes:
		return append([]byte(nil), v...)
	default:
		return value
	}
}
