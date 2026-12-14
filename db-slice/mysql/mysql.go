// Package mysql implements the MySQL side of db-slice: opening a source,
// exporting a slice, and loading one.
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	_ "github.com/go-sql-driver/mysql"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/transfer"
	"matto.club/vetrina/schema"
	schemamysql "matto.club/vetrina/schema/mysql"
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

// Source is a MySQL database a slice is read from.
type Source struct {
	db *sql.DB
}

// Open connects to a MySQL source. The driver DSN is accepted as-is; a
// mysql:// URL is converted to it.
func Open(ctx context.Context, dsn string) (*Source, error) {
	db, err := sql.Open("mysql", normalizeDSN(dsn))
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
	return schemamysql.Load(ctx, s.db)
}

// DB exposes the connection, for the export and load paths.
func (s *Source) DB() *sql.DB {
	return s.db
}

// Engine names the database engine this source opens.
func (s *Source) Engine() string {
	return "mysql"
}

// Close releases the connection.
func (s *Source) Close() error {
	return s.db.Close()
}

// Export reads the slice from MySQL and writes a bundle.
func Export(ctx context.Context, db *sql.DB, cat *schema.Catalog, opts ExportOptions) (*bundle.Manifest, error) {
	return transfer.Export(ctx, db, cat, mysqlDriver{}, opts)
}

// Load creates the target database objects and loads a bundle into them.
func Load(ctx context.Context, db *sql.DB, dir string, opts LoadOptions) (*LoadResult, error) {
	return transfer.Load(ctx, db, dir, mysqlLoadDriver{}, opts)
}

// Export reads a slice from the opened MySQL source.
func (s *Source) Export(ctx context.Context, cat *schema.Catalog,
	opts transfer.ExportOptions,
) (*bundle.Manifest, error) {
	return Export(ctx, s.db, cat, opts)
}

// Load loads a bundle into the opened MySQL target.
func (s *Source) Load(ctx context.Context, dir string,
	opts transfer.LoadOptions,
) (*transfer.LoadResult, error) {
	return Load(ctx, s.db, dir, opts)
}

func normalizeDSN(dsn string) string {
	if !strings.HasPrefix(dsn, "mysql://") {
		return dsn
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		return dsn
	}

	user := ""
	if parsed.User != nil {
		user = parsed.User.Username()
		if password, ok := parsed.User.Password(); ok {
			user += ":" + password
		}
	}

	database := strings.TrimPrefix(parsed.Path, "/")
	dsn = user + "@tcp(" + parsed.Host + ")/" + database
	if parsed.RawQuery != "" {
		dsn += "?" + parsed.RawQuery
	}

	return dsn
}
