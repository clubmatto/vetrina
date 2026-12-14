package cli

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/output"
	"matto.club/vetrina/db-slice/transfer"
	"matto.club/vetrina/schema"
)

func runCommand(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()

	return runWithSource(t, fakeSource{cat: testCatalog(t)}, args...)
}

func runWithSource(t *testing.T, src Source, args ...string) (stdout, stderr string, code int) {
	t.Helper()

	var out, errOut bytes.Buffer

	r := &runner{
		out: output.New(&out, &errOut, false),
		open: func(context.Context, string) (Source, error) {
			return src, nil
		},
	}

	code = r.dispatch("test", args)

	return out.String(), errOut.String(), code
}

// fakeSource stands in for a database the tests do not have.
type fakeSource struct {
	cat *schema.Catalog
	err error
}

func (f fakeSource) Engine() string {
	return "postgres"
}

func (f fakeSource) Catalog(context.Context) (*schema.Catalog, error) {
	return f.cat, f.err
}

func (f fakeSource) DB() *sql.DB {
	return nil
}

func (f fakeSource) Close() error {
	return nil
}

func (f fakeSource) Export(context.Context, *schema.Catalog,
	transfer.ExportOptions,
) (*bundle.Manifest, error) {
	return nil, errors.New("not implemented in tests")
}

func (f fakeSource) Load(context.Context, string,
	transfer.LoadOptions,
) (*transfer.LoadResult, error) {
	return nil, errors.New("not implemented in tests")
}

// testCatalog is the schema the dry-run tests resolve against: an order has a
// customer, line items, and an audit trail, and plans are copied whole.
func testCatalog(t *testing.T) *schema.Catalog {
	t.Helper()

	cat, err := schema.New(schema.Postgres,
		[]schema.Table{
			{Schema: "public", Name: "events", Columns: []schema.Column{
				{Name: "id"}, {Name: "order_id", Nullable: true},
			}},
			{Schema: "public", Name: "order_items", Columns: []schema.Column{
				{Name: "id"}, {Name: "order_id"},
			}},
			{Schema: "public", Name: "orders", Columns: []schema.Column{
				{Name: "id"}, {Name: "user_id"}, {Name: "total"},
			}},
			{Schema: "public", Name: "plans", Columns: []schema.Column{{Name: "id"}, {Name: "name"}}},
			{Schema: "public", Name: "users", Columns: []schema.Column{{Name: "id"}, {Name: "email"}}},
		},
		[]schema.ForeignKey{
			{
				Name:        "events_order_id_fkey",
				ChildSchema: "public", ChildTable: "events",
				ChildColumns: []string{"order_id"},
				ParentSchema: "public", ParentTable: "orders",
				ParentColumns: []string{"id"},
			},
			{
				Name:        "order_items_order_id_fkey",
				ChildSchema: "public", ChildTable: "order_items",
				ChildColumns: []string{"order_id"},
				ParentSchema: "public", ParentTable: "orders",
				ParentColumns: []string{"id"},
			},
			{
				Name:        "orders_user_id_fkey",
				ChildSchema: "public", ChildTable: "orders",
				ChildColumns: []string{"user_id"},
				ParentSchema: "public", ParentTable: "users",
				ParentColumns: []string{"id"},
			},
		},
	)
	require.NoError(t, err)

	return cat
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

tables (in load order):
  public.plans        reference
  public.users        root
  public.orders       root
  public.order_items  child depth 1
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

tables (in load order):
  public.users        parent
  public.orders       root
  public.events       child depth 1
  public.order_items  child depth 1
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

func TestExportDryRunNamesTheCycle(t *testing.T) {
	cat, err := schema.New(schema.Postgres,
		[]schema.Table{
			{Schema: "public", Name: "a", Columns: []schema.Column{{Name: "id"}, {Name: "b_id", Nullable: true}}},
			{Schema: "public", Name: "b", Columns: []schema.Column{{Name: "id"}, {Name: "a_id", Nullable: true}}},
		},
		[]schema.ForeignKey{
			{
				Name:        "a_b_id_fkey",
				ChildSchema: "public", ChildTable: "a",
				ChildColumns: []string{"b_id"},
				ParentSchema: "public", ParentTable: "b",
				ParentColumns: []string{"id"},
			},
			{
				Name:        "b_a_id_fkey",
				ChildSchema: "public", ChildTable: "b",
				ChildColumns: []string{"a_id"},
				ParentSchema: "public", ParentTable: "a",
				ParentColumns: []string{"id"},
			},
		},
	)
	require.NoError(t, err)

	stdout, stderr, code := runWithSource(t, fakeSource{cat: cat},
		"export", "--source", "postgres://localhost/db", "--table", "a", "--children", "0", "--dry-run",
	)

	require.Equal(t, ExitClean, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, `roots:
  a
parents: yes
children: 0
sample: 100%
reference: (none)
excluded: (none)

tables (in load order):
  public.a  root
  public.b  parent

cycle: public.a, public.b
  defer the foreign keys on these tables until the rows are loaded
`, stdout)
}

func TestExportDryRunRejectsATableTheSourceDoesNotHave(t *testing.T) {
	stdout, stderr, code := runCommand(t,
		"export", "--source", "postgres://localhost/db", "--table", "nope", "--dry-run",
	)

	require.Equal(t, ExitFailure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `table "nope" is not in the source`)
}

func TestExportReportsASourceItCannotRead(t *testing.T) {
	stdout, stderr, code := runWithSource(t,
		fakeSource{err: errors.New("dial tcp 127.0.0.1:5432: connection refused")},
		"export", "--source", "postgres://localhost/db", "--table", "orders", "--dry-run",
	)

	require.Equal(t, ExitFailure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "connection refused")
}

func TestLoadRequiresTargetAndBundle(t *testing.T) {
	stdout, stderr, code := runCommand(t, "load")

	require.Equal(t, ExitFailure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "--target is required")

	stdout, stderr, code = runCommand(t, "load", "--target", "postgres://localhost/db")

	require.Equal(t, ExitFailure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "--from is required")
}
