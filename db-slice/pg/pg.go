// Package pg reads a Postgres catalog for db-slice: the tables, their columns,
// and the foreign keys between them.
//
// Introspection reads pg_catalog rather than information_schema, because only
// pg_catalog exposes composite foreign keys with their column order, which is
// what the closure follows.
package pg

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/lib/pq"

	"matto.club/vetrina/db-slice/catalog"
)

// tablesQuery returns one row per column of every user table, ordered so the
// rows of a table are adjacent.
//
// Partitioned tables are included as their parent, and their partitions are
// left out: a slice cuts the logical table, and the partitions follow it.
const tablesQuery = `
SELECT n.nspname, c.relname, a.attname, NOT a.attnotnull
FROM pg_catalog.pg_class AS c
JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
JOIN pg_catalog.pg_attribute AS a ON a.attrelid = c.oid
WHERE c.relkind IN ('r', 'p')
  AND NOT c.relispartition
  AND a.attnum > 0
  AND NOT a.attisdropped
  AND n.nspname !~ '^pg_'
  AND n.nspname <> 'information_schema'
ORDER BY n.nspname, c.relname, a.attnum`

// foreignKeysQuery returns one row per column pair of every foreign key,
// ordered so the pairs of a key are adjacent and in key order.
//
// The LATERAL unnest walks conkey and confkey together, which keeps composite
// keys in the order the constraint declares.
const foreignKeysQuery = `
SELECT con.oid::bigint, con.conname,
       cn.nspname, c.relname, ca.attname,
       pn.nspname, p.relname, pa.attname
FROM pg_catalog.pg_constraint AS con
JOIN pg_catalog.pg_class AS c ON c.oid = con.conrelid
JOIN pg_catalog.pg_namespace AS cn ON cn.oid = c.relnamespace
JOIN pg_catalog.pg_class AS p ON p.oid = con.confrelid
JOIN pg_catalog.pg_namespace AS pn ON pn.oid = p.relnamespace
JOIN LATERAL unnest(con.conkey, con.confkey) WITH ORDINALITY
     AS k(child_attnum, parent_attnum, ord) ON TRUE
JOIN pg_catalog.pg_attribute AS ca
     ON ca.attrelid = c.oid AND ca.attnum = k.child_attnum
JOIN pg_catalog.pg_attribute AS pa
     ON pa.attrelid = p.oid AND pa.attnum = k.parent_attnum
WHERE con.contype = 'f'
  AND NOT c.relispartition
  AND NOT p.relispartition
  AND cn.nspname !~ '^pg_'
  AND cn.nspname <> 'information_schema'
ORDER BY con.oid, k.ord`

// rowIter is the part of *sql.Rows the readers need. Tests stand in for it so
// the row grouping is checked without a database.
type rowIter interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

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

// Catalog reads the schema of the source.
func (s *Source) Catalog(ctx context.Context) (*catalog.Catalog, error) {
	return Load(ctx, s.db)
}

// Close releases the connection.
func (s *Source) Close() error {
	return s.db.Close()
}

// Load builds a catalog from an open connection.
func Load(ctx context.Context, db *sql.DB) (*catalog.Catalog, error) {
	tables, err := loadTables(ctx, db)
	if err != nil {
		return nil, err
	}

	keys, err := loadForeignKeys(ctx, db)
	if err != nil {
		return nil, err
	}

	return catalog.New(tables, keys)
}

func loadTables(ctx context.Context, db *sql.DB) ([]catalog.Table, error) {
	rows, err := db.QueryContext(ctx, tablesQuery)
	if err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readTables(rows)
}

func loadForeignKeys(ctx context.Context, db *sql.DB) ([]catalog.ForeignKey, error) {
	rows, err := db.QueryContext(ctx, foreignKeysQuery)
	if err != nil {
		return nil, fmt.Errorf("read foreign keys: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readForeignKeys(rows)
}

// readTables groups adjacent column rows into tables.
func readTables(rows rowIter) ([]catalog.Table, error) {
	var tables []catalog.Table

	last := -1
	for rows.Next() {
		var schema, table, column string

		var nullable bool
		if err := rows.Scan(&schema, &table, &column, &nullable); err != nil {
			return nil, fmt.Errorf("read tables: %w", err)
		}

		name := schema + "." + table
		if last < 0 || tables[last].Name != name {
			tables = append(tables, catalog.Table{Name: name})
			last = len(tables) - 1
		}

		tables[last].Columns = append(tables[last].Columns, catalog.Column{Name: column, Nullable: nullable})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}

	return tables, nil
}

// readForeignKeys groups adjacent column pairs into foreign keys.
func readForeignKeys(rows rowIter) ([]catalog.ForeignKey, error) {
	var keys []catalog.ForeignKey

	last, lastOID := -1, int64(-1)
	for rows.Next() {
		var oid int64

		var name, childSchema, childTable, childColumn string

		var parentSchema, parentTable, parentColumn string
		if err := rows.Scan(&oid, &name, &childSchema, &childTable, &childColumn,
			&parentSchema, &parentTable, &parentColumn); err != nil {
			return nil, fmt.Errorf("read foreign keys: %w", err)
		}

		if last < 0 || oid != lastOID {
			keys = append(keys, catalog.ForeignKey{
				Name:        name,
				ChildTable:  childSchema + "." + childTable,
				ParentTable: parentSchema + "." + parentTable,
			})
			last, lastOID = len(keys)-1, oid
		}

		keys[last].ChildColumns = append(keys[last].ChildColumns, childColumn)
		keys[last].ParentColumns = append(keys[last].ParentColumns, parentColumn)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read foreign keys: %w", err)
	}

	return keys, nil
}
