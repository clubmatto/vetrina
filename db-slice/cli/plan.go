package cli

import (
	"fmt"
	"sort"
	"strings"

	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/output"
	"matto.club/vetrina/db-slice/slice"
)

// printPlan writes the slice plan. It is what --dry-run prints: the selection
// the flags describe, and the tables the closure resolved it to.
func printPlan(out *output.Writer, spec slice.Spec, plan *closure.Plan) {
	out.Printf("roots:\n")
	for _, root := range spec.Roots {
		if root.Predicate == "" {
			out.Printf("  %s\n", root.Table)

			continue
		}

		out.Printf("  %s (%s)\n", root.Table, root.Predicate)
	}

	parents := "yes"
	if !spec.Parents {
		parents = "no"
	}

	out.Printf("parents: %s\n", parents)
	out.Printf("children: %d\n", spec.Children)
	out.Printf("sample: %d%%\n", spec.Sample)
	out.Printf("reference: %s\n", listOrNone(spec.ReferenceTables))
	out.Printf("excluded: %s\n", listOrNone(spec.ExcludeTables))

	if len(spec.Columns) > 0 {
		out.Printf("columns:\n")
		for _, table := range sortedKeys(spec.Columns) {
			set := spec.Columns[table]
			if len(set.Include) > 0 {
				out.Printf("  %s: %s\n", table, strings.Join(set.Include, ", "))

				continue
			}

			out.Printf("  %s: all except %s\n", table, strings.Join(set.Exclude, ", "))
		}
	}

	printTables(out, plan)
}

// printTables writes the resolved tables in load order, and the cycles whose
// constraints the loader will have to defer.
func printTables(out *output.Writer, plan *closure.Plan) {
	if len(plan.Tables) == 0 && len(plan.Cycles) == 0 {
		return
	}

	out.Printf("\ntables (in load order):\n")

	width := 0
	for _, table := range plan.Tables {
		width = max(width, len(table.Name))
	}

	for _, table := range plan.Tables {
		out.Printf("  %-*s  %s\n", width, table.Name, roleText(table))
	}

	for _, cycle := range plan.Cycles {
		out.Printf("\ncycle: %s\n", strings.Join(cycle, ", "))
		out.Printf("  defer the foreign keys on these tables until the rows are loaded\n")
	}
}

func roleText(table closure.Table) string {
	if table.Role == closure.RoleChild {
		return fmt.Sprintf("child depth %d", table.Depth)
	}

	return table.Role.String()
}

func listOrNone(values []string) string {
	if len(values) == 0 {
		return "(none)"
	}

	return strings.Join(values, ", ")
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return keys
}
