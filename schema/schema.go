// Package schema is a neutral, read-only model of a database schema.
//
// The model carries facts: what the engine says it has. Engine-specific type
// spellings and constraint definitions stay intact so a same-engine consumer can
// replay them. Products project the facts they need; generation, comparison and
// slicing policy do not live here.
package schema

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Engine identifies the database an engine reader talks to.
type Engine string

// The engines the readers support.
const (
	Postgres   Engine = "postgres"
	MySQL      Engine = "mysql"
	ClickHouse Engine = "clickhouse"
	SQLite     Engine = "sqlite"
)

// TableKind says what a table is in the engine.
type TableKind string

// Table kinds. A partitioned parent is one logical table; its partitions are
// not separate entries in the catalog.
const (
	TableOrdinary    TableKind = "ordinary"
	TablePartitioned TableKind = "partitioned"
	TablePartition   TableKind = "partition"
)

// Identity is the engine's identity or auto-increment mode for a column.
type Identity string

// Identity modes, normalised across engines.
const (
	IdentityNone      Identity = ""
	IdentityAlways    Identity = "always"
	IdentityByDefault Identity = "by_default"
)

// Generation is the engine's generated-column mode.
type Generation string

// Generation modes, normalised across engines.
const (
	GenerationNone    Generation = ""
	GenerationStored  Generation = "stored"
	GenerationVirtual Generation = "virtual"
)

// ConstraintKind is the kind of a table constraint.
type ConstraintKind string

// Constraint kinds.
const (
	ConstraintPrimary ConstraintKind = "primary"
	ConstraintUnique  ConstraintKind = "unique"
	ConstraintCheck   ConstraintKind = "check"
	ConstraintForeign ConstraintKind = "foreign"
	ConstraintExclude ConstraintKind = "exclude"
)

// Catalog is the schema of one database.
type Catalog struct {
	Engine      Engine
	Schemas     []string
	Tables      []Table
	ForeignKeys []ForeignKey
}

// New validates a catalog and returns it with deterministic ordering.
func New(engine Engine, tables []Table, foreignKeys []ForeignKey) (*Catalog, error) {
	c := &Catalog{
		Engine:      engine,
		Tables:      make([]Table, 0, len(tables)),
		ForeignKeys: make([]ForeignKey, 0, len(foreignKeys)),
	}

	seen := make(map[string]bool, len(tables))
	schemas := make(map[string]bool)

	for _, table := range tables {
		key := table.Key()
		if key == "" {
			return nil, errors.New("table name is empty")
		}
		if seen[key] {
			return nil, fmt.Errorf("table %q listed more than once", key)
		}

		seen[key] = true
		c.Tables = append(c.Tables, table)

		if table.Schema != "" {
			schemas[table.Schema] = true
		}
	}

	sort.Slice(c.Tables, func(i, j int) bool { return c.Tables[i].Key() < c.Tables[j].Key() })

	c.Schemas = make([]string, 0, len(schemas))
	for schema := range schemas {
		c.Schemas = append(c.Schemas, schema)
	}
	sort.Strings(c.Schemas)

	keys := make([]ForeignKey, len(foreignKeys))
	copy(keys, foreignKeys)
	sort.Slice(keys, func(i, j int) bool { return foreignKeySortKey(keys[i]) < foreignKeySortKey(keys[j]) })

	for _, fk := range keys {
		if err := c.validateForeignKey(fk); err != nil {
			return nil, err
		}
	}

	c.ForeignKeys = keys

	return c, nil
}

// Table returns the table with the exact schema-qualified key, or nil.
func (c *Catalog) Table(key string) *Table {
	for i := range c.Tables {
		if c.Tables[i].Key() == key {
			return &c.Tables[i]
		}
	}

	return nil
}

// Lookup finds a table by its exact key, or by its unqualified name when that
// name is unique. A slice spec can say orders or public.orders; both reach the
// same table when the schema is unambiguous.
func (c *Catalog) Lookup(name string) (*Table, error) {
	if table := c.Table(name); table != nil {
		return table, nil
	}

	if strings.Contains(name, ".") {
		return nil, fmt.Errorf("table %q is not in the source", name)
	}

	var matches []*Table
	for i := range c.Tables {
		if c.Tables[i].Name == name {
			matches = append(matches, &c.Tables[i])
		}
	}

	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("table %q is not in the source", name)
	case 1:
		return matches[0], nil
	default:
		keys := make([]string, 0, len(matches))
		for _, table := range matches {
			keys = append(keys, table.Key())
		}
		sort.Strings(keys)

		return nil, fmt.Errorf("table %q is ambiguous: %s", name, strings.Join(keys, ", "))
	}
}

