package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/transfer"
)

// maxInsertParams is also used by the legacy format 1 loader.
const maxInsertParams = 30_000

// LoadProgress reports one table loaded.
type LoadProgress = transfer.LoadProgress

// TargetExistsError means the target already holds one of the slice's tables.
// It is a refusal, not a failure.
type TargetExistsError = transfer.TargetExistsError

// LoadOptions is one load run.
type LoadOptions = transfer.LoadOptions

// LoadedTable is one table a load created, as the CLI reports it.
type LoadedTable = transfer.LoadedTable

// LoadResult summarizes a load in either bundle format.
type LoadResult = transfer.LoadResult

// Load creates the target schema and loads a bundle into it, all in one
// transaction: either the slice arrives whole or the target is left untouched.
func Load(ctx context.Context, db *sql.DB, dir string, opts LoadOptions) (*LoadResult, error) {
	format, err := bundle.Format(dir)
	if err != nil {
		return nil, err
	}

	switch format {
	case 1:
		return loadLegacy(ctx, db, dir, opts)
	case bundle.FormatVersion:
		return transfer.Load(ctx, db, dir, postgresLoadDriver{}, opts)
	default:
		return nil, fmt.Errorf("bundle format %d is not supported (expected %d)",
			format, bundle.FormatVersion)
	}
}

// Load loads a bundle into the opened Postgres target.
func (s *Source) Load(ctx context.Context, dir string,
	opts transfer.LoadOptions,
) (*transfer.LoadResult, error) {
	return Load(ctx, s.db, dir, opts)
}

type postgresLoadDriver struct{}

// NewLoadDriver returns the same-engine Postgres load driver. A private layer
// can wrap it to replace the table types while reusing the target SQL.
func NewLoadDriver() transfer.LoadDriver {
	return postgresLoadDriver{}
}

func (postgresLoadDriver) Name() string { return "postgres" }

func (postgresLoadDriver) Transactional() bool { return true }

func (postgresLoadDriver) CheckTargetFree(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest,
) ([]string, error) {
	return postgresCheckTargetFree(ctx, runner, manifest)
}

func (postgresLoadDriver) CreateSchemas(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest,
) error {
	return postgresCreateSchemas(ctx, runner, manifest)
}

func (postgresLoadDriver) CreateTable(ctx context.Context, runner transfer.Runner,
	table bundle.Table, sameEngine bool,
) error {
	if !sameEngine {
		return fmt.Errorf("cross-engine load into Postgres is not implemented")
	}

	return postgresCreateTable(ctx, runner, table)
}

func (postgresLoadDriver) InsertColumns(table bundle.Table, sameEngine bool) []bundle.Column {
	columns := make([]bundle.Column, 0, len(table.Columns))
	for _, column := range table.Columns {
		if sameEngine && column.Generation != "" {
			continue
		}

		columns = append(columns, column)
	}

	return columns
}

func (postgresLoadDriver) LoadValue(column bundle.Column, value any) (any, error) {
	return loadValue(column, value)
}

// BulkLoad starts a PostgreSQL COPY for one table. COPY carries the source
// type's text form, so it keeps the per-column casts without re-parsing a large
// INSERT for every batch.
func (postgresLoadDriver) BulkLoad(ctx context.Context, runner transfer.Runner,
	table bundle.Table, columns []bundle.Column,
) (transfer.RowWriter, error) {
	preparer, ok := runner.(interface {
		PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	})
	if !ok {
		return nil, nil
	}

	names := make([]string, len(columns))
	for i, column := range columns {
		names[i] = column.Name
	}

	stmt, err := preparer.PrepareContext(ctx,
		pq.CopyInSchema(tableSchema(table), table.Name, names...))
	if err != nil {
		return nil, fmt.Errorf("start copy into %q: %w", table.Key(), err)
	}

	return &copyWriter{stmt: stmt, table: table.Key(), columns: len(names)}, nil
}

type copyWriter struct {
	stmt    *sql.Stmt
	table   string
	columns int
}

