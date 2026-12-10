// Package slice defines what a slice takes: the root tables and the predicates
// that cut them, how far to follow the foreign key graph, and which columns to
// carry.
package slice

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Root is a table to slice, and the predicate that cuts it. An empty predicate
// means every row of the table.
type Root struct {
	Table     string
	Predicate string
}

// String renders the root in the form the command line accepts, table:predicate.
func (r Root) String() string {
	if r.Predicate == "" {
		return r.Table
	}

	return r.Table + ": " + r.Predicate
}

// ColumnSet selects the columns of one table. Include and Exclude are mutually
// exclusive. The zero value means every column.
type ColumnSet struct {
	Include []string
	Exclude []string
}

// FullSample keeps every root row. A smaller Sample is a percentage.
const FullSample = 100

// Spec is everything one slice needs to know before it touches a database.
type Spec struct {
	// Roots are the tables the slice starts from, each cut by its predicate.
	Roots []Root
	// Children is how many levels of dependent rows to follow.
	Children int
	// Parents reports whether foreign keys are followed upward. A slice that
	// drops a parent is usually broken, so this is on by default.
	Parents bool
	// ReferenceTables are copied whole and are not traversed.
	ReferenceTables []string
	// ExcludeTables are never traversed into.
	ExcludeTables []string
	// Columns selects columns per table. A table missing from the map keeps
	// every column.
	Columns map[string]ColumnSet
	// Sample is the percentage of root rows to take, from 1 to 100.
	Sample int
}

// ParseRoot parses a root spec: a table name, optionally followed by a colon
// and a SQL predicate. Only the first colon separates the two, so a predicate
// can carry casts such as now()::date.
func ParseRoot(value string) (Root, error) {
	table, predicate, cut := strings.Cut(value, ":")
	table = strings.TrimSpace(table)

	if err := validateName("table", table); err != nil {
		return Root{}, err
	}
	if !cut {
		return Root{Table: table}, nil
	}

	predicate = strings.TrimSpace(predicate)
	if predicate == "" {
		return Root{}, fmt.Errorf("table %q has an empty predicate after the colon", table)
	}

	return Root{Table: table, Predicate: predicate}, nil
}

// ParseTableList parses the values of a repeatable, comma separated table flag.
// A table listed twice is an error, because a duplicate usually means a typo.
func ParseTableList(values []string) ([]string, error) {
	var tables []string

	seen := make(map[string]bool)
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			table := strings.TrimSpace(part)
			if err := validateName("table", table); err != nil {
				return nil, err
			}
			if seen[table] {
				return nil, fmt.Errorf("table %q listed more than once", table)
			}

			seen[table] = true
			tables = append(tables, table)
		}
	}

	return tables, nil
}

// ParseColumns parses a column spec: a table name, a colon, and a comma
// separated column list.
func ParseColumns(value string) (string, []string, error) {
	table, list, cut := strings.Cut(value, ":")
	table = strings.TrimSpace(table)

	if err := validateName("table", table); err != nil {
		return "", nil, err
	}
	if !cut {
		return "", nil, fmt.Errorf("column spec %q is missing a colon", value)
	}
	if strings.TrimSpace(list) == "" {
		return "", nil, fmt.Errorf("column list for table %q is empty", table)
	}

	var columns []string

	seen := make(map[string]bool)
	for _, part := range strings.Split(list, ",") {
		column := strings.TrimSpace(part)
		if err := validateName("column", column); err != nil {
			return "", nil, err
		}
		if seen[column] {
			return "", nil, fmt.Errorf("column %q listed more than once for table %q", column, table)
		}

		seen[column] = true
		columns = append(columns, column)
	}

	return table, columns, nil
}

// Validate reports what the spec is missing or contradicts. It runs before any
// connection is opened, so a typo fails with a message rather than a query.
func (s Spec) Validate() error {
	if len(s.Roots) == 0 {
		return errors.New("at least one table is required")
	}
	if s.Children < 0 {
		return errors.New("children cannot be negative")
	}
	if s.Sample < 1 || s.Sample > 100 {
		return errors.New("sample must be between 1 and 100")
	}

	roots, err := rootSet(s.Roots)
	if err != nil {
		return err
	}

	reference, err := tableSet("a reference table", s.ReferenceTables)
	if err != nil {
		return err
	}

	excluded, err := tableSet("excluded", s.ExcludeTables)
	if err != nil {
		return err
	}

	if err := validateConflicts(roots, reference, excluded); err != nil {
		return err
	}

	return validateColumns(s.Columns, excluded)
}

// rootSet indexes the roots and rejects a table listed twice.
func rootSet(roots []Root) (map[string]bool, error) {
	set := make(map[string]bool, len(roots))

	for _, root := range roots {
		if err := validateName("table", root.Table); err != nil {
			return nil, err
		}
		if set[root.Table] {
			return nil, fmt.Errorf("table %q is a root more than once", root.Table)
		}

		set[root.Table] = true
	}

	return set, nil
}

// tableSet indexes one of the table lists and rejects a table listed twice.
func tableSet(kind string, tables []string) (map[string]bool, error) {
	set := make(map[string]bool, len(tables))

	for _, table := range tables {
		if err := validateName("table", table); err != nil {
			return nil, err
		}
		if set[table] {
			return nil, fmt.Errorf("table %q is %s more than once", table, kind)
		}

		set[table] = true
	}

	return set, nil
}

// validateConflicts rejects a table that was given two roles.
func validateConflicts(roots, reference, excluded map[string]bool) error {
	for table := range reference {
		if excluded[table] {
			return fmt.Errorf("table %q is both a reference table and excluded", table)
		}
		if roots[table] {
			return fmt.Errorf("table %q is both a root and a reference table", table)
		}
	}

	for table := range excluded {
		if roots[table] {
			return fmt.Errorf("table %q is both a root and excluded", table)
		}
	}

	return nil
}

// validateColumns checks every per table selection.
func validateColumns(columns map[string]ColumnSet, excluded map[string]bool) error {
	for _, table := range sortedKeys(columns) {
		if err := validateName("table", table); err != nil {
			return err
		}
		if excluded[table] {
			return fmt.Errorf("table %q is excluded but has column selections", table)
		}

		set := columns[table]
		if len(set.Include) > 0 && len(set.Exclude) > 0 {
			return fmt.Errorf("table %q has both included and excluded columns", table)
		}
		if len(set.Include)+len(set.Exclude) == 0 {
			return fmt.Errorf("table %q has no columns", table)
		}

		names := set.Include
		if len(names) == 0 {
			names = set.Exclude
		}
		if err := validateColumnNames(names, table); err != nil {
			return err
		}
	}

	return nil
}

// validateColumnNames checks one table's column list for bad and repeated names.
func validateColumnNames(columns []string, table string) error {
	seen := make(map[string]bool, len(columns))

	for _, column := range columns {
		if err := validateName("column", column); err != nil {
			return err
		}
		if seen[column] {
			return fmt.Errorf("column %q listed more than once for table %q", column, table)
		}

		seen[column] = true
	}

	return nil
}

// sortedKeys returns the map's keys in order, so validation and output do not
// depend on map iteration.
func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// validateName accepts any non-empty name without the characters the spec
// grammar uses as separators. The dialect quotes whatever comes through, so the
// parser does not need to know every engine's identifier rules.
func validateName(kind, name string) error {
	if name == "" {
		return fmt.Errorf("%s name is empty", kind)
	}
	if strings.ContainsAny(name, " \t\r\n,:") {
		return fmt.Errorf("%s name %q contains a separator (whitespace, comma, or colon)", kind, name)
	}

	return nil
}
