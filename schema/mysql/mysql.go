// Package mysql reads a MySQL or MariaDB schema into the neutral schema model.
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"matto.club/vetrina/schema"
	"matto.club/vetrina/schema/dialect"
)

const systemDatabases = `'information_schema', 'mysql', 'performance_schema', 'sys'`

const columnsQuery = `
SELECT c.TABLE_SCHEMA, c.TABLE_NAME, c.COLUMN_NAME, c.ORDINAL_POSITION,
       c.COLUMN_TYPE, c.IS_NULLABLE, c.COLUMN_DEFAULT,
       c.EXTRA, c.GENERATION_EXPRESSION,
       c.CHARACTER_MAXIMUM_LENGTH, c.NUMERIC_PRECISION, c.NUMERIC_SCALE
FROM information_schema.COLUMNS AS c
JOIN information_schema.TABLES AS t
  ON t.TABLE_SCHEMA = c.TABLE_SCHEMA AND t.TABLE_NAME = c.TABLE_NAME
WHERE t.TABLE_TYPE = 'BASE TABLE'
  AND c.TABLE_SCHEMA NOT IN (` + systemDatabases + `)`

const constraintsQuery = `
SELECT k.TABLE_SCHEMA, k.TABLE_NAME, k.CONSTRAINT_NAME, tc.CONSTRAINT_TYPE,
       k.COLUMN_NAME, k.ORDINAL_POSITION,
       k.REFERENCED_TABLE_SCHEMA, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME,
       r.UPDATE_RULE, r.DELETE_RULE
FROM information_schema.TABLE_CONSTRAINTS AS tc
JOIN information_schema.KEY_COLUMN_USAGE AS k
  ON k.CONSTRAINT_SCHEMA = tc.CONSTRAINT_SCHEMA
 AND k.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
 AND k.TABLE_SCHEMA = tc.TABLE_SCHEMA
 AND k.TABLE_NAME = tc.TABLE_NAME
LEFT JOIN information_schema.REFERENTIAL_CONSTRAINTS AS r
  ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA
 AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME
 AND r.TABLE_NAME = k.TABLE_NAME
WHERE tc.CONSTRAINT_TYPE IN ('PRIMARY KEY', 'UNIQUE', 'FOREIGN KEY')
  AND tc.TABLE_SCHEMA NOT IN (` + systemDatabases + `)`

const checksQuery = `
SELECT tc.TABLE_SCHEMA, tc.TABLE_NAME, tc.CONSTRAINT_NAME, cc.CHECK_CLAUSE
FROM information_schema.TABLE_CONSTRAINTS AS tc
JOIN information_schema.CHECK_CONSTRAINTS AS cc
  ON cc.CONSTRAINT_SCHEMA = tc.CONSTRAINT_SCHEMA
 AND cc.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
WHERE tc.CONSTRAINT_TYPE = 'CHECK'
  AND tc.TABLE_SCHEMA NOT IN (` + systemDatabases + `)`

const indexesQuery = `
SELECT s.TABLE_SCHEMA, s.TABLE_NAME, s.INDEX_NAME, s.NON_UNIQUE,
       s.COLUMN_NAME
FROM information_schema.STATISTICS AS s
WHERE s.TABLE_SCHEMA NOT IN (` + systemDatabases + `)
  AND s.INDEX_NAME <> 'PRIMARY'`

// Load reads every table in the named databases, or every non-system database
// when none are named.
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

	return schema.New(schema.MySQL, tables, keys)
}

// LoadTable reads one table. An empty schema means DATABASE().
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
	query, args := filteredQuery(columnsQuery, "c.TABLE_SCHEMA", "c.TABLE_NAME",
		schemaName, tableName,
		"ORDER BY c.TABLE_SCHEMA, c.TABLE_NAME, c.ORDINAL_POSITION")

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}
	defer func() { _ = rows.Close() }()

	return readTables(rows)
}

type tableConstraint struct {
	Table      string
	Constraint schema.Constraint
}

type tableIndex struct {
	Table string
	Index schema.Index
}