func (w *copyWriter) WriteRow(ctx context.Context, values []any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(values) != w.columns {
		return fmt.Errorf("copy into %q: row has %d values, want %d",
			w.table, len(values), w.columns)
	}

	if _, err := w.stmt.ExecContext(ctx, values...); err != nil {
		return fmt.Errorf("copy into %q: %w", w.table, err)
	}

	return nil
}

func (w *copyWriter) Close(ctx context.Context) error {
	if _, err := w.stmt.ExecContext(ctx); err != nil {
		if closeErr := w.stmt.Close(); closeErr != nil {
			return errors.Join(
				fmt.Errorf("finish copy into %q: %w", w.table, err),
				fmt.Errorf("close copy into %q: %w", w.table, closeErr))
		}

		return fmt.Errorf("finish copy into %q: %w", w.table, err)
	}
	if err := w.stmt.Close(); err != nil {
		return fmt.Errorf("close copy into %q: %w", w.table, err)
	}

	return nil
}

func (postgresLoadDriver) InsertRows(ctx context.Context, runner transfer.Runner,
	table bundle.Table, columns []bundle.Column, rows [][]any,
) error {
	names := make([]string, len(columns))
	casts := make([]string, len(columns))
	for i, column := range columns {
		names[i] = column.Name
		casts[i] = column.SourceType
	}

	return insertRows2(ctx, runner, table.Key(), names, casts, hasAlwaysIdentity(table), rows)
}

func (postgresLoadDriver) AddConstraints(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest, sameEngine, foreign bool,
) error {
	if !sameEngine {
		return fmt.Errorf("cross-engine load into Postgres is not implemented")
	}

	return addConstraints2(ctx, runner, manifest, foreign)
}

func (postgresLoadDriver) Finish(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest, sameEngine bool,
) error {
	if !sameEngine {
		return fmt.Errorf("cross-engine load into Postgres is not implemented")
	}

	return resetSequences2(ctx, runner, manifest)
}

func postgresCheckTargetFree(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest,
) ([]string, error) {
	var existing []string

	for _, table := range manifest.Tables {
		var found sql.NullString

		query := "SELECT to_regclass($1)::text"
		if err := runner.QueryRowContext(ctx, query, quoteTable(table.Key())).Scan(&found); err != nil {
			return nil, fmt.Errorf("look up %q: %w", table.Key(), err)
		}

		if found.Valid {
			existing = append(existing, table.Key())
		}
	}

	return existing, nil
}

func postgresCreateSchemas(ctx context.Context, runner transfer.Runner, manifest bundle.Manifest) error {
	seen := make(map[string]bool)

	for _, table := range manifest.Tables {
		schema := tableSchema(table)
		if seen[schema] {
			continue
		}

		seen[schema] = true

		if _, err := runner.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+pq.QuoteIdentifier(schema)); err != nil {
			return fmt.Errorf("create schema %q: %w", schema, err)
		}
	}

	// Constraint definitions rendered by the source are unqualified when the
	// names were visible there; make every bundled schema visible here too.
	schemas := make([]string, 0, len(seen))
	for schema := range seen {
		schemas = append(schemas, pq.QuoteIdentifier(schema))
	}

	searchPath := "SET LOCAL search_path TO " + strings.Join(schemas, ", ") + ", public"
	if _, err := runner.ExecContext(ctx, searchPath); err != nil {
		return fmt.Errorf("set search_path: %w", err)
	}

	return nil
}

func tableSchema(table bundle.Table) string {
	if table.Schema != "" {
		return table.Schema
	}

	return "public"
}

func postgresCreateTable(ctx context.Context, runner transfer.Runner, table bundle.Table) error {
	columns := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		columns = append(columns, columnDefinition2(column))
	}

	query := fmt.Sprintf("CREATE TABLE %s (%s)",
		quoteTable(table.Key()), strings.Join(columns, ", "))

	if _, err := runner.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create table %q: %w", table.Key(), err)
	}

	return nil
}

