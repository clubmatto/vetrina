package transfer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"

	"matto.club/vetrina/db-slice/bundle"
)

// maxInsertParams keeps one insert statement under the protocol's parameter
// limit. maxBatchRows caps rows per insert independently of column count.
const (
	maxInsertParams = 30_000
	maxBatchRows    = 500
)

// LoadProgress reports one table loaded.
type LoadProgress struct {
	Table string
	Rows  int64
}

// LoadOptions is one load run. AllowCrossEngine is the paid seam: the free
// loaders leave it false and the Pro session turns it on.
type LoadOptions struct {
	Report           func(LoadProgress)
	AllowCrossEngine bool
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

// CrossEngineError means a free loader was asked to move a bundle into a
// different engine.
type CrossEngineError struct {
	Source string
	Target string
}

func (e *CrossEngineError) Error() string {
	return fmt.Sprintf("loading a %s bundle into %s needs cross-engine support", e.Source, e.Target)
}

// Runner is the part of a connection or transaction a load uses.
type Runner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// RowWriter is one table's open bulk insert stream.
type RowWriter interface {
	WriteRow(ctx context.Context, values []any) error
	Close(ctx context.Context) error
}

// BulkLoader is an optional LoadDriver capability. A driver that implements it
// can stream a whole table through the engine's bulk path. Returning a nil
// RowWriter and no error falls back to InsertRows.
type BulkLoader interface {
	BulkLoad(ctx context.Context, runner Runner, table bundle.Table,
		columns []bundle.Column) (RowWriter, error)
}

// LoadDriver is the target engine's half of a load.
type LoadDriver interface {
	// Name is the target engine.
	Name() string

	// Transactional reports whether the driver's DDL, inserts, and constraints
	// can all run in one transaction. MySQL DDL commits implicitly; ClickHouse
	// has no transactions.
	Transactional() bool

	// CheckTargetFree returns the bundled tables that already exist.
	CheckTargetFree(ctx context.Context, runner Runner, manifest bundle.Manifest) ([]string, error)

	// CreateSchemas creates the bundle's namespaces before any table.
	CreateSchemas(ctx context.Context, runner Runner, manifest bundle.Manifest) error

	// CreateTable creates one table. sameEngine is false for a cross-engine
	// load, where only canonical types are safe to use.
	CreateTable(ctx context.Context, runner Runner, table bundle.Table, sameEngine bool) error

	// InsertColumns are the columns the loader inserts, in manifest order.
	// Generated columns are recreated, not inserted, on a same-engine load.
	InsertColumns(table bundle.Table, sameEngine bool) []bundle.Column

	// LoadValue turns one canonical bundle value into the target's parameter.
	LoadValue(column bundle.Column, value any) (any, error)

	// InsertRows writes one batch of converted rows.
	InsertRows(ctx context.Context, runner Runner, table bundle.Table,
		columns []bundle.Column, rows [][]any) error

	// AddConstraints adds the table constraints. Foreign keys run in the second
	// pass, after every primary and unique key exists.
	AddConstraints(ctx context.Context, runner Runner, manifest bundle.Manifest,
		sameEngine, foreign bool) error

	// Finish runs the target's final steps: sequence or auto-increment resets,
	// sequence ownership, and so on.
	Finish(ctx context.Context, runner Runner, manifest bundle.Manifest, sameEngine bool) error
}

// Load loads a format 2 bundle into one engine.
//
//nolint:cyclop // Setup, engine checks, transaction, and result are one load.
func Load(ctx context.Context, db *sql.DB, dir string, driver LoadDriver, opts LoadOptions) (*LoadResult, error) {
	format, err := bundle.Format(dir)
	if err != nil {
		return nil, err
	}
	if format != bundle.FormatVersion {
		return nil, fmt.Errorf("bundle format %d is not loadable into %s", format, driver.Name())
	}

	source, err := bundle.Open(dir)
	if err != nil {
		return nil, err
	}

	sameEngine := source.Manifest.SourceEngine == driver.Name()
	if !sameEngine && !opts.AllowCrossEngine {
		return nil, &CrossEngineError{Source: source.Manifest.SourceEngine, Target: driver.Name()}
	}
	if !sameEngine {
		if err := validateCrossEngine(source.Manifest); err != nil {
			return nil, err
		}
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("hold a connection: %w", err)
	}
	defer func() { _ = conn.Close() }()

	var (
		runner Runner = conn
		tx     *sql.Tx
	)
	if driver.Transactional() {
		tx, err = conn.BeginTx(ctx, nil)
		if err != nil {
			return nil, fmt.Errorf("start load: %w", err)
		}
		defer func() { _ = tx.Rollback() }()
		runner = tx
	}

	if err := loadInto(ctx, runner, source, driver, sameEngine, opts); err != nil {
		return nil, err
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit load: %w", err)
		}
	}

	result := &LoadResult{Format: bundle.FormatVersion}
	for _, table := range source.Manifest.Tables {
		result.Tables = append(result.Tables, LoadedTable{Name: table.Key(), Rows: table.Rows})
	}

	return result, nil
}