func loadConstraints(ctx context.Context, db *sql.DB, schemaName, tableName string) (
	[]tableConstraint, []schema.ForeignKey, error,
) {
	query, args := filteredQuery(constraintsQuery, "k.TABLE_SCHEMA", "k.TABLE_NAME",
		schemaName, tableName,
		"ORDER BY k.TABLE_SCHEMA, k.TABLE_NAME, k.CONSTRAINT_NAME, k.ORDINAL_POSITION")

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("read constraints: %w", err)
	}
	defer func() { _ = rows.Close() }()

	constraints, keys, err := readConstraints(rows)
	if err != nil {
		return nil, nil, err
	}

	checks, err := loadChecks(ctx, db, schemaName, tableName)
	if err != nil {
		return nil, nil, err
	}

	return append(constraints, checks...), keys, nil
}

func loadChecks(ctx context.Context, db *sql.DB, schemaName, tableName string) ([]tableConstraint, error) {
	query, args := filteredQuery(checksQuery, "tc.TABLE_SCHEMA", "tc.TABLE_NAME",
		schemaName, tableName,
		"ORDER BY tc.TABLE_SCHEMA, tc.TABLE_NAME, tc.CONSTRAINT_NAME")

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		if isMissingCheckConstraints(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("read check constraints: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var checks []tableConstraint
	for rows.Next() {
		var schemaName, tableName, name, clause string
		if err := rows.Scan(&schemaName, &tableName, &name, &clause); err != nil {
			return nil, fmt.Errorf("read check constraints: %w", err)
		}

		checks = append(checks, tableConstraint{
			Table: schemaName + "." + tableName,
			Constraint: schema.Constraint{
				Name:       name,
				Kind:       schema.ConstraintCheck,
				Definition: "CONSTRAINT " + dialect.MySQLIdentifier(name) + " CHECK (" + clause + ")",
			},
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read check constraints: %w", err)
	}

	return checks, nil
}

func isMissingCheckConstraints(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "check_constraints")
}

func loadIndexes(ctx context.Context, db *sql.DB, schemaName, tableName string) ([]tableIndex, error) {
	query, args := filteredQuery(indexesQuery, "s.TABLE_SCHEMA", "s.TABLE_NAME",
		schemaName, tableName,
		"ORDER BY s.TABLE_SCHEMA, s.TABLE_NAME, s.INDEX_NAME, s.SEQ_IN_INDEX")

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
  AND %s = COALESCE(NULLIF(?, ''), DATABASE())
  AND %s = ?
%s`, base, schemaColumn, tableColumn, order)

	return query, []any{schemaName, tableName}
}

type rowIter interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

//nolint:cyclop,funlen // the reader maps every column fact at once.
func readTables(rows rowIter) ([]schema.Table, error) {
	var tables []schema.Table

	last := -1
	lastKey := ""
	for rows.Next() {
		var (
			schemaName, tableName, column, columnType, nullable string
			extra, generationExpression                         string
			defaultValue                                        sql.NullString
			ordinal                                             int
			maxLength, precision, scale                         sql.NullInt64
		)

		if err := rows.Scan(&schemaName, &tableName, &column, &ordinal,
			&columnType, &nullable, &defaultValue, &extra, &generationExpression,
			&maxLength, &precision, &scale); err != nil {
			return nil, fmt.Errorf("read tables: %w", err)
		}

		key := schemaName + "." + tableName
		if last < 0 || key != lastKey {
			tables = append(tables, schema.Table{
				Schema: schemaName,
				Name:   tableName,
				Kind:   schema.TableOrdinary,
			})
			last = len(tables) - 1
			lastKey = key
		}

		lowerExtra := strings.ToLower(extra)
		mode := schema.GenerationNone
		switch {
		case strings.Contains(lowerExtra, "virtual generated"):
			mode = schema.GenerationVirtual
		case strings.Contains(lowerExtra, "stored generated"):
			mode = schema.GenerationStored
		}

		identity := schema.IdentityNone
		if strings.Contains(lowerExtra, "auto_increment") {
			identity = schema.IdentityByDefault
		}

		columnDefault := ""
		if defaultValue.Valid {
			columnDefault = defaultValue.String
		}
		generated := ""
		if mode != schema.GenerationNone {
			columnDefault = ""
			generated = generationExpression
		} else if defaultValue.Valid {
			columnDefault = renderDefault(columnType, columnDefault, extra)
		}

		tables[last].Columns = append(tables[last].Columns, schema.Column{
			Name:       column,
			Ordinal:    ordinal,
			Type:       columnType,
			Nullable:   strings.EqualFold(nullable, "YES"),
			Default:    columnDefault,
			Identity:   identity,
			Generated:  generated,
			Generation: mode,
			MaxLength:  intValue(maxLength),
			Precision:  intValue(precision),
			Scale:      intValue(scale),
			EnumValues: enumValues(columnType),
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read tables: %w", err)
	}

	return tables, nil
}

// renderDefault turns information_schema's COLUMN_DEFAULT into a SQL
// expression a same-engine CREATE TABLE can replay. A literal is quoted; an
// expression keeps its spelling and is parenthesized where MySQL requires it.
//
//nolint:cyclop // The branches are the MySQL default-value cases.
func renderDefault(columnType, value, extra string) string {
	trimmed := strings.TrimSpace(value)
	if strings.Contains(strings.ToUpper(extra), "DEFAULT_GENERATED") {
		return renderDefaultExpression(trimmed)
	}

	base := strings.ToLower(strings.TrimSpace(columnType))
	if at := strings.IndexAny(base, "( "); at >= 0 {
		base = strings.TrimSpace(base[:at])
	}

	upper := strings.ToUpper(trimmed)
	if (base == "timestamp" || base == "datetime") &&
		(strings.HasPrefix(upper, "CURRENT_TIMESTAMP") || strings.HasPrefix(upper, "NOW(")) {
		return trimmed
	}
	if base == "bit" && (strings.HasPrefix(trimmed, "b'") ||
		strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0b")) {
		return trimmed
	}

	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `'`, `''`)

	return "'" + escaped + "'"
}

func renderDefaultExpression(value string) string {
	upper := strings.ToUpper(value)
	if strings.HasPrefix(upper, "CURRENT_TIMESTAMP") ||
		strings.HasPrefix(upper, "CURRENT_DATE") ||
		strings.HasPrefix(upper, "CURRENT_TIME") ||
		strings.HasPrefix(upper, "NOW(") {
		return value
	}
	if strings.HasPrefix(value, "(") && strings.HasSuffix(value, ")") {
		return value
	}

	return "(" + value + ")"
}

func intValue(value sql.NullInt64) int {
	if !value.Valid {
		return 0
	}

	return int(value.Int64)
}

// enumValues returns the permitted values of an ENUM or SET column. A SET
// column accepts combinations, so the list is still a fact about the type.
//
//nolint:cyclop // enum labels contain quotes and escapes.
func enumValues(columnType string) []string {
	open := strings.Index(columnType, "(")
	if open < 0 || !strings.HasSuffix(columnType, ")") {
		return nil
	}

	kind := strings.ToLower(strings.TrimSpace(columnType[:open]))
	if kind != "enum" && kind != "set" {
		return nil
	}

	body := columnType[open+1 : len(columnType)-1]
	var (
		values  []string
		current strings.Builder
		inValue bool
	)
	for i := 0; i < len(body); i++ {
		char := body[i]
		if !inValue {
			inValue = char == '\''

			continue
		}
		if char != '\'' {
			current.WriteByte(char)

			continue
		}
		if i+1 < len(body) && body[i+1] == '\'' {
			current.WriteByte('\'')
			i++

			continue
		}

		values = append(values, current.String())
		current.Reset()
		inValue = false
	}
	if inValue {
		return nil
	}

	return values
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
			childSchema, childTable, name, kind, childColumn string
			parentSchema, parentTable, parentColumn          sql.NullString
			updateRule, deleteRule                           sql.NullString
			ordinal                                          int
		)

		if err := rows.Scan(&childSchema, &childTable, &name, &kind, &childColumn, &ordinal,
			&parentSchema, &parentTable, &parentColumn, &updateRule, &deleteRule); err != nil {
			return nil, nil, fmt.Errorf("read constraints: %w", err)
		}

		key := childSchema + "." + childTable + "\x00" + name
		if key != lastKey {
			constraint := schema.Constraint{
				Name:     name,
				Kind:     constraintKind(kind),
				OnDelete: ruleValue(deleteRule),
				OnUpdate: ruleValue(updateRule),
			}
			if parentTable.Valid {
				constraint.ParentSchema = parentSchema.String
				constraint.ParentTable = parentTable.String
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
					ParentSchema: parentSchema.String,
					ParentTable:  parentTable.String,
					OnDelete:     constraint.OnDelete,
					OnUpdate:     constraint.OnUpdate,
				}
				keys = append(keys, fk)
				currentFK = &keys[len(keys)-1]
			}
		}

		current.Constraint.Columns = append(current.Constraint.Columns, childColumn)
		if parentColumn.Valid {
			current.Constraint.ParentColumns = append(current.Constraint.ParentColumns, parentColumn.String)
			if currentFK != nil {
				currentFK.ChildColumns = append(currentFK.ChildColumns, childColumn)
				currentFK.ParentColumns = append(currentFK.ParentColumns, parentColumn.String)
			}
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read constraints: %w", err)
	}

	for i := range constraints {
		if constraints[i].Constraint.Kind == schema.ConstraintCheck {
			continue
		}

		constraints[i].Constraint.Definition = renderConstraint(constraints[i].Constraint)
	}

	return constraints, keys, nil
}

func constraintKind(value string) schema.ConstraintKind {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "PRIMARY KEY":
		return schema.ConstraintPrimary
	case "UNIQUE":
		return schema.ConstraintUnique
	case "FOREIGN KEY":
		return schema.ConstraintForeign
	case "CHECK":
		return schema.ConstraintCheck
	default:
		return schema.ConstraintKind(strings.ToLower(value))
	}
}

