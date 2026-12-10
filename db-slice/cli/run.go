// Package cli holds the db-slice command line.
//
// It lives in a library rather than in package main so a caller can embed it,
// the way db-diff does for its Pro layer.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"matto.club/vetrina/db-slice/catalog"
	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/pg"
	"matto.club/vetrina/db-slice/slice"
)

// Exit codes. A refusal is distinct from a failure, so a script can tell "the
// tool declined to do this" apart from "it could not".
const (
	// ExitClean means the command did what it was asked.
	ExitClean = 0
	// ExitRefused means the tool declined, for example because a target already
	// holds data.
	ExitRefused = 1
	// ExitFailure means the command could not complete.
	ExitFailure = 2
)

// source is the database a slice is read from.
type source interface {
	Catalog(ctx context.Context) (*catalog.Catalog, error)
	Close() error
}

// opener connects to a source database.
type opener func(ctx context.Context, dsn string) (source, error)

func openPostgres(ctx context.Context, dsn string) (source, error) {
	return pg.Open(ctx, dsn)
}

// runner is one invocation of the command line: where it writes, and how it
// reaches a database. Tests replace the opener with a fixed source.
type runner struct {
	stdout io.Writer
	stderr io.Writer
	open   opener
}

// RunFromArgs runs the command line over os.Args and returns the exit code.
func RunFromArgs(version string) int {
	return run(version, os.Args[1:], os.Stdout, os.Stderr)
}

func run(version string, args []string, stdout, stderr io.Writer) int {
	r := &runner{stdout: stdout, stderr: stderr, open: openPostgres}

	return r.dispatch(version, args)
}

func (r *runner) dispatch(version string, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(r.stderr, rootUsage)

		return ExitFailure
	}

	switch args[0] {
	case "export":
		return r.export(args[1:])
	case "load":
		fmt.Fprintln(r.stderr, "db-slice: load is not implemented yet")

		return ExitFailure
	case "help", "-h", "--help":
		fmt.Fprint(r.stdout, rootUsage)

		return ExitClean
	case "version", "--version", "-version":
		fmt.Fprintf(r.stdout, "db-slice %s\n", version)

		return ExitClean
	default:
		fmt.Fprintf(r.stderr, "db-slice: unknown command %q\n", args[0])
		fmt.Fprint(r.stderr, rootUsage)

		return ExitFailure
	}
}

func (r *runner) export(args []string) int {
	var opts exportOptions

	fs := newExportFlagSet(r.stderr, &opts)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitClean
		}

		return ExitFailure
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(r.stderr, "db-slice: unexpected argument %q\n", fs.Arg(0))

		return ExitFailure
	}
	if opts.source == "" {
		fmt.Fprintln(r.stderr, "db-slice: --source is required")

		return ExitFailure
	}
	if strings.TrimSpace(opts.out) == "" {
		fmt.Fprintln(r.stderr, "db-slice: --out must not be empty")

		return ExitFailure
	}

	spec, err := opts.spec()
	if err != nil {
		fmt.Fprintf(r.stderr, "db-slice: %v\n", err)

		return ExitFailure
	}

	if !opts.dryRun {
		fmt.Fprintln(r.stderr, "db-slice: exporting is not implemented yet; run with --dry-run to print the plan")

		return ExitFailure
	}

	plan, err := r.plan(opts.source, spec)
	if err != nil {
		fmt.Fprintf(r.stderr, "db-slice: %v\n", err)

		return ExitFailure
	}

	printPlan(r.stdout, spec, plan)

	return ExitClean
}

// plan opens the source and resolves the slice against its real schema.
func (r *runner) plan(dsn string, spec slice.Spec) (*closure.Plan, error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	src, err := r.open(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()

	cat, err := src.Catalog(ctx)
	if err != nil {
		return nil, err
	}

	return closure.Build(spec, cat)
}
