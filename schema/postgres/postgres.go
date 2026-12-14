// Package postgres reads a PostgreSQL schema into the neutral schema model.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"matto.club/vetrina/schema"
)

const tableColumnsQuery = `
SELECT n.nspname, c.relname, c.relkind::text, a.atttypid,
       a.attname, a.attnum,
       format_type(a.atttypid, a.atttypmod),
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
  AND n.nspname <> 'information_schema'`

// The constraint query returns one row per child column, so it does not need a
// driver-specific array scanner. The parent side is joined by ordinality to keep
// composite foreign keys in declaration order.
const constraintsQuery = `
SELECT cn.nspname, c.relname, con.conname, con.contype::text,
       pg_get_constraintdef(con.oid, true),
       con.confdeltype::text, con.confupdtype::text,
       ca.attname,
       COALESCE(pn.nspname, ''), COALESCE(p.relname, ''), pa.attname
FROM pg_catalog.pg_constraint AS con
JOIN pg_catalog.pg_class AS c ON c.oid = con.conrelid
JOIN pg_catalog.pg_namespace AS cn ON cn.oid = c.relnamespace
LEFT JOIN pg_catalog.pg_class AS p ON p.oid = con.confrelid
LEFT JOIN pg_catalog.pg_namespace AS pn ON pn.oid = p.relnamespace
LEFT JOIN LATERAL unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord) ON TRUE
LEFT JOIN pg_catalog.pg_attribute AS ca
       ON ca.attrelid = con.conrelid AND ca.attnum = k.attnum
LEFT JOIN LATERAL unnest(con.confkey) WITH ORDINALITY AS pk(attnum, ord)
       ON pk.ord = k.ord
LEFT JOIN pg_catalog.pg_attribute AS pa
       ON pa.attrelid = con.confrelid AND pa.attnum = pk.attnum
WHERE con.contype IN ('p', 'u', 'c', 'f', 'x')
  AND NOT c.relispartition
  AND cn.nspname !~ '^pg_'
  AND cn.nspname <> 'information_schema'`

const indexesQuery = `
SELECT n.nspname, t.relname, i.relname, x.indisunique,
       pg_get_indexdef(x.indexrelid, 0, true),
       COALESCE(pg_get_expr(x.indpred, x.indrelid), ''),
       pg_get_indexdef(x.indexrelid, k, true)
FROM pg_catalog.pg_index AS x
JOIN pg_catalog.pg_class AS t ON t.oid = x.indrelid
JOIN pg_catalog.pg_namespace AS n ON n.oid = t.relnamespace
JOIN pg_catalog.pg_class AS i ON i.oid = x.indexrelid
LEFT JOIN LATERAL generate_series(1, x.indnkeyatts) AS k ON TRUE
WHERE NOT x.indisprimary
  AND n.nspname !~ '^pg_'
  AND n.nspname <> 'information_schema'`

// rowIter is the part of *sql.Rows the readers need. Tests stand in for it so
// row grouping is checked without a database.
type rowIter interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

// Load reads every table in the named schemas, or every non-system schema when
// none are named.
func Load(ctx context.Context, db *sql.DB, schemas ...string) (*schema.Catalog, error) {
	tables, err := loadTables(ctx, db, "", "")
	if err != nil {
		return nil, err
	}

	constraints, keys, err := loadConstraints(ctx, db, "", "")
	if err != nil {
		return nil, err
	}

	indexes, err := loadIndexes(ctx, db, "", "")
	if err != nil {
		return nil, err
	}

	tables, err = attach(tables, constraints, indexes)
	if err != nil {
		return nil, err
	}

	if len(schemas) > 0 {
		tables = filterTables(tables, schemas)
		included := make(map[string]bool, len(tables))
		for _, table := range tables {
			included[table.Key()] = true
		}

		filtered := keys[:0]
		for _, fk := range keys {
			if included[fk.ChildKey()] && included[fk.ParentKey()] {
				filtered = append(filtered, fk)
			}
		}
		keys = filtered
	}

	return schema.New(schema.Postgres, tables, keys)
}

