package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"matto.club/vetrina/db-slice/slice"
)

// Defaults for the export flags.
const (
	defaultChildren = 1
	defaultSample   = 100
	defaultOut      = "slice"
)

// stringList collects a repeatable flag.
type stringList []string

func (l *stringList) String() string {
	return strings.Join(*l, ",")
}

func (l *stringList) Set(value string) error {
	*l = append(*l, value)

	return nil
}

// exportOptions is the export command line before it becomes a slice.Spec.
type exportOptions struct {
	source         string
	out            string
	tables         stringList
	children       int
	noParents      bool
	reference      stringList
	excludeTables  stringList
	columns        stringList
	excludeColumns stringList
	sample         int
	dryRun         bool
}

func newExportFlagSet(out io.Writer, opts *exportOptions) *flag.FlagSet {
	fs := flag.NewFlagSet("db-slice export", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		fmt.Fprint(out, exportUsage)
		fs.PrintDefaults()
		fmt.Fprint(out, exportUsageFooter)
	}

	fs.StringVar(&opts.source, "source", "", "source database connection string (required)")
	fs.StringVar(&opts.out, "out", defaultOut, "directory to write the slice bundle to")
	fs.Var(&opts.tables, "table", "table to slice, as name or 'name:predicate' (repeatable)")
	fs.IntVar(&opts.children, "children", defaultChildren, "levels of dependent rows to follow down")
	fs.BoolVar(&opts.noParents, "no-parents", false, "do not follow foreign keys up")
	fs.Var(&opts.reference, "reference",
		"table to copy whole, without traversing from it (repeatable, comma separated)")
	fs.Var(&opts.excludeTables, "exclude-table",
		"table to never traverse into (repeatable, comma separated)")
	fs.Var(&opts.columns, "columns",
		"columns to keep for a table, as 'table:col1,col2' (repeatable)")
	fs.Var(&opts.excludeColumns, "exclude-columns",
		"columns to leave out for a table, as 'table:col1,col2' (repeatable)")
	fs.IntVar(&opts.sample, "sample", defaultSample, "percentage of root rows to take, 1 to 100")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "print the plan and write nothing")

	return fs
}

// spec turns the parsed flags into a validated slice specification.
func (o exportOptions) spec() (slice.Spec, error) {
	roots := make([]slice.Root, 0, len(o.tables))
	for _, value := range o.tables {
		root, err := slice.ParseRoot(value)
		if err != nil {
			return slice.Spec{}, err
		}

		roots = append(roots, root)
	}

	reference, err := slice.ParseTableList(o.reference)
	if err != nil {
		return slice.Spec{}, err
	}

	excluded, err := slice.ParseTableList(o.excludeTables)
	if err != nil {
		return slice.Spec{}, err
	}

	columns := make(map[string]slice.ColumnSet)
	if err := addColumns(columns, o.columns, false); err != nil {
		return slice.Spec{}, err
	}
	if err := addColumns(columns, o.excludeColumns, true); err != nil {
		return slice.Spec{}, err
	}

	spec := slice.Spec{
		Roots:           roots,
		Children:        o.children,
		Parents:         !o.noParents,
		ReferenceTables: reference,
		ExcludeTables:   excluded,
		Columns:         columns,
		Sample:          o.sample,
	}
	if err := spec.Validate(); err != nil {
		return slice.Spec{}, err
	}

	return spec, nil
}

// addColumns records the column selection for each table a flag names. A table
// can only carry one selection, whether it includes or excludes columns.
func addColumns(columns map[string]slice.ColumnSet, values stringList, exclude bool) error {
	for _, value := range values {
		table, list, err := slice.ParseColumns(value)
		if err != nil {
			return err
		}
		if _, exists := columns[table]; exists {
			return fmt.Errorf("columns for table %q given more than once", table)
		}

		if exclude {
			columns[table] = slice.ColumnSet{Exclude: list}
		} else {
			columns[table] = slice.ColumnSet{Include: list}
		}
	}

	return nil
}
