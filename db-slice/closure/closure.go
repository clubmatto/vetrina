// Package closure resolves a slice.Spec against a catalog: which tables the
// slice must take, why each one is there, and the order a loader can use.
package closure

import (
	"fmt"
	"sort"

	"matto.club/vetrina/db-slice/catalog"
	"matto.club/vetrina/db-slice/slice"
)

// Role says why a table is in the slice.
type Role int

const (
	// RoleRoot is a table the command line named.
	RoleRoot Role = iota
	// RoleParent is a table pulled in because an included row references it.
	RoleParent
	// RoleChild is a table pulled in by following foreign keys down from a root.
	RoleChild
	// RoleReference is a table copied whole, with no traversal.
	RoleReference
)

// String is the role name used in plans and errors.
func (r Role) String() string {
	switch r {
	case RoleRoot:
		return "root"
	case RoleParent:
		return "parent"
	case RoleChild:
		return "child"
	case RoleReference:
		return "reference"
	default:
		return "unknown"
	}
}

// Table is one table in the plan, with the reason it is there. Depth is the
// child distance from a root, and is zero for every other role.
type Table struct {
	Name  string
	Role  Role
	Depth int
}

// Plan is the resolved slice in load order. Cycles lists the tables whose
// foreign keys could not be ordered, so a loader has to handle their
// constraints rather than rely on the order.
type Plan struct {
	Tables []Table
	Cycles [][]string
}

// Build resolves the spec against the catalog.
//
// Every included table brings its parents, because a slice that drops a parent
// is broken. Children are followed only from roots, up to the spec's depth, so
// a parent does not drag in its own unrelated children.
func Build(spec slice.Spec, cat *catalog.Catalog) (*Plan, error) {
	tables, err := resolve(spec, cat)
	if err != nil {
		return nil, err
	}

	ordered, cycles := loadOrder(tables, cat)

	plan := &Plan{Cycles: cycles}
	for _, name := range ordered {
		plan.Tables = append(plan.Tables, tables[name])
	}

	return plan, nil
}

// resolve turns the spec into the included tables and the reason for each one.
func resolve(spec slice.Spec, cat *catalog.Catalog) (map[string]Table, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}

	roots, err := rootNames(spec.Roots, cat)
	if err != nil {
		return nil, err
	}

	reference, err := tableNames(spec.ReferenceTables, "a reference table", cat)
	if err != nil {
		return nil, err
	}

	excluded, err := tableNames(spec.ExcludeTables, "excluded", cat)
	if err != nil {
		return nil, err
	}

	if err := checkConflicts(roots, reference, excluded); err != nil {
		return nil, err
	}
	if err := checkReferenceParents(reference, cat); err != nil {
		return nil, err
	}

	tables := make(map[string]Table, len(roots)+len(reference))
	for _, name := range roots {
		tables[name] = Table{Name: name, Role: RoleRoot}
	}
	for name := range reference {
		tables[name] = Table{Name: name, Role: RoleReference}
	}

	followChildren(roots, spec, cat, reference, excluded, tables)
	if err := followParents(cat, reference, excluded, tables); err != nil {
		return nil, err
	}

	return tables, nil
}

// rootNames resolves the roots to their canonical table names. Two spellings of
// the same table are a duplicate, not two roots.
func rootNames(roots []slice.Root, cat *catalog.Catalog) ([]string, error) {
	names := make([]string, 0, len(roots))
	seen := make(map[string]bool, len(roots))

	for _, root := range roots {
		table, err := cat.Lookup(root.Table)
		if err != nil {
			return nil, err
		}
		if seen[table.Name] {
			return nil, fmt.Errorf("table %q is a root more than once", table.Name)
		}

		seen[table.Name] = true
		names = append(names, table.Name)
	}

	sort.Strings(names)

	return names, nil
}

// tableNames resolves one of the table list flags to canonical names.
func tableNames(values []string, kind string, cat *catalog.Catalog) (map[string]bool, error) {
	set := make(map[string]bool, len(values))

	for _, value := range values {
		table, err := cat.Lookup(value)
		if err != nil {
			return nil, err
		}
		if set[table.Name] {
			return nil, fmt.Errorf("table %q is %s more than once", table.Name, kind)
		}

		set[table.Name] = true
	}

	return set, nil
}

// checkConflicts catches a table that two flags named differently, which the
// spec cannot see before the catalog resolves the names.
func checkConflicts(roots []string, reference, excluded map[string]bool) error {
	rootSet := make(map[string]bool, len(roots))
	for _, name := range roots {
		rootSet[name] = true
	}

	for _, name := range sortedKeys(reference) {
		if rootSet[name] {
			return fmt.Errorf("table %q is both a root and a reference table", name)
		}
		if excluded[name] {
			return fmt.Errorf("table %q is both a reference table and excluded", name)
		}
	}

	for _, name := range sortedKeys(excluded) {
		if rootSet[name] {
			return fmt.Errorf("table %q is both a root and excluded", name)
		}
	}

	return nil
}