func columnDefinition2(column bundle.Column) string {
	parts := []string{pq.QuoteIdentifier(column.Name), column.SourceType}

	switch {
	case column.Generation != "":
		parts = append(parts, "GENERATED ALWAYS AS ("+column.Generated+") "+strings.ToUpper(column.Generation))
	case column.Identity != "":
		mode := "BY DEFAULT"
		if column.Identity == "always" {
			mode = "ALWAYS"
		}
		parts = append(parts, "GENERATED "+mode+" AS IDENTITY")
	case column.Serial:
		parts = append(parts, "GENERATED BY DEFAULT AS IDENTITY")
	case column.Default != "":
		parts = append(parts, "DEFAULT "+column.Default)
	}

	if !column.Nullable && column.Generation == "" {
		parts = append(parts, "NOT NULL")
	}

	return strings.Join(parts, " ")
}

func hasAlwaysIdentity(table bundle.Table) bool {
	for _, column := range table.Columns {
		if column.Identity == "always" {
			return true
		}
	}

	return false
}

func insertRows2(ctx context.Context, runner transfer.Runner, table string,
	names, casts []string, overriding bool, rows [][]any,
) error {
	if len(names) == 0 {
		query := "INSERT INTO " + quoteTable(table) + " DEFAULT VALUES"

		for range rows {
			if _, err := runner.ExecContext(ctx, query); err != nil {
				return fmt.Errorf("insert into %q: %w", table, err)
			}
		}

		return nil
	}

	args := make([]any, 0, len(rows)*len(names))
	values := make([]string, 0, len(rows))

	for _, row := range rows {
		placeholders := make([]string, len(names))
		for i := range names {
			args = append(args, row[i])
			placeholders[i] = fmt.Sprintf("CAST($%d AS %s)", len(args), casts[i])
		}

		values = append(values, "("+strings.Join(placeholders, ", ")+")")
	}

	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = pq.QuoteIdentifier(name)
	}

	overridingClause := ""
	if overriding {
		overridingClause = " OVERRIDING SYSTEM VALUE"
	}

	query := fmt.Sprintf("INSERT INTO %s (%s)%s VALUES %s",
		quoteTable(table), strings.Join(quoted, ", "), overridingClause, strings.Join(values, ", "))

	if _, err := runner.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert into %q: %w", table, err)
	}

	return nil
}

// loadValue turns a format 2 value into the parameter its source type parses.
//
//nolint:cyclop // The switch mirrors the canonical type table.
func loadValue(column bundle.Column, value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	switch column.Canonical {
	case "", bundle.CanonicalText:
		if raw, ok := value.([]byte); ok {
			return string(raw), nil
		}

		return value, nil

	case bundle.CanonicalBytes:
		return value, nil

	case bundle.CanonicalDate:
		days, ok := value.(int32)
		if !ok {
			return nil, fmt.Errorf("expected int32 date, got %T", value)
		}

		return time.Unix(int64(days)*secondsPerDay, 0).UTC().Format("2006-01-02"), nil

	case bundle.CanonicalTime:
		micros, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64 time, got %T", value)
		}

		return formatMicros(micros, "15:04:05.000000"), nil

	case bundle.CanonicalTimestamp:
		micros, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64 timestamp, got %T", value)
		}

		return formatMicros(micros, "2006-01-02 15:04:05.000000"), nil

	case bundle.CanonicalTimestampTZ:
		micros, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64 timestamptz, got %T", value)
		}

		return time.UnixMicro(micros).UTC().Format("2006-01-02 15:04:05.000000+00"), nil

	case bundle.CanonicalUUID:
		raw, ok := value.([16]byte)
		if !ok {
			return nil, fmt.Errorf("expected [16]byte uuid, got %T", value)
		}

		return formatUUID(raw), nil

	default:
		// bool, int, float, and decimal already match what the driver encodes.
		return value, nil
	}
}