func ruleValue(value sql.NullString) string {
	if !value.Valid {
		return ""
	}

	return strings.TrimSpace(value.String)
}

func renderConstraint(constraint schema.Constraint) string {
	columns := quotedColumns(constraint.Columns)

	switch constraint.Kind {
	case schema.ConstraintPrimary:
		return "PRIMARY KEY (" + columns + ")"
	case schema.ConstraintUnique:
		return "UNIQUE KEY " + dialect.MySQLIdentifier(constraint.Name) + " (" + columns + ")"
	case schema.ConstraintForeign:
		parent := dialect.MySQLIdentifier(constraint.ParentTable)
		if constraint.ParentSchema != "" {
			parent = dialect.MySQLIdentifier(constraint.ParentSchema) + "." + parent
		}

		out := "CONSTRAINT " + dialect.MySQLIdentifier(constraint.Name) +
			" FOREIGN KEY (" + columns + ") REFERENCES " + parent +
			" (" + quotedColumns(constraint.ParentColumns) + ")"
		if constraint.OnDelete != "" {
			out += " ON DELETE " + constraint.OnDelete
		}
		if constraint.OnUpdate != "" {
			out += " ON UPDATE " + constraint.OnUpdate
		}

		return out
	default:
		return ""
	}
}

func quotedColumns(columns []string) string {
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = dialect.MySQLIdentifier(column)
	}

	return strings.Join(quoted, ", ")
}

