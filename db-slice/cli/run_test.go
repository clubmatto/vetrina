package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runCommand(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()

	var out, errOut bytes.Buffer

	code = run("test", args, &out, &errOut)

	return out.String(), errOut.String(), code
}

func TestExportDryRunPlansTheSlice(t *testing.T) {
	stdout, stderr, code := runCommand(t,
		"export",
		"--source", "postgres://user:pass@localhost:5432/db",
		"--table", "orders:tenant_id = 42",
		"--table", "users",
		"--children", "2",
		"--no-parents",
		"--reference", "plans",
		"--exclude-table", "events",
		"--columns", "orders:id,status,total",
		"--exclude-columns", "users:email",
		"--sample", "10",
		"--dry-run",
	)

	require.Equal(t, ExitClean, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, `roots:
  orders (tenant_id = 42)
  users
parents: no
children: 2
sample: 10%
reference: plans
excluded: events
columns:
  orders: id, status, total
  users: all except email
`, stdout)
}

func TestExportDryRunDefaults(t *testing.T) {
	stdout, stderr, code := runCommand(t,
		"export",
		"--source", "postgres://user:pass@localhost:5432/db",
		"--table", "orders",
		"--dry-run",
	)

	require.Equal(t, ExitClean, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, `roots:
  orders
parents: yes
children: 1
sample: 100%
reference: (none)
excluded: (none)
`, stdout)
}

func TestExportRejectsWhatValidateRejects(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "a slice needs a table",
			args:    []string{"export", "--source", "postgres://localhost/db", "--dry-run"},
			wantErr: "at least one table is required",
		},
		{
			name:    "a slice needs a source",
			args:    []string{"export", "--table", "orders", "--dry-run"},
			wantErr: "--source is required",
		},
		{
			name:    "an empty output path is a mistake",
			args:    []string{"export", "--source", "postgres://localhost/db", "--table", "orders", "--out", "", "--dry-run"},
			wantErr: "--out must not be empty",
		},
		{
			name:    "an empty predicate is a mistake",
			args:    []string{"export", "--source", "postgres://localhost/db", "--table", "orders:", "--dry-run"},
			wantErr: "empty predicate",
		},
		{
			name: "a table cannot be a root and a reference",
			args: []string{
				"export", "--source", "postgres://localhost/db",
				"--table", "orders", "--reference", "orders", "--dry-run",
			},
			wantErr: "is both a root and a reference table",
		},
		{
			name: "a table cannot be a root and excluded",
			args: []string{
				"export", "--source", "postgres://localhost/db",
				"--table", "orders", "--exclude-table", "orders", "--dry-run",
			},
			wantErr: "is both a root and excluded",
		},
		{
			name: "negative children is a mistake",
			args: []string{
				"export", "--source", "postgres://localhost/db",
				"--table", "orders", "--children", "-1", "--dry-run",
			},
			wantErr: "children cannot be negative",
		},
		{
			name: "a sample below one is a mistake",
			args: []string{
				"export", "--source", "postgres://localhost/db",
				"--table", "orders", "--sample", "0", "--dry-run",
			},
			wantErr: "sample must be between 1 and 100",
		},
		{
			name: "a table can only carry one column selection",
			args: []string{
				"export", "--source", "postgres://localhost/db",
				"--table", "orders", "--columns", "orders:id",
				"--columns", "orders:status", "--dry-run",
			},
			wantErr: "given more than once",
		},
		{
			name: "include and exclude columns for one table conflict",
			args: []string{
				"export", "--source", "postgres://localhost/db",
				"--table", "orders", "--columns", "orders:id",
				"--exclude-columns", "orders:status", "--dry-run",
			},
			wantErr: "given more than once",
		},
		{
			name:    "a positional argument is a mistake",
			args:    []string{"export", "--source", "postgres://localhost/db", "--table", "orders", "--dry-run", "extra"},
			wantErr: "unexpected argument",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := runCommand(t, tt.args...)

			require.Equal(t, ExitFailure, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tt.wantErr)
		})
	}
}

func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"version"}} {
		stdout, stderr, code := runCommand(t, args...)

		require.Equal(t, ExitClean, code, stderr)
		assert.Equal(t, "db-slice test\n", stdout)
		assert.Empty(t, stderr)
	}
}

func TestHelp(t *testing.T) {
	stdout, stderr, code := runCommand(t, "help")

	require.Equal(t, ExitClean, code)
	assert.Contains(t, stdout, "db-slice export --source")
	assert.Contains(t, stdout, "db-slice load --target")
	assert.Empty(t, stderr)
}

func TestExportHelp(t *testing.T) {
	stdout, stderr, code := runCommand(t, "export", "--help")

	require.Equal(t, ExitClean, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "--table")
	assert.Contains(t, stderr, "Exit codes")
}

func TestNoCommand(t *testing.T) {
	stdout, stderr, code := runCommand(t)

	require.Equal(t, ExitFailure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "db-slice export --source")
}

func TestUnknownCommand(t *testing.T) {
	stdout, stderr, code := runCommand(t, "nope")

	require.Equal(t, ExitFailure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `unknown command "nope"`)
}