// PrimaryKey returns the columns of a table's primary or sorting key, in key
// order. A table without one returns nil.
func (c *Catalog) PrimaryKey(tableKey string) []string {
	table := c.Table(tableKey)
	if table == nil {
		return nil
	}

	for _, constraint := range table.Constraints {
		if constraint.Kind == ConstraintPrimary {
			return append([]string(nil), constraint.Columns...)
		}
	}

	if len(table.SortingKey) > 0 {
		return append([]string(nil), table.SortingKey...)
	}

	return nil
}

// Parents returns the foreign keys that leave table, so its parent rows must
// come along.
func (c *Catalog) Parents(tableKey string) []ForeignKey {
	var out []ForeignKey
	for _, fk := range c.ForeignKeys {
		if fk.ChildKey() == tableKey {
			out = append(out, fk)
		}
	}

	return out
}

// Children returns the foreign keys that enter table, so its child rows can be
// followed.
func (c *Catalog) Children(tableKey string) []ForeignKey {
	var out []ForeignKey
	for _, fk := range c.ForeignKeys {
		if fk.ParentKey() == tableKey {
			out = append(out, fk)
		}
	}

	return out
}

func (c *Catalog) validateForeignKey(fk ForeignKey) error {
	child := c.Table(fk.ChildKey())
	if child == nil {
		return fmt.Errorf("foreign key %q names unknown child table %q", fk.Name, fk.ChildKey())
	}

	parent := c.Table(fk.ParentKey())
	if parent == nil {
		return fmt.Errorf("foreign key %q names unknown parent table %q", fk.Name, fk.ParentKey())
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
			return fmt.Errorf("foreign key %q names unknown column %q on table %q",
				fk.Name, column, fk.ChildKey())
		}
	}

	for _, column := range fk.ParentColumns {
		if !hasColumn(parent, column) {
			return fmt.Errorf("foreign key %q names unknown column %q on table %q",
				fk.Name, column, fk.ParentKey())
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

func foreignKeySortKey(fk ForeignKey) string {
	return fk.ChildKey() + ":" + strings.Join(fk.ChildColumns, ",") +
		">" + fk.ParentKey() + ":" + strings.Join(fk.ParentColumns, ",")
}

// Table is one table of the source.
type Table struct {
	Schema      string
	Name        string
	Kind        TableKind
	Columns     []Column
	Constraints []Constraint
	Indexes     []Index
	// SortingKey is the engine's primary key expression for an engine without
	// constraints. ClickHouse exposes its primary key as a sorting key.
	SortingKey []string
	// WithoutRowID is SQLite's table option. SQLite tables have an implicit
	// rowid unless they declare WITHOUT ROWID.
	WithoutRowID bool
}

// Key is the schema-qualified table name used as the catalog key.
func (t Table) Key() string {
	if t.Schema == "" {
		return t.Name
	}

	return t.Schema + "." + t.Name
}

// Column is one column of a table.
type Column struct {
	Name       string
	Ordinal    int
	Type       string
	Nullable   bool
	Default    string
	Identity   Identity
	Sequence   string
	Generated  string
	Generation Generation
	Array      bool
	MaxLength  int
	Precision  int
	Scale      int
	// EnumValues are the labels of an enum or set type. They are a type fact,
	// not a check constraint.
	EnumValues []string
}

// Constraint is one constraint of a table, kept as the engine rendered it so a
// same-engine load can replay it.
type Constraint struct {
	Name          string
	Kind          ConstraintKind
	Definition    string
	Columns       []string
	ParentSchema  string
	ParentTable   string
	ParentColumns []string
	OnDelete      string
	OnUpdate      string
}

// ParentKey is the schema-qualified parent table key, or empty when the
// constraint has no parent.
func (c Constraint) ParentKey() string {
	if c.ParentTable == "" {
		return ""
	}
	if c.ParentSchema == "" {
		return c.ParentTable
	}

	return c.ParentSchema + "." + c.ParentTable
}

// ForeignKey is one foreign key, from the child's columns to the parent's.
// Composite keys keep their column order.
type ForeignKey struct {
	Name          string
	ChildSchema   string
	ChildTable    string
	ChildColumns  []string
	ParentSchema  string
	ParentTable   string
	ParentColumns []string
	OnDelete      string
	OnUpdate      string
}

// ChildKey is the schema-qualified child table key.
func (fk ForeignKey) ChildKey() string {
	return qualified(fk.ChildSchema, fk.ChildTable)
}

// ParentKey is the schema-qualified parent table key.
func (fk ForeignKey) ParentKey() string {
	return qualified(fk.ParentSchema, fk.ParentTable)
}

// Index is one index of a table. Unique indexes are included; a unique
// constraint may appear as both a constraint and an index, which is a fact of
// the engine.
type Index struct {
	Name       string
	Unique     bool
	Columns    []string
	Predicate  string
	Definition string
}

func qualified(schemaName, name string) string {
	if schemaName == "" {
		return name
	}

	return schemaName + "." + name
}
