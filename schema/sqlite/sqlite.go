// Package sqlite reads a SQLite schema into the neutral schema model.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"matto.club/vetrina/schema"
	"matto.club/vetrina/schema/dialect"
)

type pkColumn struct {
	position int
	name     string
}

const (
	hiddenColumnVirtual = 2
	hiddenColumnStored  = 3
	checkKeywordLength  = 5
)

// Load reads the main database. SQLite has no schemas beyond main, so the
// named list is only accepted to keep the reader interface uniform.
func Load(ctx context.Context, db *sql.DB, schemas ...string) (*schema.Catalog, error) {
	if len(schemas) > 0 {
		wanted := false
		for _, name := range schemas {
			if name == "" || name == "main" {
				wanted = true

				break
			}
		}
		if !wanted {
			return schema.New(schema.SQLite, nil, nil)
		}
	}

	tables, err := listTables(ctx, db)
	if err != nil {
		return nil, err
	}

	out := make([]schema.Table, 0, len(tables))
	var keys []schema.ForeignKey
	for _, name := range tables {
		table, fks, err := readTable(ctx, db, name)
		if err != nil {
			return nil, err
		}

		out = append(out, *table)
		keys = append(keys, fks...)
	}

	return schema.New(schema.SQLite, out, keys)
}

// LoadTable reads one table. SQLite has one schema, so schemaName is ignored.
func LoadTable(ctx context.Context, db *sql.DB, _, tableName string) (*schema.Table, error) {
	if tableName == "" {
		return nil, fmt.Errorf("table name is empty")
	}

	table, _, err := readTable(ctx, db, tableName)

	return table, err
}

func listTables(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("list tables: %w", err)
		}

		names = append(names, name)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}

	return names, nil
}

func readTable(ctx context.Context, db *sql.DB, name string) (*schema.Table, []schema.ForeignKey, error) {
	var createSQL sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&createSQL)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil, fmt.Errorf("table %q is not in the source", name)
		}

		return nil, nil, fmt.Errorf("read table %q: %w", name, err)
	}

	table := &schema.Table{
		Schema:       "main",
		Name:         name,
		Kind:         schema.TableOrdinary,
		WithoutRowID: strings.Contains(strings.ToUpper(createSQL.String), "WITHOUT ROWID"),
	}

	columns, primary, err := readColumns(ctx, db, name, table.WithoutRowID)
	if err != nil {
		return nil, nil, err
	}
	table.Columns = columns
	if len(primary) > 0 {
		table.Constraints = append(table.Constraints, schema.Constraint{
			Name:       "PRIMARY",
			Kind:       schema.ConstraintPrimary,
			Definition: "PRIMARY KEY (" + quoteList(primary) + ")",
			Columns:    primary,
		})
	}

	indexes, uniqueConstraints, err := readIndexes(ctx, db, name)
	if err != nil {
		return nil, nil, err
	}
	table.Indexes = indexes
	table.Constraints = append(table.Constraints, uniqueConstraints...)

	table.Constraints = append(table.Constraints, readChecks(createSQL.String)...)

	fks, foreignConstraints, err := readForeignKeys(ctx, db, name)
	if err != nil {
		return nil, nil, err
	}
	table.Constraints = append(table.Constraints, foreignConstraints...)

	return table, fks, nil
}

//nolint:cyclop,funlen // the reader maps every column fact at once.
func readColumns(ctx context.Context, db *sql.DB, tableName string, withoutRowID bool) (
	[]schema.Column, []string, error,
) {
	query := fmt.Sprintf("PRAGMA table_xinfo(%s)", dialect.Literal(tableName))
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("read columns of %q: %w", tableName, err)
	}
	defer func() { _ = rows.Close() }()

	var columns []schema.Column
	var pk []pkColumn

	for rows.Next() {
		var (
			cid          int
			name, ctype  string
			notNull      int
			pkPosition   int
			defaultValue sql.NullString
			hidden       int
		)

		if err := rows.Scan(&cid, &name, &ctype, &notNull, &defaultValue, &pkPosition, &hidden); err != nil {
			return nil, nil, fmt.Errorf("read columns of %q: %w", tableName, err)
		}

		mode := schema.GenerationNone
		switch hidden {
		case hiddenColumnVirtual:
			mode = schema.GenerationVirtual
		case hiddenColumnStored:
			mode = schema.GenerationStored
		}

		columnDefault := ""
		if defaultValue.Valid {
			columnDefault = defaultValue.String
		}

		precision, scale, maxLength := typeModifiers(ctype)
		columns = append(columns, schema.Column{
			Name:       name,
			Ordinal:    cid + 1,
			Type:       ctype,
			Nullable:   notNull == 0,
			Default:    columnDefault,
			Generation: mode,
			Precision:  precision,
			Scale:      scale,
			MaxLength:  maxLength,
		})

		if pkPosition > 0 {
			pk = append(pk, pkColumn{position: pkPosition, name: name})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read columns of %q: %w", tableName, err)
	}

	sortPK(pk)
	if len(pk) == 1 && !withoutRowID {
		for i := range columns {
			if columns[i].Name == pk[0].name && strings.EqualFold(baseType(columns[i].Type), "INTEGER") {
				columns[i].Identity = schema.IdentityByDefault
				columns[i].Sequence = "rowid"

				break
			}
		}
	}
	primary := make([]string, len(pk))
	for i := range pk {
		primary[i] = pk[i].name
	}

	return columns, primary, nil
}

