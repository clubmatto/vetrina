// Package cli holds the db-slice command line.
//
// It lives in a library rather than in package main so a caller can embed it,
// the way db-diff does for its Pro layer.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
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

// RunFromArgs runs the command line over os.Args and returns the exit code.
func RunFromArgs(version string) int {
	return run(version, os.Args[1:], os.Stdout, os.Stderr)
}

func run(version string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, rootUsage)

		return ExitFailure
	}

	switch args[0] {
	case "export":
		return runExport(args[1:], stdout, stderr)
	case "load":
		fmt.Fprintln(stderr, "db-slice: load is not implemented yet")

		return ExitFailure
	case "help", "-h", "--help":
		fmt.Fprint(stdout, rootUsage)

		return ExitClean
	case "version", "--version", "-version":
		fmt.Fprintf(stdout, "db-slice %s\n", version)

		return ExitClean
	default:
		fmt.Fprintf(stderr, "db-slice: unknown command %q\n", args[0])
		fmt.Fprint(stderr, rootUsage)

		return ExitFailure
	}
}

func runExport(args []string, stdout, stderr io.Writer) int {
	var opts exportOptions

	fs := newExportFlagSet(stderr, &opts)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitClean
		}

		return ExitFailure
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "db-slice: unexpected argument %q\n", fs.Arg(0))

		return ExitFailure
	}
	if opts.source == "" {
		fmt.Fprintln(stderr, "db-slice: --source is required")

		return ExitFailure
	}
	if strings.TrimSpace(opts.out) == "" {
		fmt.Fprintln(stderr, "db-slice: --out must not be empty")

		return ExitFailure
	}

	spec, err := opts.spec()
	if err != nil {
		fmt.Fprintf(stderr, "db-slice: %v\n", err)

		return ExitFailure
	}

	if !opts.dryRun {
		fmt.Fprintln(stderr, "db-slice: exporting is not implemented yet; run with --dry-run to print the plan")

		return ExitFailure
	}

	printPlan(stdout, spec)

	return ExitClean
}