// LoadTable reads one table. An empty schema means the connection's current
// schema.
func LoadTable(ctx context.Context, db *sql.DB, schemaName, tableName string) (*schema.Table, error) {
	if tableName == "" {
		return nil, fmt.Errorf("table name is empty")
	}

	tables, err := loadTables(ctx, db, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("table %q is not in the source", qualified(schemaName, tableName))
	}

	constraints, _, err := loadConstraints(ctx, db, schemaName, tableName)
	if err != nil {
		return nil, err
	}

	indexes, err := loadIndexes(ctx, db, schemaName, tableName)
	if err != nil {
		return nil, err
	}

	tables, err = attach(tables, constraints, indexes)
	if err != nil {
		return nil, err
	}

	return &tables[0], nil
}

func filterTables(tables []schema.Table, schemas []string) []schema.Table {
	wanted := make(map[string]bool, len(schemas))
	for _, name := range schemas {
		wanted[name] = true
	}

	out := make([]schema.Table, 0, len(tables))
	for _, table := range tables {
		if wanted[table.Schema] {
			out = append(out, table)
		}
	}

	return out
}

func loadTables(ctx context.Context, db *sql.DB, schemaName, tableName string) ([]schema.Table, error) {
	enums, err := loadEnums(ctx, db)
	if err != nil {
		return nil, err
	}

	query, args := filteredQuery(tableColumnsQuery, "n.nspname", "c.relname",
		schemaName, tableName,
		"ORDER BY n.nspname, c.relname, a.attnum")

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readTables(rows, enums)
}

