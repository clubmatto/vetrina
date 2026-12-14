package mysql

import (
	"context"
	"fmt"
	"strings"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/transfer"
)

type mysqlLoadDriver struct{}

// NewLoadDriver returns the same-engine MySQL load driver. A private layer can
// wrap it to replace the table types while reusing the target SQL.
func NewLoadDriver() transfer.LoadDriver {
	return mysqlLoadDriver{}
}

func (mysqlLoadDriver) Name() string { return "mysql" }

// Transactional is false because MySQL DDL commits implicitly.
func (mysqlLoadDriver) Transactional() bool { return false }

func (mysqlLoadDriver) CheckTargetFree(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest,
) ([]string, error) {
	var existing []string

	for _, table := range manifest.Tables {
		var count int

		err := runner.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = COALESCE(NULLIF(?, ''), DATABASE())
			  AND TABLE_NAME = ?`, table.Schema, table.Name).Scan(&count)
		if err != nil {
			return nil, fmt.Errorf("look up %q: %w", table.Key(), err)
		}
		if count > 0 {
			existing = append(existing, table.Key())
		}
	}

	return existing, nil
}

func (mysqlLoadDriver) CreateSchemas(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest,
) error {
	if _, err := runner.ExecContext(ctx, "SET time_zone = '+00:00'"); err != nil {
		return fmt.Errorf("set session time zone: %w", err)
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

func (mysqlLoadDriver) CreateTable(ctx context.Context, runner transfer.Runner,
	table bundle.Table, sameEngine bool,
) error {
	if !sameEngine {
		return fmt.Errorf("cross-engine load into MySQL is not implemented")
	}

	if err := mysqlUse(ctx, runner, table.Schema); err != nil {
		return err
	}

	parts := make([]string, 0, len(table.Columns)+len(table.Constraints))
	for _, column := range table.Columns {
		parts = append(parts, mysqlColumnDefinition(column))
	}

	for _, constraint := range table.Constraints {
		if constraint.Kind == "foreign" {
			continue
		}

		definition, err := mysqlConstraintDefinition(constraint)
		if err != nil {
			return fmt.Errorf("constraint %q on %q: %w", constraint.Name, table.Key(), err)
		}
		parts = append(parts, definition)
	}

	query := fmt.Sprintf("CREATE TABLE %s (%s)",
		quoteTable(table.Key()), strings.Join(parts, ", "))
	if options := strings.TrimSpace(table.Options); options != "" {
		query += " " + options
	}

	if _, err := runner.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create table %q: %w", table.Key(), err)
	}

	return nil
}

func mysqlColumnDefinition(column bundle.Column) string {
	parts := []string{quoteIdentifier(column.Name), column.SourceType}

	if !column.Nullable {
		parts = append(parts, "NOT NULL")
	}

	switch {
	case column.Generation != "":
		parts = append(parts, "GENERATED ALWAYS AS ("+column.Generated+") "+
			strings.ToUpper(column.Generation))
	default:
		if column.Identity != "" {
			parts = append(parts, "AUTO_INCREMENT")
		} else if column.Default != "" {
			parts = append(parts, "DEFAULT "+column.Default)
		}
	}

	return strings.Join(parts, " ")
}

func mysqlConstraintDefinition(constraint bundle.Constraint) (string, error) {
	if strings.TrimSpace(constraint.Definition) != "" {
		return constraint.Definition, nil
	}

	switch constraint.Kind {
	case "primary":
		return "PRIMARY KEY (" + quotedList(constraint.Columns) + ")", nil
	case "unique":
		return "UNIQUE KEY " + quoteIdentifier(constraint.Name) +
			" (" + quotedList(constraint.Columns) + ")", nil
	case "foreign":
		parent := quoteIdentifier(constraint.ParentTable)
		if constraint.ParentSchema != "" {
			parent = quoteIdentifier(constraint.ParentSchema) + "." + parent
		}

		definition := "CONSTRAINT " + quoteIdentifier(constraint.Name) +
			" FOREIGN KEY (" + quotedList(constraint.Columns) + ") REFERENCES " +
			parent + " (" + quotedList(constraint.ParentColumns) + ")"
		if constraint.OnDelete != "" {
			definition += " ON DELETE " + constraint.OnDelete
		}
		if constraint.OnUpdate != "" {
			definition += " ON UPDATE " + constraint.OnUpdate
		}

		return definition, nil
	case "check":
		return "", fmt.Errorf("check constraint has no source definition")
	default:
		return "", fmt.Errorf("constraint kind %q has no source definition", constraint.Kind)
	}
}

func (mysqlLoadDriver) InsertColumns(table bundle.Table, sameEngine bool) []bundle.Column {
	columns := make([]bundle.Column, 0, len(table.Columns))
	for _, column := range table.Columns {
		if sameEngine && column.Generation != "" {
			continue
		}

		columns = append(columns, column)
	}

	return columns
}

func (mysqlLoadDriver) LoadValue(column bundle.Column, value any) (any, error) {
	return mysqlLoadValue(column, value)
}

func (mysqlLoadDriver) InsertRows(ctx context.Context, runner transfer.Runner,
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
	for i, column := range columns {
		names[i] = quoteIdentifier(column.Name)
	}

	placeholders := make([]string, len(columns))
	for i := range placeholders {
		placeholders[i] = "?"
	}

	args := make([]any, 0, len(rows)*len(columns))
	values := make([]string, 0, len(rows))

	for _, row := range rows {
		args = append(args, row...)
		values = append(values, "("+strings.Join(placeholders, ", ")+")")
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s",
		qualified, strings.Join(names, ", "), strings.Join(values, ", "))

	if _, err := runner.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert into %q: %w", table.Key(), err)
	}

	return nil
}

func (mysqlLoadDriver) AddConstraints(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest, sameEngine, foreign bool,
) error {
	if !sameEngine {
		return fmt.Errorf("cross-engine load into MySQL is not implemented")
	}
	if !foreign {
		return nil
	}

	for _, table := range manifest.Tables {
		for _, constraint := range table.Constraints {
			if constraint.Kind != "foreign" {
				continue
			}

			definition, err := mysqlConstraintDefinition(constraint)
			if err != nil {
				return fmt.Errorf("constraint %q on %q: %w", constraint.Name, table.Key(), err)
			}

			if err := mysqlUse(ctx, runner, table.Schema); err != nil {
				return err
			}

			query := fmt.Sprintf("ALTER TABLE %s ADD %s",
				quoteTable(table.Key()), definition)
			if _, err := runner.ExecContext(ctx, query); err != nil {
				return fmt.Errorf("add constraint %q on %q: %w", constraint.Name, table.Key(), err)
			}
		}
	}

	return nil
}

func (mysqlLoadDriver) Finish(context.Context, transfer.Runner, bundle.Manifest, bool) error {
	return nil
}

func mysqlUse(ctx context.Context, runner transfer.Runner, schema string) error {
	if schema == "" {
		return nil
	}

	if _, err := runner.ExecContext(ctx, "USE "+quoteIdentifier(schema)); err != nil {
		return fmt.Errorf("use database %q: %w", schema, err)
	}

	return nil
}
