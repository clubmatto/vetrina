package cli

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	flag "github.com/spf13/pflag"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/output"
	"matto.club/vetrina/db-slice/pg"
	"matto.club/vetrina/db-slice/slice"
	"matto.club/vetrina/schema"
)

// Exit codes. A refusal is distinct from a failure, so a script can tell "the
// tool declined to do this" apart from "it could not".
const (
	// ExitClean means the command did what it was asked.
	ExitClean = 0
	// ExitRefused means the tool declined, for example because a target already
	// holds one of the slice's tables.
	ExitRefused = 1
	// ExitFailure means the command could not complete.
	ExitFailure = 2
)

// source is the database a slice is read from.
type source interface {
	Catalog(ctx context.Context) (*schema.Catalog, error)
	DB() *sql.DB
	Close() error
}

// opener connects to a database.
type opener func(ctx context.Context, dsn string) (source, error)

func openPostgres(ctx context.Context, dsn string) (source, error) {
	return pg.Open(ctx, dsn)
}

// runner is one invocation of the command line: where it writes, and how it
// reaches a database. Tests replace the opener with a fixed source.
type runner struct {
	out  *output.Writer
	open opener
}

// RunFromArgs runs the command line over os.Args and returns the exit code.
func RunFromArgs(version string, out *output.Writer) int {
	r := &runner{out: out, open: openPostgres}

	return r.dispatch(version, os.Args[1:])
}

func (r *runner) dispatch(version string, args []string) int {
	if len(args) == 0 {
		r.out.Eprintf("%s", rootUsage)

		return ExitFailure
	}

	switch args[0] {
	case "export":
		return r.export(args[1:])
	case "load":
		return r.load(args[1:])
	case "help", "-h", "--help":
		r.out.Printf("%s", rootUsage)

		return ExitClean
	case "version", "--version", "-version":
		r.out.Printf("db-slice %s\n", version)

		return ExitClean
	default:
		r.out.Eprintf("db-slice: unknown command %q\n", args[0])
		r.out.Eprintf("%s", rootUsage)

		return ExitFailure
	}
}

// parseExport reads the export flags, returning ExitClean when the command
// should continue and any other code when it should stop.
func (r *runner) parseExport(args []string) (exportOptions, bool, int) {
	var opts exportOptions

	fs := newExportFlagSet(r.out.Stderr(), &opts)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, false, ExitClean
		}

		return opts, false, ExitFailure
	}
	if fs.NArg() > 0 {
		r.out.Eprintf("db-slice: unexpected argument %q\n", fs.Arg(0))

		return opts, false, ExitFailure
	}
	if opts.source == "" {
		r.out.Eprintf("db-slice: --source is required\n")

		return opts, false, ExitFailure
	}
	if strings.TrimSpace(opts.out) == "" {
		r.out.Eprintf("db-slice: --out must not be empty\n")

		return opts, false, ExitFailure
	}

	return opts, true, ExitClean
}

func (r *runner) export(args []string) int {
	opts, ok, code := r.parseExport(args)
	if !ok {
		return code
	}

	spec, err := opts.spec()
	if err != nil {
		r.out.Eprintf("db-slice: %v\n", err)

		return ExitFailure
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	src, err := r.open(ctx, opts.source)
	if err != nil {
		r.out.Eprintf("db-slice: %v\n", err)

		return ExitFailure
	}
	defer func() { _ = src.Close() }()

	cat, err := src.Catalog(ctx)
	if err != nil {
		r.out.Eprintf("db-slice: %v\n", err)

		return ExitFailure
	}

	plan, err := closure.Build(spec, cat)
	if err != nil {
		r.out.Eprintf("db-slice: %v\n", err)

		return ExitFailure
	}

	if opts.dryRun {
		printPlan(r.out, spec, plan)

		return ExitClean
	}

	return r.writeSlice(ctx, src.DB(), cat, spec, plan, opts.out)
}

// writeSlice runs a non-dry export and reports what it wrote.
func (r *runner) writeSlice(ctx context.Context, db *sql.DB, cat *schema.Catalog,
	spec slice.Spec, plan *closure.Plan, dir string,
) int {
	seed := int64(0)
	if spec.Sample < slice.FullSample {
		seed = time.Now().UnixNano()
	}

	manifest, err := pg.Export(ctx, db, cat, pg.ExportOptions{
		Spec: spec,
		Plan: plan,
		Out:  dir,
		Seed: seed,
		Report: func(progress pg.Progress) {
			r.out.Printf("%s %-30s %s  %s\n",
				output.Check.Render("✓"), progress.Table,
				humanPlural(progress.Rows, "row"), humanBytes(progress.Bytes))
		},
	})
	if err != nil {
		if errors.Is(err, bundle.ErrExists) {
			r.out.Eprintf("db-slice: %v\n", err)

			return ExitRefused
		}

		r.out.Eprintf("db-slice: %v\n", err)

		return ExitFailure
	}

	rows, bytes := totals(manifest.Tables)
	r.out.Printf("\n%s %s, %s, %s in %s\n",
		output.Success.Render("wrote"), humanPlural(int64(len(manifest.Tables)), "table"),
		humanPlural(rows, "row"), humanBytes(bytes), dir)

	return ExitClean
}

func (r *runner) parseLoad(args []string) (loadOptions, bool, int) {
	var opts loadOptions

	fs := newLoadFlagSet(r.out.Stderr(), &opts)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, false, ExitClean
		}

		return opts, false, ExitFailure
	}
	if fs.NArg() > 0 {
		r.out.Eprintf("db-slice: unexpected argument %q\n", fs.Arg(0))

		return opts, false, ExitFailure
	}
	if opts.target == "" {
		r.out.Eprintf("db-slice: --target is required\n")

		return opts, false, ExitFailure
	}
	if opts.from == "" {
		r.out.Eprintf("db-slice: --from is required\n")

		return opts, false, ExitFailure
	}

	return opts, true, ExitClean
}

func (r *runner) load(args []string) int {
	opts, ok, code := r.parseLoad(args)
	if !ok {
		return code
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	src, err := r.open(ctx, opts.target)
	if err != nil {
		r.out.Eprintf("db-slice: %v\n", err)

		return ExitFailure
	}
	defer func() { _ = src.Close() }()

	result, err := pg.Load(ctx, src.DB(), opts.from, pg.LoadOptions{
		Report: func(progress pg.LoadProgress) {
			r.out.Printf("%s %-30s %s\n",
				output.Check.Render("✓"), progress.Table, humanPlural(progress.Rows, "row"))
		},
	})
	if err != nil {
		var exists *pg.TargetExistsError
		if errors.As(err, &exists) {
			r.out.Eprintf("db-slice: %v\n", err)

			return ExitRefused
		}

		r.out.Eprintf("db-slice: %v\n", err)

		return ExitFailure
	}

	var rows int64
	for _, table := range result.Tables {
		rows += table.Rows
	}

	r.out.Printf("\n%s %s, %s from %s\n",
		output.Success.Render("loaded"), humanPlural(int64(len(result.Tables)), "table"),
		humanPlural(rows, "row"), opts.from)

	return ExitClean
}

func totals(tables []bundle.Table) (rows, bytes int64) {
	for _, table := range tables {
		rows += table.Rows
		bytes += table.Bytes
	}

	return rows, bytes
}
