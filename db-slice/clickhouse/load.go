package clickhouse

import (
	"context"
	"fmt"
	"strings"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/transfer"
)

type clickhouseLoadDriver struct{}

// NewLoadDriver returns the same-engine ClickHouse load driver. A private layer
// can wrap it to replace the table types while reusing the target SQL.
func NewLoadDriver() transfer.LoadDriver {
	return clickhouseLoadDriver{}
}

func (clickhouseLoadDriver) Name() string { return "clickhouse" }

// Transactional is false: ClickHouse has no multi-statement transaction.
func (clickhouseLoadDriver) Transactional() bool { return false }

func (clickhouseLoadDriver) CheckTargetFree(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest,
) ([]string, error) {
	var existing []string

	for _, table := range manifest.Tables {
		var count int

		err := runner.QueryRowContext(ctx, `
			SELECT count()
			FROM system.tables
			WHERE database = COALESCE(NULLIF(?, ''), currentDatabase())
			  AND name = ?`, table.Schema, table.Name).Scan(&count)
		if err != nil {
			return nil, fmt.Errorf("look up %q: %w", table.Key(), err)
		}
		if count > 0 {
			existing = append(existing, table.Key())
		}
	}

	return existing, nil
}

func (clickhouseLoadDriver) CreateSchemas(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest,
) error {
	if _, err := runner.ExecContext(ctx, "SET session_timezone = 'UTC'"); err != nil {
		return fmt.Errorf("set time zone: %w", err)
	}

	seen := make(map[string]bool)
	for _, table := range manifest.Tables {
		if table.Schema == "" || seen[table.Schema] {
			continue
		}
		seen[table.Schema] = true

		if _, err := runner.ExecContext(ctx,
			"CREATE DATABASE IF NOT EXISTS "+quoteIdentifier(table.Schema)); err != nil {
			return fmt.Errorf("create database %q: %w", table.Schema, err)
		}
	}

	return nil
}

func (clickhouseLoadDriver) CreateTable(ctx context.Context, runner transfer.Runner,
	table bundle.Table, sameEngine bool,
) error {
	if !sameEngine {
		return fmt.Errorf("cross-engine load into ClickHouse is not implemented")
	}

	parts := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		parts = append(parts, clickhouseColumnDefinition(column))
	}

	options := strings.TrimSpace(table.Options)
	if options == "" {
		return fmt.Errorf("clickhouse table %q has no engine options in the bundle", table.Key())
	}

	query := fmt.Sprintf("CREATE TABLE %s (%s) %s",
		quoteTable(table.Key()), strings.Join(parts, ", "), options)

	if _, err := runner.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create table %q: %w", table.Key(), err)
	}

	return nil
}

func clickhouseColumnDefinition(column bundle.Column) string {
	parts := []string{quoteIdentifier(column.Name), column.SourceType}

	switch column.Generation {
	case "stored":
		parts = append(parts, "MATERIALIZED "+column.Generated)
	case "virtual":
		parts = append(parts, "ALIAS "+column.Generated)
	default:
		if column.Default != "" {
			parts = append(parts, "DEFAULT "+column.Default)
		}
	}

	return strings.Join(parts, " ")
}

func (clickhouseLoadDriver) InsertColumns(table bundle.Table, sameEngine bool) []bundle.Column {
	columns := make([]bundle.Column, 0, len(table.Columns))
	for _, column := range table.Columns {
		if sameEngine && column.Generation != "" {
			continue
		}

		columns = append(columns, column)
	}

	return columns
}

func (clickhouseLoadDriver) LoadValue(column bundle.Column, value any) (any, error) {
	return clickhouseLoadValue(column, value)
}

func (clickhouseLoadDriver) InsertRows(ctx context.Context, runner transfer.Runner,
	table bundle.Table, columns []bundle.Column, rows [][]any,
) error {
	qualified := quoteTable(table.Key())

	if len(columns) == 0 {
		query := "INSERT INTO " + qualified + " () VALUES ()"
		for range rows {
			if _, err := runner.ExecContext(ctx, query); err != nil {
				return fmt.Errorf("insert into %q: %w", table.Key(), err)
			}
		}

		return nil
	}

	names := make([]string, len(columns))
	expressions := make([]string, len(columns))
	for i, column := range columns {
		names[i] = quoteIdentifier(column.Name)
		expressions[i] = "CAST(? AS " + column.SourceType + ")"
	}

	rowExpression := "(" + strings.Join(expressions, ", ") + ")"
	args := make([]any, 0, len(rows)*len(columns))
	values := make([]string, 0, len(rows))

	for _, row := range rows {
		args = append(args, row...)
		values = append(values, rowExpression)
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s",
		qualified, strings.Join(names, ", "), strings.Join(values, ", "))

	if _, err := runner.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert into %q: %w", table.Key(), err)
	}

	return nil
}

func (clickhouseLoadDriver) AddConstraints(context.Context, transfer.Runner,
	bundle.Manifest, bool, bool,
) error {
	return nil
}

func (clickhouseLoadDriver) Finish(context.Context, transfer.Runner, bundle.Manifest, bool) error {
	return nil
}
