// Package pg implements the Postgres side of db-slice: reading a catalog,
// exporting a slice, and loading one.
package pg

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"

	"matto.club/vetrina/db-slice/catalog"
)

// tablesQuery returns one row per column of every user table, ordered so the
// rows of a table are adjacent.
//
// Partitioned tables are included as their parent, and their partitions are
// left out: a slice cuts the logical table, and the partitions follow it.
const tablesQuery = `
SELECT n.nspname, c.relname, c.relkind = 'p',
       a.attname, format_type(a.atttypid, a.atttypmod),
       NOT a.attnotnull,
       COALESCE(pg_get_expr(ad.adbin, ad.adrelid), ''),
       a.attidentity::text,
       a.attgenerated::text,
       COALESCE(pg_get_serial_sequence(format('%I.%I', n.nspname, c.relname), a.attname), '')
FROM pg_catalog.pg_class AS c
JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
JOIN pg_catalog.pg_attribute AS a ON a.attrelid = c.oid
LEFT JOIN pg_catalog.pg_attrdef AS ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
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

// constraintsQuery returns one row per constraint, with its columns resolved
// by name in key order.
const constraintsQuery = `
SELECT cn.nspname, c.relname, con.conname, con.contype::text,
       pg_get_constraintdef(con.oid, true),
       ARRAY(
           SELECT a.attname
           FROM unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord)
           JOIN pg_catalog.pg_attribute AS a
                ON a.attrelid = con.conrelid AND a.attnum = k.attnum
           ORDER BY k.ord
       ),
       COALESCE(pn.nspname, ''), COALESCE(p.relname, ''),
       COALESCE(ARRAY(
           SELECT a.attname
           FROM unnest(con.confkey) WITH ORDINALITY AS k(attnum, ord)
           JOIN pg_catalog.pg_attribute AS a
                ON a.attrelid = con.confrelid AND a.attnum = k.attnum
           ORDER BY k.ord
       ), '{}')
FROM pg_catalog.pg_constraint AS con
JOIN pg_catalog.pg_class AS c ON c.oid = con.conrelid
JOIN pg_catalog.pg_namespace AS cn ON cn.oid = c.relnamespace
LEFT JOIN pg_catalog.pg_class AS p ON p.oid = con.confrelid
LEFT JOIN pg_catalog.pg_namespace AS pn ON pn.oid = p.relnamespace
WHERE con.contype IN ('p', 'u', 'c', 'f')
  AND NOT c.relispartition
  AND cn.nspname !~ '^pg_'
  AND cn.nspname <> 'information_schema'
ORDER BY cn.nspname, c.relname, con.conname`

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
	return LoadCatalog(ctx, s.db)
}

// DB exposes the connection, for the export and load paths.
func (s *Source) DB() *sql.DB {
	return s.db
}

// Close releases the connection.
func (s *Source) Close() error {
	return s.db.Close()
}

// LoadCatalog builds a catalog from an open connection.
func LoadCatalog(ctx context.Context, db *sql.DB) (*catalog.Catalog, error) {
	tables, err := loadTables(ctx, db)
	if err != nil {
		return nil, err
	}

	keys, err := loadForeignKeys(ctx, db)
	if err != nil {
		return nil, err
	}

	constraints, err := loadConstraints(ctx, db)
	if err != nil {
		return nil, err
	}

	tables, err = attachConstraints(tables, constraints)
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

func loadConstraints(ctx context.Context, db *sql.DB) ([]tableConstraint, error) {
	rows, err := db.QueryContext(ctx, constraintsQuery)
	if err != nil {
		return nil, fmt.Errorf("read constraints: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readConstraints(rows)
}

// readTables groups adjacent column rows into tables.
func readTables(rows rowIter) ([]catalog.Table, error) {
	var tables []catalog.Table

	last := -1
	for rows.Next() {
		var (
			schema, table, column, columnType string
			defaultExpr, identity, generated  string
			serial                            string
			partitioned, nullable             bool
		)

		if err := rows.Scan(&schema, &table, &partitioned, &column, &columnType, &nullable,
			&defaultExpr, &identity, &generated, &serial); err != nil {
			return nil, fmt.Errorf("read tables: %w", err)
		}

		name := schema + "." + table
		if last < 0 || tables[last].Name != name {
			tables = append(tables, catalog.Table{Name: name, Partitioned: partitioned})
			last = len(tables) - 1
		}

		tables[last].Columns = append(tables[last].Columns, catalog.Column{
			Name:      column,
			Type:      columnType,
			Nullable:  nullable,
			Default:   defaultExpr,
			Identity:  identity,
			Serial:    serial != "",
			Generated: generated,
		})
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

// tableConstraint is one constraint row, before it is attached to its table.
type tableConstraint struct {
	Table      string
	Constraint catalog.Constraint
}

func readConstraints(rows rowIter) ([]tableConstraint, error) {
	var constraints []tableConstraint

	for rows.Next() {
		var (
			schema, table, name, kind, definition string
			parentSchema, parentTable             string
			columns, parentColumns                pq.StringArray
		)

		if err := rows.Scan(&schema, &table, &name, &kind, &definition,
			&columns, &parentSchema, &parentTable, &parentColumns); err != nil {
			return nil, fmt.Errorf("read constraints: %w", err)
		}

		constraint := catalog.Constraint{
			Name:          name,
			Type:          kind,
			Definition:    definition,
			Columns:       columns,
			ParentColumns: parentColumns,
		}
		if parentTable != "" {
			constraint.ParentTable = parentSchema + "." + parentTable
		}

		constraints = append(constraints, tableConstraint{Table: schema + "." + table, Constraint: constraint})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read constraints: %w", err)
	}

	return constraints, nil
}

func attachConstraints(tables []catalog.Table, constraints []tableConstraint) ([]catalog.Table, error) {
	index := make(map[string]int, len(tables))
	for i := range tables {
		index[tables[i].Name] = i
	}

	for _, row := range constraints {
		i, ok := index[row.Table]
		if !ok {
			return nil, fmt.Errorf("constraint %q names unknown table %q", row.Constraint.Name, row.Table)
		}

		tables[i].Constraints = append(tables[i].Constraints, row.Constraint)
	}

	return tables, nil
}
