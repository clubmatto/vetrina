package cli

import (
	"fmt"
	"io"

	flag "github.com/spf13/pflag"

	"matto.club/vetrina/db-slice/slice"
)

// Defaults for the command flags.
const (
	defaultChildren = 1
	defaultSample   = 100
	defaultOut      = "slice"
)

// exportOptions is the export command line before it becomes a slice.Spec.
type exportOptions struct {
	source         string
	out            string
	tables         []string
	children       int
	noParents      bool
	reference      []string
	excludeTables  []string
	columns        []string
	excludeColumns []string
	sample         int
	dryRun         bool
}

func newExportFlagSet(out io.Writer, opts *exportOptions) *flag.FlagSet {
	fs := flag.NewFlagSet("db-slice export", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.SortFlags = false
	fs.Usage = func() {
		fmt.Fprint(out, exportUsage)
		fs.PrintDefaults()
		fmt.Fprint(out, exportUsageFooter)
	}

	fs.StringVar(&opts.source, "source", "", "source database connection string (required)")
	fs.StringVar(&opts.out, "out", defaultOut, "directory to write the slice bundle to")
	fs.StringArrayVar(&opts.tables, "table", nil,
		"table to slice, as name or 'name:predicate' (repeatable)")
	fs.IntVar(&opts.children, "children", defaultChildren, "levels of dependent rows to follow down")
	fs.BoolVar(&opts.noParents, "no-parents", false, "do not follow foreign keys up")
	fs.StringArrayVar(&opts.reference, "reference", nil,
		"table to copy whole, without traversing from it (repeatable, comma separated)")
	fs.StringArrayVar(&opts.excludeTables, "exclude-table", nil,
		"table to never traverse into (repeatable, comma separated)")
	fs.StringArrayVar(&opts.columns, "columns", nil,
		"columns to keep for a table, as 'table:col1,col2' (repeatable)")
	fs.StringArrayVar(&opts.excludeColumns, "exclude-columns", nil,
		"columns to leave out for a table, as 'table:col1,col2' (repeatable)")
	fs.IntVar(&opts.sample, "sample", defaultSample, "percentage of root rows to take, 1 to 100")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "print the plan and write nothing")

	return fs
}

// loadOptions is the load command line.
type loadOptions struct {
	target string
	from   string
}

func newLoadFlagSet(out io.Writer, opts *loadOptions) *flag.FlagSet {
	fs := flag.NewFlagSet("db-slice load", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.SortFlags = false
	fs.Usage = func() {
		fmt.Fprint(out, loadUsage)
		fs.PrintDefaults()
		fmt.Fprint(out, loadUsageFooter)
	}

	fs.StringVar(&opts.target, "target", "", "target database connection string (required)")
	fs.StringVar(&opts.from, "from", "", "directory holding the slice bundle (required)")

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

// addColumns folds a repeatable table:columns flag into the spec's column map.
func addColumns(columns map[string]slice.ColumnSet, values []string, exclude bool) error {
	for _, value := range values {
		table, names, err := slice.ParseColumns(value)
		if err != nil {
			return err
		}

		if _, ok := columns[table]; ok {
			return fmt.Errorf("columns for table %q are given more than once", table)
		}

		set := slice.ColumnSet{}
		if exclude {
			set.Exclude = names
		} else {
			set.Include = names
		}

		columns[table] = set
	}

	return nil
}