func sortPK(columns []pkColumn) {
	for i := 1; i < len(columns); i++ {
		for j := i; j > 0 && columns[j].position < columns[j-1].position; j-- {
			columns[j], columns[j-1] = columns[j-1], columns[j]
		}
	}
}

func readIndexes(ctx context.Context, db *sql.DB, tableName string) (
	[]schema.Index, []schema.Constraint, error,
) {
	query := fmt.Sprintf("PRAGMA index_list(%s)", dialect.Literal(tableName))
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("read indexes of %q: %w", tableName, err)
	}
	defer func() { _ = rows.Close() }()

	var indexes []schema.Index
	var constraints []schema.Constraint
	for rows.Next() {
		var (
			seq, unique, partial int
			name, origin         string
		)
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			return nil, nil, fmt.Errorf("read indexes of %q: %w", tableName, err)
		}
		if origin == "pk" {
			continue
		}

		columns, err := indexColumns(ctx, db, name)
		if err != nil {
			return nil, nil, err
		}

		definition, predicate, err := indexDefinition(ctx, db, name, tableName, columns, unique != 0)
		if err != nil {
			return nil, nil, err
		}

		indexes = append(indexes, schema.Index{
			Name:       name,
			Unique:     unique != 0,
			Columns:    columns,
			Predicate:  predicate,
			Definition: definition,
		})

		if origin == "u" {
			constraints = append(constraints, schema.Constraint{
				Name:       name,
				Kind:       schema.ConstraintUnique,
				Definition: "UNIQUE (" + quoteList(columns) + ")",
				Columns:    columns,
			})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read indexes of %q: %w", tableName, err)
	}

	return indexes, constraints, nil
}

func indexColumns(ctx context.Context, db *sql.DB, indexName string) ([]string, error) {
	query := fmt.Sprintf("PRAGMA index_info(%s)", dialect.Literal(indexName))
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read columns of index %q: %w", indexName, err)
	}
	defer func() { _ = rows.Close() }()

	var columns []string
	for rows.Next() {
		var seqno, cid int
		var name sql.NullString
		if err := rows.Scan(&seqno, &cid, &name); err != nil {
			return nil, fmt.Errorf("read columns of index %q: %w", indexName, err)
		}
		if name.Valid {
			columns = append(columns, name.String)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read columns of index %q: %w", indexName, err)
	}

	return columns, nil
}