func formatMicros(micros int64, layout string) string {
	return time.UnixMicro(micros).UTC().Format(layout)
}

func formatUUID(raw [16]byte) string {
	const hexDigits = "0123456789abcdef"

	var builder strings.Builder
	builder.Grow(uuidStringLength)

	for i, b := range raw {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			builder.WriteByte('-')
		}
		builder.WriteByte(hexDigits[b>>4])
		builder.WriteByte(hexDigits[b&0x0f])
	}

	return builder.String()
}

func addConstraints2(ctx context.Context, runner transfer.Runner,
	manifest bundle.Manifest, foreign bool,
) error {
	for _, table := range manifest.Tables {
		for _, constraint := range table.Constraints {
			if (constraint.Kind == "foreign") != foreign {
				continue
			}

			definition, err := constraintDefinition2(constraint)
			if err != nil {
				return fmt.Errorf("constraint %q on %q: %w", constraint.Name, table.Key(), err)
			}

			query := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s %s",
				quoteTable(table.Key()), pq.QuoteIdentifier(constraint.Name), definition)

			if _, err := runner.ExecContext(ctx, query); err != nil {
				return fmt.Errorf("add constraint %q on %q: %w", constraint.Name, table.Key(), err)
			}
		}
	}

	return nil
}

// constraintDefinition2 prefers the source engine's rendering. Structured
// fields rebuild a key when no rendering was available.
func constraintDefinition2(constraint bundle.Constraint) (string, error) {
	if strings.TrimSpace(constraint.Definition) != "" {
		return constraint.Definition, nil
	}

	switch constraint.Kind {
	case "primary":
		return "PRIMARY KEY (" + quotedList(constraint.Columns) + ")", nil
	case "unique":
		return "UNIQUE (" + quotedList(constraint.Columns) + ")", nil
	case "foreign":
		parent := constraint.ParentTable
		if constraint.ParentSchema != "" {
			parent = constraint.ParentSchema + "." + constraint.ParentTable
		}

		definition := fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s (%s)",
			quotedList(constraint.Columns), quoteTable(parent), quotedList(constraint.ParentColumns))
		if constraint.OnDelete != "" {
			definition += " ON DELETE " + constraint.OnDelete
		}
		if constraint.OnUpdate != "" {
			definition += " ON UPDATE " + constraint.OnUpdate
		}

		return definition, nil
	default:
		return "", fmt.Errorf("constraint kind %q has no source definition", constraint.Kind)
	}
}

// resetSequences2 moves every identity sequence past the loaded values, so the
// target can mint new ids without colliding with the slice.
func resetSequences2(ctx context.Context, runner transfer.Runner, manifest bundle.Manifest) error {
	for _, table := range manifest.Tables {
		for _, column := range table.Columns {
			if column.Identity == "" && !column.Serial {
				continue
			}

			var sequence sql.NullString
			if err := runner.QueryRowContext(ctx, "SELECT pg_get_serial_sequence($1, $2)",
				quoteTable(table.Key()), column.Name).Scan(&sequence); err != nil {
				return fmt.Errorf("find sequence for %s.%s: %w", table.Key(), column.Name, err)
			}
			if !sequence.Valid {
				continue
			}

			query := fmt.Sprintf(
				`SELECT setval($1, COALESCE((SELECT max(%s) FROM %s), 1),
				         (SELECT max(%s) IS NOT NULL FROM %s))`,
				pq.QuoteIdentifier(column.Name), quoteTable(table.Key()),
				pq.QuoteIdentifier(column.Name), quoteTable(table.Key()))

			if _, err := runner.ExecContext(ctx, query, sequence.String); err != nil {
				return fmt.Errorf("reset sequence for %s.%s: %w", table.Key(), column.Name, err)
			}
		}
	}

	return nil
}

func schemaName(table string) string {
	parts := strings.SplitN(table, ".", qualifiedParts)
	if len(parts) == 1 {
		return "public"
	}

	return parts[0]
}