func validateCrossEngine(manifest bundle.Manifest) error {
	for _, table := range manifest.Tables {
		for _, column := range table.Columns {
			if column.Canonical == "" {
				return fmt.Errorf("table %q column %q has type %q, which has no portable type",
					table.Key(), column.Name, column.SourceType)
			}
		}
	}

	return nil
}

func loadInto(ctx context.Context, runner Runner, source *bundle.Bundle,
	driver LoadDriver, sameEngine bool, opts LoadOptions,
) error {
	existing, err := driver.CheckTargetFree(ctx, runner, source.Manifest)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return &TargetExistsError{Tables: existing}
	}

	if err := driver.CreateSchemas(ctx, runner, source.Manifest); err != nil {
		return err
	}

	for _, table := range source.Manifest.Tables {
		if err := driver.CreateTable(ctx, runner, table, sameEngine); err != nil {
			return err
		}
	}

	if err := loadRows(ctx, runner, source, driver, sameEngine, opts); err != nil {
		return err
	}

	// Foreign keys come after every primary and unique key they depend on.
	if err := driver.AddConstraints(ctx, runner, source.Manifest, sameEngine, false); err != nil {
		return err
	}
	if err := driver.AddConstraints(ctx, runner, source.Manifest, sameEngine, true); err != nil {
		return err
	}

	return driver.Finish(ctx, runner, source.Manifest, sameEngine)
}

func loadRows(ctx context.Context, runner Runner, source *bundle.Bundle,
	driver LoadDriver, sameEngine bool, opts LoadOptions,
) error {
	for _, table := range source.Manifest.Tables {
		rows, err := source.Rows(table)
		if err != nil {
			return err
		}

		if err := insertTable(ctx, runner, table, rows, driver, sameEngine); err != nil {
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

//nolint:gocognit,cyclop,funlen // Streaming, batching, and conversion share one loop.
func insertTable(ctx context.Context, runner Runner, table bundle.Table, rows *bundle.Rows,
	driver LoadDriver, sameEngine bool,
) (retErr error) {
	columns := driver.InsertColumns(table, sameEngine)
	positions := make([]int, len(columns))
	for i, column := range columns {
		positions[i] = columnPosition(table, column.Name)
		if positions[i] < 0 {
			return fmt.Errorf("table %q has no column %q", table.Key(), column.Name)
		}
	}

	var writer RowWriter
	if bulk, ok := driver.(BulkLoader); ok && len(columns) > 0 {
		w, err := bulk.BulkLoad(ctx, runner, table, columns)
		if err != nil {
			return err
		}
		writer = w
	}
	if writer != nil {
		defer func() {
			if writer == nil {
				return
			}
			if closeErr := writer.Close(ctx); closeErr != nil {
				retErr = errors.Join(retErr, closeErr)
			}
		}()
	}

	batch := insertBatchSize(len(columns))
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
			value, err := driver.LoadValue(column, row[positions[i]])
			if err != nil {
				return fmt.Errorf("convert %q column %q: %w", table.Key(), column.Name, err)
			}
			values[i] = value
		}

		if writer != nil {
			if err := writer.WriteRow(ctx, values); err != nil {
				return err
			}

			continue
		}

		pending = append(pending, values)
		if len(pending) == batch {
			if err := driver.InsertRows(ctx, runner, table, columns, pending); err != nil {
				return err
			}

			pending = pending[:0]
		}
	}

	if writer != nil {
		closeErr := writer.Close(ctx)
		writer = nil

		return closeErr
	}

	if len(pending) > 0 {
		if err := driver.InsertRows(ctx, runner, table, columns, pending); err != nil {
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

func insertBatchSize(columnCount int) int {
	if columnCount == 0 {
		return 1
	}

	size := maxInsertParams / columnCount
	if size > maxBatchRows {
		size = maxBatchRows
	}

	return max(size, 1)
}
