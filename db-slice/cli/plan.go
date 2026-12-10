package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"matto.club/vetrina/db-slice/slice"
)

// printPlan writes the slice plan. It is what --dry-run prints: the selection
// the flags describe, before any row is read.
func printPlan(w io.Writer, spec slice.Spec) {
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

	if len(spec.Columns) == 0 {
		return
	}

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
