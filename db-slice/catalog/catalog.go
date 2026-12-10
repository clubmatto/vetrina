// Package catalog holds the parts of a database schema a slice needs: the
// tables, the columns, and the foreign keys that connect them.
//
// A Catalog is built from whatever the engine's introspection returns, so the
// closure algorithm can stay engine independent.
package catalog

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Column is one column of a table.
//
// Type is the engine's own rendering of the column type, which a same-engine
// load can replay verbatim. Default and Generated hold SQL expressions, empty
// when the column has neither.
type Column struct {
	Name      string
	Type      string
	Nullable  bool
	Default   string
	Identity  string
	Serial    bool
	Generated string
}

// Constraint is one constraint of a table, kept as the engine rendered it so a
// same-engine load can replay it.
//
// Columns are the table's own columns in key order; for a foreign key,
// ParentTable and ParentColumns name the other side.
type Constraint struct {
	Name          string
	Type          string
	Definition    string
	Columns       []string
	ParentTable   string
	ParentColumns []string
}

// Table is one table of the source. Partitioned marks the parent of a
// partitioned table: it is one logical table, and the partitions are not
// listed separately.
type Table struct {
	Name        string
	Columns     []Column
	Constraints []Constraint
	Partitioned bool
}

// ForeignKey is one foreign key, from the child's columns to the parent's.
// Composite keys keep their column order.
type ForeignKey struct {
	Name          string
	ChildTable    string
	ChildColumns  []string
	ParentTable   string
	ParentColumns []string
}

// Catalog is a schema indexed for the questions a slice asks: what tables
// exist, and which foreign keys leave or enter one of them.
type Catalog struct {
	tables   []Table
	byName   map[string]*Table
	byBase   map[string][]string
	parents  map[string][]ForeignKey
	children map[string][]ForeignKey
}

// New indexes the tables and foreign keys. It rejects a malformed schema
// rather than letting the closure read half of it.
func New(tables []Table, foreignKeys []ForeignKey) (*Catalog, error) {
	c := &Catalog{
		tables:   make([]Table, 0, len(tables)),
		byName:   make(map[string]*Table, len(tables)),
		byBase:   make(map[string][]string),
		parents:  make(map[string][]ForeignKey),
		children: make(map[string][]ForeignKey),
	}

	seen := make(map[string]bool, len(tables))
	for _, table := range tables {
		if table.Name == "" {
			return nil, errors.New("table name is empty")
		}
		if seen[table.Name] {
			return nil, fmt.Errorf("table %q listed more than once", table.Name)
		}

		seen[table.Name] = true
		c.tables = append(c.tables, table)
	}

	sort.Slice(c.tables, func(i, j int) bool { return c.tables[i].Name < c.tables[j].Name })

	for i := range c.tables {
		table := &c.tables[i]
		c.byName[table.Name] = table
		base := baseName(table.Name)
		c.byBase[base] = append(c.byBase[base], table.Name)
	}

	keys := make([]ForeignKey, len(foreignKeys))
	copy(keys, foreignKeys)
	sort.Slice(keys, func(i, j int) bool { return fkKey(keys[i]) < fkKey(keys[j]) })

	for _, fk := range keys {
		if err := c.validateForeignKey(fk); err != nil {
			return nil, err
		}
	}

	for _, fk := range keys {
		c.parents[fk.ChildTable] = append(c.parents[fk.ChildTable], fk)
		c.children[fk.ParentTable] = append(c.children[fk.ParentTable], fk)
	}

	return c, nil
}

// Tables returns every table, ordered by name.
func (c *Catalog) Tables() []Table {
	out := make([]Table, len(c.tables))
	copy(out, c.tables)

	return out
}

// Lookup finds a table by its exact name, or by its unqualified name when that
// name is unique. A slice spec can say orders or public.orders; both should
// reach the same table when the schema is unambiguous.
func (c *Catalog) Lookup(name string) (*Table, error) {
	if table, ok := c.byName[name]; ok {
		return table, nil
	}

	if strings.Contains(name, ".") {
		return nil, fmt.Errorf("table %q is not in the source", name)
	}

	matches := c.byBase[name]
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("table %q is not in the source", name)
	case 1:
		return c.byName[matches[0]], nil
	default:
		return nil, fmt.Errorf("table %q is ambiguous: %s", name, strings.Join(matches, ", "))
	}
}

// PrimaryKey returns the columns of a table's primary key, in key order. A
// table without one returns nil.
func (c *Catalog) PrimaryKey(table string) []string {
	entry, ok := c.byName[table]
	if !ok {
		return nil
	}

	for _, constraint := range entry.Constraints {
		if constraint.Type == "p" {
			return constraint.Columns
		}
	}

	return nil
}

// Parents returns the foreign keys that leave table, so its parent rows must
// come along.
func (c *Catalog) Parents(table string) []ForeignKey {
	return copyKeys(c.parents[table])
}

// Children returns the foreign keys that enter table, so its child rows can be
// followed.
func (c *Catalog) Children(table string) []ForeignKey {
	return copyKeys(c.children[table])
}

func (c *Catalog) validateForeignKey(fk ForeignKey) error {
	child, ok := c.byName[fk.ChildTable]
	if !ok {
		return fmt.Errorf("foreign key %q names unknown child table %q", fk.Name, fk.ChildTable)
	}

	parent, ok := c.byName[fk.ParentTable]
	if !ok {
		return fmt.Errorf("foreign key %q names unknown parent table %q", fk.Name, fk.ParentTable)
	}

	if len(fk.ChildColumns) == 0 {
		return fmt.Errorf("foreign key %q has no columns", fk.Name)
	}
	if len(fk.ChildColumns) != len(fk.ParentColumns) {
		return fmt.Errorf("foreign key %q has %d child columns and %d parent columns",
			fk.Name, len(fk.ChildColumns), len(fk.ParentColumns))
	}

	for _, column := range fk.ChildColumns {
		if !hasColumn(child, column) {
			return fmt.Errorf("foreign key %q names unknown column %q on table %q", fk.Name, column, fk.ChildTable)
		}
	}

	for _, column := range fk.ParentColumns {
		if !hasColumn(parent, column) {
			return fmt.Errorf("foreign key %q names unknown column %q on table %q", fk.Name, column, fk.ParentTable)
		}
	}

	return nil
}

func hasColumn(table *Table, name string) bool {
	for _, column := range table.Columns {
		if column.Name == name {
			return true
		}
	}

	return false
}

func copyKeys(keys []ForeignKey) []ForeignKey {
	out := make([]ForeignKey, len(keys))
	copy(out, keys)

	return out
}

func baseName(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i+1:]
	}

	return name
}

func fkKey(fk ForeignKey) string {
	return fk.ChildTable + ":" + strings.Join(fk.ChildColumns, ",") +
		">" + fk.ParentTable + ":" + strings.Join(fk.ParentColumns, ",")
}