func loadEnums(ctx context.Context, db *sql.DB) (map[int64][]string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT t.oid, e.enumlabel
FROM pg_catalog.pg_type AS t
JOIN pg_catalog.pg_enum AS e ON e.enumtypid = t.oid
ORDER BY t.oid, e.enumsortorder`)
	if err != nil {
		return nil, fmt.Errorf("read enum values: %w", err)
	}
	defer func() { _ = rows.Close() }()

	enums := make(map[int64][]string)
	for rows.Next() {
		var oid int64
		var label string
		if err := rows.Scan(&oid, &label); err != nil {
			return nil, fmt.Errorf("read enum values: %w", err)
		}

		enums[oid] = append(enums[oid], label)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read enum values: %w", err)
	}

	return enums, nil
}

func loadConstraints(ctx context.Context, db *sql.DB, schemaName, tableName string) (
	[]tableConstraint, []schema.ForeignKey, error,
) {
	query, args := filteredQuery(constraintsQuery, "cn.nspname", "c.relname",
		schemaName, tableName,
		"ORDER BY cn.nspname, c.relname, con.conname, k.ord")

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("read constraints: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readConstraints(rows)
}

func loadIndexes(ctx context.Context, db *sql.DB, schemaName, tableName string) (
	[]tableIndex, error,
) {
	query, args := filteredQuery(indexesQuery, "n.nspname", "t.relname",
		schemaName, tableName,
		"ORDER BY n.nspname, t.relname, i.relname, k")

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read indexes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readIndexes(rows)
}

func filteredQuery(base, schemaColumn, tableColumn, schemaName, tableName, order string) (string, []any) {
	if tableName == "" {
		return base + "\n" + order, nil
	}

	query := fmt.Sprintf(`%s
  AND %s = COALESCE(NULLIF($1, ''), current_schema())
  AND %s = $2
%s`, base, schemaColumn, tableColumn, order)

	return query, []any{schemaName, tableName}
}

type tableConstraint struct {
	Table      string
	Constraint schema.Constraint
}

type tableIndex struct {
	Table string
	Index schema.Index
}

//nolint:funlen // the reader maps every column fact at once.
func readTables(rows rowIter, enums map[int64][]string) ([]schema.Table, error) {
	var tables []schema.Table

	last := -1
	lastKey := ""
	for rows.Next() {
		var (
			schemaName, tableName, relkind, column, columnType string
			identity, generated, sequence                      string
			defaultExpr                                        string
			ordinal                                            int
			typeOID                                            int64
			nullable                                           bool
		)

		if err := rows.Scan(&schemaName, &tableName, &relkind, &typeOID, &column, &ordinal,
			&columnType, &nullable, &defaultExpr, &identity, &generated, &sequence); err != nil {
			return nil, fmt.Errorf("read tables: %w", err)
		}

		key := schemaName + "." + tableName
		if last < 0 || key != lastKey {
			tables = append(tables, schema.Table{
				Schema: schemaName,
				Name:   tableName,
				Kind:   tableKind(relkind),
			})
			last = len(tables) - 1
			lastKey = key
		}

		columnType, maxLength, precision, scale, array := typeModifiers(columnType)
		mode := generationMode(generated)
		columnDefault := defaultExpr
		generatedExpr := ""
		if mode != schema.GenerationNone {
			generatedExpr = defaultExpr
			columnDefault = ""
		}

		tables[last].Columns = append(tables[last].Columns, schema.Column{
			Name:       column,
			Ordinal:    ordinal,
			Type:       columnType,
			Nullable:   nullable,
			Default:    columnDefault,
			Identity:   identityMode(identity),
			Sequence:   sequence,
			Generated:  generatedExpr,
			Generation: mode,
			Array:      array,
			MaxLength:  maxLength,
			Precision:  precision,
			Scale:      scale,
			EnumValues: append([]string(nil), enums[typeOID]...),
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}

	return tables, nil
}

func tableKind(relkind string) schema.TableKind {
	if relkind == "p" {
		return schema.TablePartitioned
	}

	return schema.TableOrdinary
}

func identityMode(value string) schema.Identity {
	switch strings.TrimSpace(value) {
	case "a":
		return schema.IdentityAlways
	case "d":
		return schema.IdentityByDefault
	default:
		return schema.IdentityNone
	}
}

func generationMode(value string) schema.Generation {
	switch strings.TrimSpace(value) {
	case "s":
		return schema.GenerationStored
	case "v":
		return schema.GenerationVirtual
	default:
		return schema.GenerationNone
	}
}

// typeModifiers parses the modifiers format_type includes in the native
// rendering. The reader keeps the engine's spelling and exposes the numeric
// facts on the side.
func typeModifiers(native string) (string, int, int, int, bool) {
	array := strings.HasSuffix(native, "[]")
	base := strings.TrimSuffix(native, "[]")

	open := strings.Index(base, "(")
	close := strings.LastIndex(base, ")")
	if open < 0 || close < open {
		return native, 0, 0, 0, array
	}

	lower := strings.ToLower(base[:open])
	params := strings.Split(base[open+1:close], ",")
	first := atoi(strings.TrimSpace(params[0]))
	second := 0
	if len(params) > 1 {
		second = atoi(strings.TrimSpace(params[1]))
	}

	switch {
	case strings.Contains(lower, "character varying") || strings.Contains(lower, "character"):
		return native, first, 0, 0, array
	case strings.Contains(lower, "numeric") || strings.Contains(lower, "decimal"):
		return native, 0, first, second, array
	case strings.Contains(lower, "timestamp") || strings.Contains(lower, "time"):
		return native, 0, 0, 0, array
	}

	return native, 0, 0, 0, array
}

const decimalBase = 10

func atoi(value string) int {
	n := 0
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*decimalBase + int(r-'0')
	}

	return n
}

//nolint:cyclop,funlen // each row can add columns and a foreign key tuple.
func readConstraints(rows rowIter) ([]tableConstraint, []schema.ForeignKey, error) {
	var constraints []tableConstraint
	var keys []schema.ForeignKey

	lastKey := ""
	var current *tableConstraint
	var currentFK *schema.ForeignKey
	for rows.Next() {
		var (
			childSchema, childTable, name, kind, definition string
			onDelete, onUpdate                              string
			childColumn                                     sql.NullString
			parentSchema, parentTable                       string
			parentColumn                                    sql.NullString
		)

		if err := rows.Scan(&childSchema, &childTable, &name, &kind, &definition,
			&onDelete, &onUpdate, &childColumn,
			&parentSchema, &parentTable, &parentColumn); err != nil {
			return nil, nil, fmt.Errorf("read constraints: %w", err)
		}

		key := childSchema + "." + childTable + "\x00" + name
		if key != lastKey {
			constraint := schema.Constraint{
				Name:       name,
				Kind:       constraintKind(kind),
				Definition: definition,
				OnDelete:   referentialAction(onDelete),
				OnUpdate:   referentialAction(onUpdate),
			}
			if parentTable != "" {
				constraint.ParentSchema = parentSchema
				constraint.ParentTable = parentTable
			}

			constraints = append(constraints, tableConstraint{
				Table:      childSchema + "." + childTable,
				Constraint: constraint,
			})
			current = &constraints[len(constraints)-1]
			lastKey = key

			currentFK = nil
			if constraint.Kind == schema.ConstraintForeign {
				fk := schema.ForeignKey{
					Name:         name,
					ChildSchema:  childSchema,
					ChildTable:   childTable,
					ParentSchema: parentSchema,
					ParentTable:  parentTable,
					OnDelete:     constraint.OnDelete,
					OnUpdate:     constraint.OnUpdate,
				}
				keys = append(keys, fk)
				currentFK = &keys[len(keys)-1]
			}
		}

		if childColumn.Valid {
			current.Constraint.Columns = append(current.Constraint.Columns, childColumn.String)
		}
		if parentColumn.Valid {
			current.Constraint.ParentColumns = append(current.Constraint.ParentColumns, parentColumn.String)
			if currentFK != nil {
				currentFK.ParentColumns = append(currentFK.ParentColumns, parentColumn.String)
			}
		}
		if currentFK != nil && childColumn.Valid {
			currentFK.ChildColumns = append(currentFK.ChildColumns, childColumn.String)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read constraints: %w", err)
	}

	return constraints, keys, nil
}

func constraintKind(value string) schema.ConstraintKind {
	switch strings.TrimSpace(value) {
	case "p":
		return schema.ConstraintPrimary
	case "u":
		return schema.ConstraintUnique
	case "c":
		return schema.ConstraintCheck
	case "f":
		return schema.ConstraintForeign
	case "x":
		return schema.ConstraintExclude
	default:
		return schema.ConstraintKind(value)
	}
}

func referentialAction(value string) string {
	switch strings.TrimSpace(value) {
	case "a":
		return "NO ACTION"
	case "r":
		return "RESTRICT"
	case "c":
		return "CASCADE"
	case "n":
		return "SET NULL"
	case "d":
		return "SET DEFAULT"
	default:
		return ""
	}
}

func readIndexes(rows rowIter) ([]tableIndex, error) {
	var indexes []tableIndex

	lastKey := ""
	var current *tableIndex
	for rows.Next() {
		var (
			schemaName, tableName, indexName, definition, predicate string
			unique                                                  bool
			column                                                  sql.NullString
		)

		if err := rows.Scan(&schemaName, &tableName, &indexName, &unique,
			&definition, &predicate, &column); err != nil {
			return nil, fmt.Errorf("read indexes: %w", err)
		}

		key := schemaName + "." + tableName + "\x00" + indexName
		if key != lastKey {
			indexes = append(indexes, tableIndex{
				Table: schemaName + "." + tableName,
				Index: schema.Index{
					Name:       indexName,
					Unique:     unique,
					Predicate:  predicate,
					Definition: definition,
				},
			})
			current = &indexes[len(indexes)-1]
			lastKey = key
		}

		if column.Valid {
			current.Index.Columns = append(current.Index.Columns, column.String)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read indexes: %w", err)
	}

	return indexes, nil
}

func attach(tables []schema.Table, constraints []tableConstraint, indexes []tableIndex) (
	[]schema.Table, error,
) {
	index := make(map[string]int, len(tables))
	for i := range tables {
		index[tables[i].Key()] = i
	}

	for _, row := range constraints {
		i, ok := index[row.Table]
		if !ok {
			return nil, fmt.Errorf("constraint %q names unknown table %q",
				row.Constraint.Name, row.Table)
		}

		tables[i].Constraints = append(tables[i].Constraints, row.Constraint)
	}

	for _, row := range indexes {
		i, ok := index[row.Table]
		if !ok {
			return nil, fmt.Errorf("index %q names unknown table %q", row.Index.Name, row.Table)
		}

		tables[i].Indexes = append(tables[i].Indexes, row.Index)
	}

	return tables, nil
}

func qualified(schemaName, tableName string) string {
	if schemaName == "" {
		return tableName
	}

	return schemaName + "." + tableName
}
