package pg

import (
	"context"
	"database/sql"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/transfer"
	"matto.club/vetrina/schema"
)

// Progress reports one table finished.
type Progress = transfer.Progress

// ExportOptions is one export run.
type ExportOptions = transfer.ExportOptions

// Export reads the slice from Postgres and writes a bundle.
func Export(ctx context.Context, db *sql.DB, cat *schema.Catalog, opts ExportOptions) (*bundle.Manifest, error) {
	return transfer.Export(ctx, db, cat, postgresDriver{}, opts)
}

// Export reads a slice from the opened Postgres source.
func (s *Source) Export(ctx context.Context, cat *schema.Catalog,
	opts transfer.ExportOptions,
) (*bundle.Manifest, error) {
	return Export(ctx, s.db, cat, opts)
}
