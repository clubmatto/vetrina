// Package clickhouse reads a ClickHouse schema into the neutral schema model.
package clickhouse

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"matto.club/vetrina/schema"
)

const tablesQuery = `
SELECT t.database, t.name, t.sorting_key,
       c.name, c.position, c.type, c.default_kind, c.default_expression
FROM system.tables AS t
LEFT JOIN system.columns AS c
  ON c.database = t.database AND c.table = t.name
WHERE t.database NOT IN ('system', 'INFORMATION_SCHEMA', 'information_schema')
  AND t.engine NOT IN ('System', 'InformationSchema', 'View', 'MaterializedView', 'Dictionary', 'Distributed')`

// Load reads every table in the named databases, or every non-system database
// when none are named.
func Load(ctx context.Context, db *sql.DB, schemas ...string) (*schema.Catalog, error) {
	tables, err := loadTables(ctx, db, "", "")
	if err != nil {
		return nil, err
	}

	if len(schemas) > 0 {
		tables = filterTables(tables, schemas)
	}

	return schema.New(schema.ClickHouse, tables, nil)
}

// LoadTable reads one table. An empty database means currentDatabase().
func LoadTable(ctx context.Context, db *sql.DB, database, table string) (*schema.Table, error) {
	if table == "" {
		return nil, fmt.Errorf("table name is empty")
	}

	tables, err := loadTables(ctx, db, database, table)
	if err != nil {
		return nil, err
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("table %q is not in the source", qualified(database, table))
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

func loadTables(ctx context.Context, db *sql.DB, database, table string) ([]schema.Table, error) {
	query := tablesQuery
	var args []any
	if table != "" {
		query += `
  AND t.database = COALESCE(NULLIF(?, ''), currentDatabase())
  AND t.name = ?`
		args = append(args, database, table)
	}
	query += "\nORDER BY t.database, t.name, c.position"

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readTables(rows)
}

type rowIter interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

func readTables(rows rowIter) ([]schema.Table, error) {
	var tables []schema.Table

	last := -1
	lastKey := ""
	for rows.Next() {
		var (
			database, table, sortingKey string
			column                      sql.NullString
			position                    sql.NullInt64
			columnType, kind, expr      sql.NullString
		)

		if err := rows.Scan(&database, &table, &sortingKey,
			&column, &position, &columnType, &kind, &expr); err != nil {
			return nil, fmt.Errorf("read tables: %w", err)
		}

		key := database + "." + table
		if last < 0 || key != lastKey {
			tables = append(tables, schema.Table{
				Schema:     database,
				Name:       table,
				Kind:       schema.TableOrdinary,
				SortingKey: splitKey(sortingKey),
			})
			last = len(tables) - 1
			lastKey = key
		}

		if !column.Valid || !columnType.Valid {
			continue
		}

		native := columnType.String
		mode, columnDefault, generated := defaultMode(kind.String, expr.String)
		precision, scale, maxLength := typeModifiers(native)

		tables[last].Columns = append(tables[last].Columns, schema.Column{
			Name:       column.String,
			Ordinal:    int(position.Int64),
			Type:       native,
			Nullable:   isNullable(native),
			Default:    columnDefault,
			Generated:  generated,
			Generation: mode,
			Array:      isArray(native),
			MaxLength:  maxLength,
			Precision:  precision,
			Scale:      scale,
			EnumValues: enumValues(native),
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}

	return tables, nil
}

func defaultMode(kind, expression string) (schema.Generation, string, string) {
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case "MATERIALIZED":
		return schema.GenerationStored, "", expression
	case "ALIAS", "EPHEMERAL":
		return schema.GenerationVirtual, "", expression
	case "DEFAULT", "":
		if expression == "" {
			return schema.GenerationNone, "", ""
		}

		return schema.GenerationNone, expression, ""
	default:
		return schema.GenerationNone, expression, ""
	}
}

func splitKey(key string) []string {
	key = strings.TrimSpace(key)
	key = strings.TrimPrefix(key, "(")
	key = strings.TrimSuffix(key, ")")
	if key == "" {
		return nil
	}

	parts := strings.Split(key, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}

	return out
}

func isNullable(native string) bool {
	native = strings.TrimSpace(native)
	if strings.HasPrefix(native, "LowCardinality(") && strings.HasSuffix(native, ")") {
		native = native[len("LowCardinality(") : len(native)-1]
	}

	return strings.HasPrefix(native, "Nullable(")
}

//nolint:cyclop // ClickHouse types nest wrappers and enum labels.
func enumValues(native string) []string {
	native = strings.TrimSpace(native)
	for _, wrapper := range []string{"Nullable(", "LowCardinality(", "Array("} {
		if strings.HasPrefix(native, wrapper) && strings.HasSuffix(native, ")") {
			return enumValues(native[len(wrapper) : len(native)-1])
		}
	}

	if !strings.HasPrefix(native, "Enum8(") && !strings.HasPrefix(native, "Enum16(") {
		return nil
	}

	inner := native[strings.Index(native, "(")+1 : strings.LastIndex(native, ")")]
	var values []string
	for _, part := range splitTopLevel(inner) {
		if eq := strings.Index(part, "="); eq >= 0 {
			part = part[:eq]
		}
		part = strings.TrimSpace(part)
		if len(part) >= 2 && (part[0] == '\'' || part[0] == '"') && part[len(part)-1] == part[0] {
			quote := part[0]
			part = part[1 : len(part)-1]
			part = strings.ReplaceAll(part, string([]byte{quote, quote}), string(quote))
		}
		if part != "" {
			values = append(values, part)
		}
	}

	return values
}

//nolint:cyclop // the quote state machine handles escapes and doubled quotes.
func splitTopLevel(s string) []string {
	var parts []string
	var current strings.Builder
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			current.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				current.WriteByte(s[i+1])
				i++

				continue
			}
			if c == quote {
				if i+1 < len(s) && s[i+1] == quote {
					current.WriteByte(s[i+1])
					i++

					continue
				}
				quote = 0
			}

			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			current.WriteByte(c)

			continue
		}
		if c == ',' {
			parts = append(parts, current.String())
			current.Reset()

			continue
		}
		current.WriteByte(c)
	}
	parts = append(parts, current.String())

	return parts
}

func isArray(native string) bool {
	native = strings.TrimSpace(native)
	native = strings.TrimPrefix(native, "Nullable(")
	native = strings.TrimSuffix(native, ")")

	return strings.HasPrefix(native, "Array(")
}

func typeModifiers(native string) (int, int, int) {
	base, params := splitType(native)

	switch strings.ToLower(base) {
	case "decimal":
		precision, scale := 0, 0
		if len(params) > 0 {
			precision, _ = strconv.Atoi(params[0])
		}
		if len(params) > 1 {
			scale, _ = strconv.Atoi(params[1])
		}

		return precision, scale, 0
	case "datetime64":
		precision := 0
		if len(params) > 0 {
			precision, _ = strconv.Atoi(params[0])
		}

		return precision, 0, 0
	case "fixedstring":
		maxLength := 0
		if len(params) > 0 {
			maxLength, _ = strconv.Atoi(params[0])
		}

		return 0, 0, maxLength
	default:
		return 0, 0, 0
	}
}

func splitType(native string) (string, []string) {
	open := strings.Index(native, "(")
	if open < 0 || !strings.HasSuffix(native, ")") {
		return native, nil
	}

	base := strings.TrimSpace(native[:open])
	body := native[open+1 : len(native)-1]
	parts := strings.Split(body, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}

	return base, parts
}

func qualified(database, table string) string {
	if database == "" {
		return table
	}

	return database + "." + table
}
