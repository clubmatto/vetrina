package pg

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/lib/pq"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/slice"
	"matto.club/vetrina/db-slice/transfer"
	"matto.club/vetrina/schema"
)

// Geometry of a qualified table name and the insert batch cap.
const (
	qualifiedParts = 2
	keyBatch       = 500
)

// The sampling seed has to land in [-1, 1], which is what setseed accepts.
const (
	sampleSeedRange  = 2_000_001
	sampleSeedSpan   = 2_000_000
	sampleSeedOffset = 0.5
)

type postgresDriver struct{}

func (postgresDriver) Name() string { return "postgres" }

func (postgresDriver) Session(ctx context.Context, conn *sql.Conn, opts transfer.ExportOptions) error {
	settings := []string{
		"SET DateStyle = 'ISO, MDY'",
		"SET TimeZone = 'UTC'",
		"SET extra_float_digits = 3",
		"SET bytea_output = 'hex'",
	}
	for _, setting := range settings {
		if _, err := conn.ExecContext(ctx, setting); err != nil {
			return fmt.Errorf("set session: %w", err)
		}
	}

	if opts.Spec.Sample < slice.FullSample {
		seed := float64(opts.Seed%sampleSeedRange)/sampleSeedSpan - sampleSeedOffset
		if _, err := conn.ExecContext(ctx, "SELECT setseed($1)", seed); err != nil {
			return fmt.Errorf("set sample seed: %w", err)
		}
	}

	return nil
}

func (postgresDriver) PortableColumn(column schema.Column) (bundle.Column, error) {
	return portableColumn(column), nil
}

func (postgresDriver) PortableValue(column bundle.Column, value any) (any, error) {
	return portableValue(column, value)
}

func (postgresDriver) Cursor(cat *schema.Catalog, table *schema.Table) ([]string, error) {
	if primary := cat.PrimaryKey(table.Key()); len(primary) > 0 {
		return primary, nil
	}

	return []string{"ctid"}, nil
}

func (postgresDriver) CreateKeyTable(ctx context.Context, conn *sql.Conn,
	table string, columns []schema.Column,
) error {
	parts := make([]string, 0, len(columns)+1)
	names := make([]string, len(columns))

	for i, column := range columns {
		names[i] = column.Name
		parts = append(parts, fmt.Sprintf("%s %s", pq.QuoteIdentifier(column.Name), column.Type))
	}

	parts = append(parts, "PRIMARY KEY ("+quotedList(names)+")")

	query := fmt.Sprintf("CREATE TEMP TABLE %s (%s)",
		pq.QuoteIdentifier(table), strings.Join(parts, ", "))

	if _, err := conn.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create key table: %w", err)
	}

	return nil
}

func (postgresDriver) InsertKeys(ctx context.Context, exec transfer.Execer,
	table string, columns []schema.Column, rows [][]any,
) error {
	names := make([]string, len(columns))
	casts := make([]string, len(columns))

	for i, column := range columns {
		names[i] = pq.QuoteIdentifier(column.Name)
		casts[i] = column.Type
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES ",
		pq.QuoteIdentifier(table), strings.Join(names, ", "))

	args := make([]any, 0, len(rows)*len(columns))
	values := make([]string, 0, len(rows))

	for _, key := range rows {
		placeholders := make([]string, len(key))
		for i, value := range key {
			args = append(args, value)
			placeholders[i] = fmt.Sprintf("CAST($%d AS %s)", len(args), casts[i])
		}

		values = append(values, "("+strings.Join(placeholders, ", ")+")")
	}

	query += strings.Join(values, ", ") + " ON CONFLICT DO NOTHING"

	if _, err := exec.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("fill keys: %w", err)
	}

	return nil
}

func (postgresDriver) TableOptions(context.Context, *sql.Conn, *schema.Table) (string, error) {
	return "", nil
}

func (postgresDriver) ReadTable(ctx context.Context, conn *sql.Conn,
	plan *transfer.ReadPlan, sink transfer.RowSink,
) error {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("start transaction for %q: %w", plan.Table.Key, err)
	}
	defer func() { _ = tx.Rollback() }()

	var cursor []string

	for {
		query, args, names := readQuery(plan, cursor)

		result, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("read %q: %w", plan.Table.Key, err)
		}

		count, last, err := writeChunk(ctx, plan, sink, names, result)
		_ = result.Close()

		if err != nil {
			return err
		}

		if err := sink.Flush(ctx, tx); err != nil {
			return err
		}

		if count < plan.Chunk {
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

// readQuery builds one page of a table read and returns the name of every
// selected column in select order.
func readQuery(plan *transfer.ReadPlan, cursor []string) (string, []any, []string) {
	table := plan.Table
	selected := make([]string, 0, len(table.Read)+len(table.Cursor))
	names := make([]string, 0, len(table.Read)+len(table.Cursor))
	seen := make(map[string]bool, len(table.Read)+len(table.Cursor))

	for _, name := range table.Cursor {
		selected = append(selected, cursorExpr(name))
		names = append(names, name)
		seen[name] = true
	}

	for _, name := range table.Read {
		if seen[name] {
			continue
		}

		selected = append(selected, fmt.Sprintf("t.%s::text", pq.QuoteIdentifier(name)))
		names = append(names, name)
	}

	where, args := readFilter(plan)
	if len(cursor) > 0 {
		clause, cursorArgs := cursorFilter(plan, len(args), cursor)
		where = append(where, clause)
		args = append(args, cursorArgs...)
	}

	if plan.Sample < slice.FullSample && table.Role == closure.RoleRoot {
		args = append(args, float64(plan.Sample)/float64(slice.FullSample))
		where = append(where, fmt.Sprintf("random() < $%d", len(args)))
	}

	query := "SELECT " + strings.Join(selected, ", ") +
		" FROM " + quoteTable(table.Key) + " AS t"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}

	query += " ORDER BY " + orderBy(table)
	query += fmt.Sprintf(" LIMIT %d", plan.Chunk)

	return query, args, names
}

