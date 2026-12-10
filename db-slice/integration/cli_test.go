package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// binaryPath is the db-slice binary under test, built once for the package.
var binaryPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "db-slice-cli")
	if err != nil {
		fmt.Fprintf(os.Stderr, "could not create temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)

	binaryPath = filepath.Join(dir, "db-slice")

	build := exec.Command("go", "build", "-o", binaryPath, "matto.club/vetrina/db-slice")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "could not build db-slice: %v\n", err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// runBinary runs db-slice and returns its stdout, stderr and exit code.
func runBinary(t *testing.T, args ...string) (string, string, int) {
	t.Helper()

	cmd := exec.Command(binaryPath, args...)

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			require.NoErrorf(t, err, "running %v", args)
		}

		code = exitErr.ExitCode()
	}

	return stdout.String(), stderr.String(), code
}

func TestExportDryRunAgainstAPostgresSource(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t, ctx)

	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	for _, statement := range schema[:6] {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err, "exec: %s", statement)
	}

	stdout, stderr, code := runBinary(t,
		"export",
		"--source", dsn,
		"--table", "orders:total > 0",
		"--children", "1",
		"--reference", "plans",
		"--exclude-table", "events",
		"--dry-run",
	)

	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "tables (in load order):")
	assert.Contains(t, stdout, "public.plans")
	assert.Contains(t, stdout, "public.users")
	assert.Contains(t, stdout, "public.orders")
	assert.Contains(t, stdout, "public.order_items")
	assert.NotContains(t, stdout, "public.events")
}

func TestExportDryRunFailsOnATableTheSourceDoesNotHave(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t, ctx)

	_, stderr, code := runBinary(t,
		"export", "--source", dsn, "--table", "nope", "--dry-run",
	)

	require.Equal(t, 2, code)
	assert.Contains(t, stderr, `table "nope" is not in the source`)
}
