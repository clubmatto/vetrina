// Package pg implements the Postgres side of db-slice: opening a source,
// exporting a slice, and loading one.
package pg

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/lib/pq"

	"matto.club/vetrina/schema"
	"matto.club/vetrina/schema/postgres"
)

// Source is a Postgres database a slice is read from.
type Source struct {
	db *sql.DB
}

// Open connects to a Postgres source. A bad DSN fails here rather than in the
// middle of the plan.
func Open(ctx context.Context, dsn string) (*Source, error) {
	db, err := sql.Open("postgres", dsn)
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
	return postgres.Load(ctx, s.db)
}

// DB exposes the connection, for the export and load paths.
func (s *Source) DB() *sql.DB {
	return s.db
}

// Engine names the database engine this source opens.
func (s *Source) Engine() string {
	return "postgres"
}

// Close releases the connection.
func (s *Source) Close() error {
	return s.db.Close()
}