// readFilter is the part of the where clause that does not move between pages.
func readFilter(plan *transfer.ReadPlan) ([]string, []any) {
	switch plan.Table.Role {
	case closure.RoleRoot:
		if plan.Table.RootPredicate != "" {
			return []string{"(" + plan.Table.RootPredicate + ")"}, nil
		}

		return nil, nil
	case closure.RoleReference:
		return nil, nil
	}

	clauses := edgeClauses(plan)
	if len(clauses) == 0 {
		return nil, nil
	}

	return []string{"(" + strings.Join(clauses, " OR ") + ")"}, nil
}

func edgeClauses(plan *transfer.ReadPlan) []string {
	edges := plan.Table.Entry
	target := func(e *transfer.Edge) []string { return e.ChildColumns }

	if plan.Table.Role == closure.RoleParent {
		edges = plan.Table.Incoming
		target = func(e *transfer.Edge) []string { return e.ParentColumns }
	}

	clauses := make([]string, 0, len(edges))
	for _, index := range edges {
		e := plan.Edges[index]
		clauses = append(clauses, existsClause(e, target(e)))
	}

	return clauses
}

func existsClause(e *transfer.Edge, target []string) string {
	conditions := make([]string, 0, len(target))
	for i, name := range target {
		conditions = append(conditions, fmt.Sprintf("k.%s = t.%s",
			pq.QuoteIdentifier(e.ParentColumns[i]), pq.QuoteIdentifier(name)))
	}

	return fmt.Sprintf("EXISTS (SELECT 1 FROM %s AS k WHERE %s)",
		pq.QuoteIdentifier(e.Table), strings.Join(conditions, " AND "))
}

func cursorExpr(name string) string {
	if name == "ctid" {
		return "t.ctid::text"
	}

	return fmt.Sprintf("t.%s::text", pq.QuoteIdentifier(name))
}

func orderBy(table *transfer.TablePlan) string {
	if len(table.Cursor) == 1 && table.Cursor[0] == "ctid" {
		return "t.ctid"
	}

	columns := make([]string, len(table.Cursor))
	for i, name := range table.Cursor {
		columns[i] = "t." + pq.QuoteIdentifier(name)
	}

	return strings.Join(columns, ", ")
}

func cursorFilter(plan *transfer.ReadPlan, offset int, cursor []string) (string, []any) {
	table := plan.Table
	if len(table.Cursor) == 1 && table.Cursor[0] == "ctid" {
		return fmt.Sprintf("t.ctid > CAST($%d AS tid)", offset+1), []any{cursor[0]}
	}

	placeholders := make([]string, len(table.Cursor))
	args := make([]any, len(table.Cursor))

	for i, name := range table.Cursor {
		column := planColumn(table, name)
		if column == nil {
			return "", nil
		}

		placeholders[i] = fmt.Sprintf("CAST($%d AS %s)", offset+i+1, column.Type)
		args[i] = cursor[i]
	}

	if len(table.Cursor) == 1 {
		return fmt.Sprintf("t.%s > %s", pq.QuoteIdentifier(table.Cursor[0]), placeholders[0]), args
	}

	return fmt.Sprintf("(t.%s) > (%s)", quotedList(table.Cursor), strings.Join(placeholders, ", ")), args
}

// writeChunk streams the rows of one page into the bundle and the key tables.
func writeChunk(ctx context.Context, plan *transfer.ReadPlan, sink transfer.RowSink,
	names []string, rows *sql.Rows,
) (int, []string, error) {
	destinations := make([]sql.NullString, len(names))

	pointers := make([]any, len(destinations))
	for i := range destinations {
		pointers[i] = &destinations[i]
	}

	count := 0
	cursor := make([]string, len(plan.Table.Cursor))

	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return 0, nil, fmt.Errorf("scan %q: %w", plan.Table.Key, err)
		}

		for i := range plan.Table.Cursor {
			cursor[i] = destinations[i].String
		}

		if err := sink.Write(ctx, scanValues(names, destinations)); err != nil {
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

func scanValues(names []string, destinations []sql.NullString) map[string]any {
	values := make(map[string]any, len(destinations))
	for i, destination := range destinations {
		if destination.Valid {
			values[names[i]] = destination.String

			continue
		}

		values[names[i]] = nil
	}

	return values
}

func planColumn(plan *transfer.TablePlan, name string) *schema.Column {
	for i := range plan.Columns {
		if plan.Columns[i].Name == name {
			return &plan.Columns[i]
		}
	}

	return nil
}

func quotedList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = pq.QuoteIdentifier(name)
	}

	return strings.Join(quoted, ", ")
}

func quoteTable(name string) string {
	parts := strings.SplitN(name, ".", qualifiedParts)
	if len(parts) == 1 {
		return pq.QuoteIdentifier(parts[0])
	}

	return pq.QuoteIdentifier(parts[0]) + "." + pq.QuoteIdentifier(parts[1])
}
