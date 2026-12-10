package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/slice"
)

// printPlan writes the slice plan. It is what --dry-run prints: the selection
// the flags describe, and the tables the closure resolved it to.
func printPlan(w io.Writer, spec slice.Spec, plan *closure.Plan) {
	fmt.Fprintln(w, "roots:")
	for _, root := range spec.Roots {
		if root.Predicate == "" {
			fmt.Fprintf(w, "  %s\n", root.Table)

			continue
		}

		fmt.Fprintf(w, "  %s (%s)\n", root.Table, root.Predicate)
	}

	parents := "yes"
	if !spec.Parents {
		parents = "no"
	}

	fmt.Fprintf(w, "parents: %s\n", parents)
	fmt.Fprintf(w, "children: %d\n", spec.Children)
	fmt.Fprintf(w, "sample: %d%%\n", spec.Sample)
	fmt.Fprintf(w, "reference: %s\n", listOrNone(spec.ReferenceTables))
	fmt.Fprintf(w, "excluded: %s\n", listOrNone(spec.ExcludeTables))

	if len(spec.Columns) > 0 {
		fmt.Fprintln(w, "columns:")
		for _, table := range sortedKeys(spec.Columns) {
			set := spec.Columns[table]
			if len(set.Include) > 0 {
				fmt.Fprintf(w, "  %s: %s\n", table, strings.Join(set.Include, ", "))

				continue
			}

			fmt.Fprintf(w, "  %s: all except %s\n", table, strings.Join(set.Exclude, ", "))
		}
	}

	printTables(w, plan)
}

// printTables writes the resolved tables in load order, and the cycles whose
// constraints the loader will have to defer.
func printTables(w io.Writer, plan *closure.Plan) {
	if len(plan.Tables) == 0 && len(plan.Cycles) == 0 {
		return
	}

	fmt.Fprintln(w, "\ntables (in load order):")

	width := 0
	for _, table := range plan.Tables {
		width = max(width, len(table.Name))
	}

	for _, table := range plan.Tables {
		fmt.Fprintf(w, "  %-*s  %s\n", width, table.Name, roleText(table))
	}

	for _, cycle := range plan.Cycles {
		fmt.Fprintf(w, "\ncycle: %s\n", strings.Join(cycle, ", "))
		fmt.Fprintln(w, "  defer the foreign keys on these tables until the rows are loaded")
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