func indexDefinition(ctx context.Context, db *sql.DB, indexName, tableName string, columns []string, unique bool) (
	string, string, error,
) {
	var definition sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?`, indexName).Scan(&definition)
	if err != nil && err != sql.ErrNoRows {
		return "", "", fmt.Errorf("read definition of index %q: %w", indexName, err)
	}

	predicate := ""
	if definition.Valid {
		upper := strings.ToUpper(definition.String)
		if at := strings.Index(upper, " WHERE "); at >= 0 {
			predicate = strings.TrimSpace(definition.String[at+len(" WHERE "):])
		}

		return definition.String, predicate, nil
	}

	keyword := "INDEX"
	if unique {
		keyword = "UNIQUE INDEX"
	}

	return "CREATE " + keyword + " " + dialect.Identifier(indexName) + " ON " +
		dialect.Identifier(tableName) + " (" + quoteList(columns) + ")", predicate, nil
}

//nolint:cyclop,funlen // each row can add columns to a composite foreign key.
func readForeignKeys(ctx context.Context, db *sql.DB, tableName string) (
	[]schema.ForeignKey, []schema.Constraint, error,
) {
	query := fmt.Sprintf("PRAGMA foreign_key_list(%s)", dialect.Literal(tableName))
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("read foreign keys of %q: %w", tableName, err)
	}
	defer func() { _ = rows.Close() }()

	type group struct {
		parent     string
		onUpdate   string
		onDelete   string
		childCols  []string
		parentCols []string
	}
	var groups []group
	lastID := -1
	for rows.Next() {
		var (
			id, seq            int
			parent, from       string
			to                 sql.NullString
			onUpdate, onDelete string
			match              string
		)
		if err := rows.Scan(&id, &seq, &parent, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			return nil, nil, fmt.Errorf("read foreign keys of %q: %w", tableName, err)
		}

		if id != lastID {
			groups = append(groups, group{parent: parent, onUpdate: onUpdate, onDelete: onDelete})
			lastID = id
		}
		groups[len(groups)-1].childCols = append(groups[len(groups)-1].childCols, from)
		if to.Valid {
			groups[len(groups)-1].parentCols = append(groups[len(groups)-1].parentCols, to.String)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read foreign keys of %q: %w", tableName, err)
	}

	var keys []schema.ForeignKey
	var constraints []schema.Constraint
	for _, g := range groups {
		keys = append(keys, schema.ForeignKey{
			ChildSchema:   "main",
			ChildTable:    tableName,
			ChildColumns:  g.childCols,
			ParentSchema:  "main",
			ParentTable:   g.parent,
			ParentColumns: g.parentCols,
			OnDelete:      g.onDelete,
			OnUpdate:      g.onUpdate,
		})

		definition := "FOREIGN KEY (" + quoteList(g.childCols) + ") REFERENCES " +
			dialect.Identifier(g.parent) + " (" + quoteList(g.parentCols) + ")"
		if g.onDelete != "" && !strings.EqualFold(g.onDelete, "NO ACTION") {
			definition += " ON DELETE " + g.onDelete
		}
		if g.onUpdate != "" && !strings.EqualFold(g.onUpdate, "NO ACTION") {
			definition += " ON UPDATE " + g.onUpdate
		}

		constraints = append(constraints, schema.Constraint{
			Kind:          schema.ConstraintForeign,
			Definition:    definition,
			Columns:       g.childCols,
			ParentSchema:  "main",
			ParentTable:   g.parent,
			ParentColumns: g.parentCols,
			OnDelete:      g.onDelete,
			OnUpdate:      g.onUpdate,
		})
	}

	return keys, constraints, nil
}

func readChecks(createSQL string) []schema.Constraint {
	var constraints []schema.Constraint
	for _, expression := range checkExpressions(createSQL) {
		constraints = append(constraints, schema.Constraint{
			Kind:       schema.ConstraintCheck,
			Definition: "CHECK (" + expression + ")",
		})
	}

	return constraints
}

// checkExpressions finds CHECK (...) clauses outside quoted strings. SQLite
// keeps check expressions only in the CREATE TABLE text, so there is no catalog
// view to ask.
//
//nolint:cyclop // the scan keeps quoted text and balanced parentheses.
func checkExpressions(sql string) []string {
	var out []string
	for i := 0; i < len(sql); i++ {
		if i+checkKeywordLength > len(sql) {
			break
		}
		if sql[i] == '\'' || sql[i] == '"' || sql[i] == '`' {
			i = skipQuoted(sql, i)

			continue
		}
		if !strings.EqualFold(sql[i:i+checkKeywordLength], "CHECK") {
			continue
		}
		if (i > 0 && isWordByte(sql[i-1])) ||
			(i+checkKeywordLength < len(sql) && isWordByte(sql[i+checkKeywordLength])) {
			continue
		}

		j := i + checkKeywordLength
		for j < len(sql) && unicode.IsSpace(rune(sql[j])) {
			j++
		}
		if j >= len(sql) || sql[j] != '(' {
			continue
		}

		expression, end := balanced(sql, j)
		if end < 0 {
			break
		}

		out = append(out, strings.TrimSpace(expression))
		i = end
	}

	return out
}

func skipQuoted(s string, at int) int {
	quote := s[at]
	for i := at + 1; i < len(s); i++ {
		if s[i] != quote {
			continue
		}
		if i+1 < len(s) && s[i+1] == quote {
			i++

			continue
		}

		return i
	}

	return len(s) - 1
}

func balanced(s string, open int) (string, int) {
	depth := 0
	var quote byte
	for i := open; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++

					continue
				}
				quote = 0
			}

			continue
		}

		switch c {
		case '\'', '"', '`':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[open+1 : i], i
			}
		}
	}

	return "", -1
}

func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func baseType(ctype string) string {
	if at := strings.Index(ctype, "("); at >= 0 {
		return strings.TrimSpace(ctype[:at])
	}

	return strings.TrimSpace(ctype)
}

func typeModifiers(ctype string) (int, int, int) {
	open := strings.Index(ctype, "(")
	if open < 0 || !strings.HasSuffix(ctype, ")") {
		return 0, 0, 0
	}

	parts := strings.Split(ctype[open+1:len(ctype)-1], ",")
	first := intParam(parts, 0)
	second := intParam(parts, 1)
	switch strings.ToUpper(baseType(ctype)) {
	case "VARCHAR", "CHAR", "CHARACTER", "NVARCHAR", "NCHAR", "CLOB", "TEXT":
		return 0, 0, first
	case "DECIMAL", "NUMERIC":
		return first, second, 0
	default:
		return 0, 0, 0
	}
}

func intParam(parts []string, index int) int {
	if index >= len(parts) {
		return 0
	}
	value, _ := strconv.Atoi(strings.TrimSpace(parts[index]))

	return value
}

func quoteList(columns []string) string {
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = dialect.Identifier(column)
	}

	return strings.Join(quoted, ", ")
}