func readIndexes(rows rowIter) ([]tableIndex, error) {
	var indexes []tableIndex

	lastKey := ""
	var current *tableIndex
	for rows.Next() {
		var (
			schemaName, tableName, indexName, column string
			nonUnique                                int
		)

		if err := rows.Scan(&schemaName, &tableName, &indexName, &nonUnique, &column); err != nil {
			return nil, fmt.Errorf("read indexes: %w", err)
		}

		key := schemaName + "." + tableName + "\x00" + indexName
		if key != lastKey {
			unique := nonUnique == 0
			indexes = append(indexes, tableIndex{
				Table: schemaName + "." + tableName,
				Index: schema.Index{
					Name:       indexName,
					Unique:     unique,
					Definition: renderIndex(schemaName, tableName, indexName, unique, nil),
				},
			})
			current = &indexes[len(indexes)-1]
			lastKey = key
		}

		current.Index.Columns = append(current.Index.Columns, column)
		current.Index.Definition = renderIndex(schemaName, tableName, indexName,
			current.Index.Unique, current.Index.Columns)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read indexes: %w", err)
	}

	return indexes, nil
}

func renderIndex(schemaName, tableName, indexName string, unique bool, columns []string) string {
	keyword := "INDEX"
	if unique {
		keyword = "UNIQUE INDEX"
	}

	table := dialect.MySQLIdentifier(tableName)
	if schemaName != "" {
		table = dialect.MySQLIdentifier(schemaName) + "." + table
	}

	return "CREATE " + keyword + " " + dialect.MySQLIdentifier(indexName) +
		" ON " + table + " (" + quotedColumns(columns) + ")"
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
