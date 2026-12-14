package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/lib/pq"

	"matto.club/vetrina/db-slice/bundle"
)

// maxInsertParams keeps one insert statement under the protocol's parameter
// limit.
const maxInsertParams = 30_000

// LoadProgress reports one table loaded.
type LoadProgress struct {
	Table string
	Rows  int64
}

// TargetExistsError means the target already holds one of the slice's tables.
// It is a refusal, not a failure.
type TargetExistsError struct {
	Tables []string
}

func (e *TargetExistsError) Error() string {
	if len(e.Tables) == 1 {
		return fmt.Sprintf("target already has table %q", e.Tables[0])
	}

	return fmt.Sprintf("target already has tables %s", strings.Join(e.Tables, ", "))
}

// LoadOptions is one load run.
type LoadOptions struct {
	Report func(LoadProgress)
}

// LoadedTable is one table a load created, as the CLI reports it.
type LoadedTable struct {
	Name string
	Rows int64
}

// LoadResult summarizes a load in either bundle format.
type LoadResult struct {
	Format int
	Tables []LoadedTable
}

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
		return loadFormat2(ctx, db, dir, opts)
	default:
		return nil, fmt.Errorf("bundle format %d is not supported (expected %d)",
			format, bundle.FormatVersion)
	}
}

func loadFormat2(ctx context.Context, db *sql.DB, dir string, opts LoadOptions) (*LoadResult, error) {
	source, err := bundle.Open(dir)
	if err != nil {
		return nil, err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("hold a connection: %w", err)
	}
	defer func() { _ = conn.Close() }()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("start load: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := loadFormat2Into(ctx, tx, source, opts); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit load: %w", err)
	}

	result := &LoadResult{Format: bundle.FormatVersion}
	for _, table := range source.Manifest.Tables {
		result.Tables = append(result.Tables, LoadedTable{Name: table.Key(), Rows: table.Rows})
	}

	return result, nil
}

func loadFormat2Into(ctx context.Context, tx *sql.Tx, source *bundle.Bundle, opts LoadOptions) error {
	if err := checkTargetFree2(ctx, tx, source.Manifest); err != nil {
		return err
	}

	if err := createSchemas2(ctx, tx, source.Manifest); err != nil {
		return err
	}

	if err := createTables2(ctx, tx, source.Manifest); err != nil {
		return err
	}

	if err := loadRows2(ctx, tx, source, opts); err != nil {
		return err
	}

	// Foreign keys come after every primary and unique key they depend on.
	if err := addConstraints2(ctx, tx, source.Manifest, false); err != nil {
		return err
	}
	if err := addConstraints2(ctx, tx, source.Manifest, true); err != nil {
		return err
	}

	return resetSequences2(ctx, tx, source.Manifest)
}

func checkTargetFree2(ctx context.Context, tx *sql.Tx, manifest bundle.Manifest) error {
	var existing []string

	for _, table := range manifest.Tables {
		var found sql.NullString

		if err := tx.QueryRowContext(ctx, "SELECT to_regclass($1)::text", quoteTable(table.Key())).Scan(&found); err != nil {
			return fmt.Errorf("look up %q: %w", table.Key(), err)
		}

		if found.Valid {
			existing = append(existing, table.Key())
		}
	}

	if len(existing) > 0 {
		return &TargetExistsError{Tables: existing}
	}

	return nil
}