// checkReferenceParents requires the parents of a reference table to be
// reference tables too. The reference table is copied whole, so a parent that
// holds a subset could not satisfy its foreign keys.
func checkReferenceParents(reference map[string]bool, cat *catalog.Catalog) error {
	for _, name := range sortedKeys(reference) {
		for _, fk := range cat.Parents(name) {
			if !reference[fk.ParentTable] {
				return fmt.Errorf("reference table %q references %q; add %q as a reference table too",
					name, fk.ParentTable, fk.ParentTable)
			}
		}
	}

	return nil
}

// followChildren walks foreign keys down from the roots, to the spec's depth.
func followChildren(roots []string, spec slice.Spec, cat *catalog.Catalog,
	reference, excluded map[string]bool, tables map[string]Table,
) {
	type pending struct {
		name  string
		depth int
	}

	queue := make([]pending, 0, len(roots))
	for _, name := range roots {
		queue = append(queue, pending{name: name, depth: 0})
	}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		if current.depth >= spec.Children {
			continue
		}

		for _, fk := range cat.Children(current.name) {
			child := fk.ChildTable
			if excluded[child] || reference[child] {
				continue
			}
			if _, included := tables[child]; included {
				continue
			}

			tables[child] = Table{Name: child, Role: RoleChild, Depth: current.depth + 1}
			queue = append(queue, pending{name: child, depth: current.depth + 1})
		}
	}
}

// followParents walks foreign keys up from every included table. A parent is
// always required, so an excluded one is an error rather than a dangling row.
func followParents(cat *catalog.Catalog, reference, excluded map[string]bool, tables map[string]Table) error {
	queue := make([]string, 0, len(tables))
	for name, table := range tables {
		if table.Role != RoleReference {
			queue = append(queue, name)
		}
	}
	sort.Strings(queue)

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for _, fk := range cat.Parents(current) {
			parent := fk.ParentTable
			if excluded[parent] {
				return fmt.Errorf("table %q is needed as a parent of %q but is excluded", parent, current)
			}
			if reference[parent] {
				continue
			}
			if _, included := tables[parent]; included {
				continue
			}

			tables[parent] = Table{Name: parent, Role: RoleParent}
			queue = append(queue, parent)
		}
	}

	return nil
}

// loadOrder sorts the tables so parents come before children. A foreign key
// cycle leaves tables that cannot be ordered; they are reported and appended
// as a group so the loader knows to defer their constraints.
func loadOrder(tables map[string]Table, cat *catalog.Catalog) ([]string, [][]string) {
	names := sortedKeys(tables)
	adjacent, inDegree := dependencies(names, tables, cat)
	ordered := kahn(names, adjacent, inDegree)
	remaining := unordered(names, ordered)

	if len(remaining) == 0 {
		return ordered, nil
	}

	// A cycle leaves tables that cannot be ordered. They go last as one group;
	// the loader has to handle their constraints rather than rely on position.
	return append(ordered, remaining...), [][]string{remaining}
}

// dependencies builds the parent to child edges between included tables.
func dependencies(names []string, tables map[string]Table, cat *catalog.Catalog) (
	map[string]map[string]bool, map[string]int,
) {
	adjacent := make(map[string]map[string]bool, len(names))
	inDegree := make(map[string]int, len(names))
	for _, name := range names {
		inDegree[name] = 0
	}

	for _, name := range names {
		for _, fk := range cat.Children(name) {
			child := fk.ChildTable
			if _, included := tables[child]; !included {
				continue
			}
			if adjacent[name] == nil {
				adjacent[name] = make(map[string]bool)
			}
			if adjacent[name][child] {
				continue
			}

			adjacent[name][child] = true
			inDegree[child]++
		}
	}

	return adjacent, inDegree
}

// kahn orders the tables, smallest name first whenever several are ready.
func kahn(names []string, adjacent map[string]map[string]bool, inDegree map[string]int) []string {
	ready := make([]string, 0, len(names))
	for _, name := range names {
		if inDegree[name] == 0 {
			ready = append(ready, name)
		}
	}

	ordered := make([]string, 0, len(names))
	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]
		ordered = append(ordered, name)

		for _, child := range sortedChildren(adjacent[name]) {
			inDegree[child]--
			if inDegree[child] == 0 {
				ready = append(ready, child)
				sort.Strings(ready)
			}
		}
	}

	return ordered
}

func sortedChildren(children map[string]bool) []string {
	names := make([]string, 0, len(children))
	for name := range children {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// unordered returns the names kahn could not place, in order.
func unordered(names, ordered []string) []string {
	placed := make(map[string]bool, len(ordered))
	for _, name := range ordered {
		placed[name] = true
	}

	remaining := make([]string, 0, len(names)-len(ordered))
	for _, name := range names {
		if !placed[name] {
			remaining = append(remaining, name)
		}
	}

	return remaining
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}
