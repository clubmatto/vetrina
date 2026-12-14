// Package clickhouse implements the ClickHouse side of db-slice: opening a
// source, exporting a slice, and loading one.
package clickhouse

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/ClickHouse/clickhouse-go/v2"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/transfer"
	"matto.club/vetrina/schema"
	schemach "matto.club/vetrina/schema/clickhouse"
)

// Progress reports one table finished.
type Progress = transfer.Progress

// ExportOptions is one export run.
type ExportOptions = transfer.ExportOptions

// LoadProgress reports one table loaded.
type LoadProgress = transfer.LoadProgress

// LoadOptions is one load run.
type LoadOptions = transfer.LoadOptions

// LoadedTable is one table a load created, as the CLI reports it.
type LoadedTable = transfer.LoadedTable

// LoadResult summarizes a load in either bundle format.
type LoadResult = transfer.LoadResult

// TargetExistsError means the target already holds one of the slice's tables.
type TargetExistsError = transfer.TargetExistsError

// Source is a ClickHouse database a slice is read from.
type Source struct {
	db *sql.DB
}

// Open connects to a ClickHouse source.
func Open(ctx context.Context, dsn string) (*Source, error) {
	db, err := sql.Open("clickhouse", dsn)
	if err != nil {
		return nil, fmt.Errorf("open source: %w", err)
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("reach source: %w", err)
	}

	return &Source{db: db}, nil
}

// Catalog reads the schema of the source through the public reader.
func (s *Source) Catalog(ctx context.Context) (*schema.Catalog, error) {
	return schemach.Load(ctx, s.db)
}

// DB exposes the connection, for the export and load paths.
func (s *Source) DB() *sql.DB {
	return s.db
}

// Engine names the database engine this source opens.
func (s *Source) Engine() string {
	return "clickhouse"
}

// Close releases the connection.
func (s *Source) Close() error {
	return s.db.Close()
}

// Export reads the slice from ClickHouse and writes a bundle.
func Export(ctx context.Context, db *sql.DB, cat *schema.Catalog, opts ExportOptions) (*bundle.Manifest, error) {
	return transfer.Export(ctx, db, cat, clickhouseDriver{}, opts)
}

// Load creates the target database objects and loads a bundle into them.
func Load(ctx context.Context, db *sql.DB, dir string, opts LoadOptions) (*LoadResult, error) {
	return transfer.Load(ctx, db, dir, clickhouseLoadDriver{}, opts)
}

// Export reads a slice from the opened ClickHouse source.
func (s *Source) Export(ctx context.Context, cat *schema.Catalog,
	opts transfer.ExportOptions,
) (*bundle.Manifest, error) {
	return Export(ctx, s.db, cat, opts)
}

// Load loads a bundle into the opened ClickHouse target.
func (s *Source) Load(ctx context.Context, dir string,
	opts transfer.LoadOptions,
) (*transfer.LoadResult, error) {
	return Load(ctx, s.db, dir, opts)
}
