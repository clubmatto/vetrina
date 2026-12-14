package clickhouse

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

type clickhouseDriver struct{}

func (clickhouseDriver) Name() string { return "clickhouse" }

func (clickhouseDriver) Session(ctx context.Context, conn *sql.Conn, _ transfer.ExportOptions) error {
	if _, err := conn.ExecContext(ctx, "SET session_timezone = 'UTC'"); err != nil {
		return fmt.Errorf("set session time zone: %w", err)
	}

	return nil
}

func (clickhouseDriver) PortableColumn(column schema.Column) (bundle.Column, error) {
	return clickhousePortableColumn(column)
}

func (clickhouseDriver) PortableValue(column bundle.Column, value any) (any, error) {
	return clickhousePortableValue(column, value)
}

// Cursor is nil: ClickHouse tables have no unique row identity to page by, so
// the exporter streams each table in one query.
func (clickhouseDriver) Cursor(*schema.Catalog, *schema.Table) ([]string, error) {
	return nil, nil
}

func (clickhouseDriver) CreateKeyTable(context.Context, *sql.Conn, string, []schema.Column) error {
	return fmt.Errorf("clickhouse has no foreign keys to follow")
}

func (clickhouseDriver) InsertKeys(context.Context, transfer.Execer, string, []schema.Column, [][]any) error {
	return fmt.Errorf("clickhouse has no foreign keys to follow")
}

func (clickhouseDriver) TableOptions(ctx context.Context, conn *sql.Conn, table *schema.Table) (string, error) {
	var create string

	err := conn.QueryRowContext(ctx, `
		SELECT create_table_query
		FROM system.tables
		WHERE database = COALESCE(NULLIF(?, ''), currentDatabase())
		  AND name = ?`, table.Schema, table.Name).Scan(&create)
	if err != nil {
		return "", fmt.Errorf("read table options for %q: %w", table.Key(), err)
	}

	return tableOptions(create)
}

func (clickhouseDriver) ReadTable(ctx context.Context, conn *sql.Conn,
	plan *transfer.ReadPlan, sink transfer.RowSink,
) error {
	query, names, err := clickhouseReadQuery(plan)
	if err != nil {
		return err
	}

	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("read %q: %w", plan.Table.Key, err)
	}

	if err := clickhouseWriteRows(ctx, plan, sink, names, rows); err != nil {
		_ = rows.Close()

		return err
	}

	if err := rows.Close(); err != nil {
		return fmt.Errorf("close rows of %q: %w", plan.Table.Key, err)
	}

	return sink.Flush(ctx, conn)
}

//nolint:cyclop // Query building handles every table role and the sample.
func clickhouseReadQuery(plan *transfer.ReadPlan) (string, []string, error) {
	table := plan.Table
	selected := make([]string, len(table.Read))
	names := make([]string, len(table.Read))
	copy(names, table.Read)

	for i, name := range table.Read {
		column := clickhouseColumn(table, name)
		if column == nil {
			return "", nil, fmt.Errorf("table %q has no column %q", table.Key, name)
		}

		expr, err := clickhouseSelectExpr(*column, "t."+quoteIdentifier(name))
		if err != nil {
			return "", nil, fmt.Errorf("table %q column %q: %w", table.Key, name, err)
		}
		selected[i] = expr
	}

	var where []string
	switch table.Role {
	case closure.RoleRoot:
		if table.RootPredicate != "" {
			where = append(where, "("+table.RootPredicate+")")
		}
	case closure.RoleReference:
	default:
		if len(table.Entry)+len(table.Incoming) > 0 {
			return "", nil, fmt.Errorf("clickhouse cannot follow foreign keys yet")
		}
	}

	if plan.Sample < slice.FullSample && table.Role == closure.RoleRoot {
		where = append(where, fmt.Sprintf("(rand(%d) %% 100) < %d", uint64(plan.Seed), plan.Sample))
	}

	query := "SELECT " + strings.Join(selected, ", ") +
		" FROM " + quoteTable(table.Key) + " AS t"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}

	return query, names, nil
}

func clickhouseColumn(plan *transfer.TablePlan, name string) *schema.Column {
	for i := range plan.Columns {
		if plan.Columns[i].Name == name {
			return &plan.Columns[i]
		}
	}

	return nil
}

func clickhouseWriteRows(ctx context.Context, plan *transfer.ReadPlan,
	sink transfer.RowSink, names []string, rows *sql.Rows,
) error {
	destinations := make([]sql.NullString, len(names))
	pointers := make([]any, len(destinations))
	for i := range destinations {
		pointers[i] = &destinations[i]
	}

	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return fmt.Errorf("scan %q: %w", plan.Table.Key, err)
		}

		values := make(map[string]any, len(names))
		for i, name := range names {
			if destinations[i].Valid {
				values[name] = destinations[i].String
			} else {
				values[name] = nil
			}
		}

		if err := sink.Write(ctx, values); err != nil {
			return err
		}
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("read %q: %w", plan.Table.Key, err)
	}

	return nil
}
