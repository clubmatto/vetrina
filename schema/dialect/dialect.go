// Package dialect holds the quoting and literal helpers every engine reader and
// SQL builder spells the same way.
package dialect

import "strings"

// Identifier quotes a table or column name so the caller's spelling reaches the
// engine unchanged. Double quotes are the SQL standard and what PostgreSQL and
// ClickHouse read.
func Identifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// MySQLIdentifier quotes a name for MySQL, which does not read double quoted
// identifiers by default.
func MySQLIdentifier(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// Literal quotes a string value for dialects that need one inline.
func Literal(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