func createSchemas2(ctx context.Context, tx *sql.Tx, manifest bundle.Manifest) error {
	seen := make(map[string]bool)

	for _, table := range manifest.Tables {
		schema := tableSchema(table)
		if seen[schema] {
			continue
		}

		seen[schema] = true

		if _, err := tx.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+pq.QuoteIdentifier(schema)); err != nil {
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
	if _, err := tx.ExecContext(ctx, searchPath); err != nil {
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

func createTables2(ctx context.Context, tx *sql.Tx, manifest bundle.Manifest) error {
	for _, table := range manifest.Tables {
		columns := make([]string, 0, len(table.Columns))

		for _, column := range table.Columns {
			columns = append(columns, columnDefinition2(column))
		}

		query := fmt.Sprintf("CREATE TABLE %s (%s)",
			quoteTable(table.Key()), strings.Join(columns, ", "))

		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("create table %q: %w", table.Key(), err)
		}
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

func loadRows2(ctx context.Context, tx *sql.Tx, source *bundle.Bundle, opts LoadOptions) error {
	for _, table := range source.Manifest.Tables {
		rows, err := source.Rows(table)
		if err != nil {
			return err
		}

		if err := insertTable2(ctx, tx, table, rows); err != nil {
			_ = rows.Close()

			return err
		}

		if err := rows.Close(); err != nil {
			return fmt.Errorf("close %q: %w", table.Key(), err)
		}

		if opts.Report != nil {
			opts.Report(LoadProgress{Table: table.Key(), Rows: table.Rows})
		}
	}

	return nil
}

// insertTable2 inserts one table's rows in batches. Rows are read from the
// bundle, so a corrupt file stops the load before it commits.
//
//nolint:cyclop // Batched streaming keeps its counters in one loop.
func insertTable2(ctx context.Context, tx *sql.Tx, table bundle.Table, rows *bundle.Rows) error {
	columns := insertableColumns2(table)
	positions := make([]int, len(columns))
	for i, column := range columns {
		positions[i] = columnPosition(table, column.Name)
	}

	batch := insertBatchSize2(columns)
	names, casts := insertShape2(columns)
	overriding := hasAlwaysIdentity(table)

	pending := make([][]any, 0, batch)

	for {
		row, err := rows.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		values := make([]any, len(columns))
		for i, column := range columns {
			value, err := loadValue(column, row[positions[i]])
			if err != nil {
				return fmt.Errorf("convert %q column %q: %w", table.Key(), column.Name, err)
			}
			values[i] = value
		}

		pending = append(pending, values)
		if len(pending) == batch {
			if err := insertRows2(ctx, tx, table.Key(), names, casts, overriding, pending); err != nil {
				return err
			}

			pending = pending[:0]
		}
	}

	if len(pending) > 0 {
		if err := insertRows2(ctx, tx, table.Key(), names, casts, overriding, pending); err != nil {
			return err
		}
	}

	return nil
}

func columnPosition(table bundle.Table, name string) int {
	for i, column := range table.Columns {
		if column.Name == name {
			return i
		}
	}

	return -1
}

func insertBatchSize2(columns []bundle.Column) int {
	if len(columns) == 0 {
		return 1
	}

	size := maxInsertParams / len(columns)
	if size > keyBatch {
		size = keyBatch
	}

	return max(size, 1)
}

func insertShape2(columns []bundle.Column) (names []string, casts []string) {
	names = make([]string, 0, len(columns))
	casts = make([]string, 0, len(columns))

	for _, column := range columns {
		names = append(names, column.Name)
		casts = append(casts, column.SourceType)
	}

	return names, casts
}

// insertableColumns2 leaves generated columns out: the target recomputes them
// from the same expression.
func insertableColumns2(table bundle.Table) []bundle.Column {
	columns := make([]bundle.Column, 0, len(table.Columns))
	for _, column := range table.Columns {
		if column.Generation != "" {
			continue
		}

		columns = append(columns, column)
	}

	return columns
}

func hasAlwaysIdentity(table bundle.Table) bool {
	for _, column := range table.Columns {
		if column.Identity == "always" {
			return true
		}
	}

	return false
}

func insertRows2(ctx context.Context, tx *sql.Tx, table string, names, casts []string, overriding bool,
	rows [][]any,
) error {
	if len(names) == 0 {
		query := "INSERT INTO " + quoteTable(table) + " DEFAULT VALUES"

		for range rows {
			if _, err := tx.ExecContext(ctx, query); err != nil {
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

	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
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

func addConstraints2(ctx context.Context, tx *sql.Tx, manifest bundle.Manifest, foreign bool) error {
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

			if _, err := tx.ExecContext(ctx, query); err != nil {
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
func resetSequences2(ctx context.Context, tx *sql.Tx, manifest bundle.Manifest) error {
	for _, table := range manifest.Tables {
		for _, column := range table.Columns {
			if column.Identity == "" && !column.Serial {
				continue
			}

			var sequence sql.NullString
			if err := tx.QueryRowContext(ctx, "SELECT pg_get_serial_sequence($1, $2)",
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

			if _, err := tx.ExecContext(ctx, query, sequence.String); err != nil {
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
