package catalog_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/catalog"
)

func table(name string, columns ...string) catalog.Table {
	cols := make([]catalog.Column, len(columns))
	for i, column := range columns {
		cols[i] = catalog.Column{Name: column}
	}

	return catalog.Table{Name: name, Columns: cols}
}

func foreignKey(child string, childColumns []string, parent string, parentColumns []string) catalog.ForeignKey {
	return catalog.ForeignKey{
		ChildTable:    child,
		ChildColumns:  childColumns,
		ParentTable:   parent,
		ParentColumns: parentColumns,
	}
}

func TestNewRejectsMalformedSchemas(t *testing.T) {
	tests := []struct {
		name    string
		tables  []catalog.Table
		keys    []catalog.ForeignKey
		wantErr string
	}{
		{
			name:    "a table needs a name",
			tables:  []catalog.Table{{}},
			wantErr: "table name is empty",
		},
		{
			name:    "two tables cannot share a name",
			tables:  []catalog.Table{table("users", "id"), table("users", "id")},
			wantErr: "listed more than once",
		},
		{
			name:    "a foreign key needs a known child",
			tables:  []catalog.Table{table("users", "id")},
			keys:    []catalog.ForeignKey{foreignKey("orders", []string{"user_id"}, "users", []string{"id"})},
			wantErr: "unknown child table",
		},
		{
			name:    "a foreign key needs a known parent",
			tables:  []catalog.Table{table("orders", "id", "user_id"), table("users", "id")},
			keys:    []catalog.ForeignKey{foreignKey("orders", []string{"user_id"}, "teams", []string{"id"})},
			wantErr: "unknown parent table",
		},
		{
			name:    "a foreign key needs columns",
			tables:  []catalog.Table{table("orders", "id"), table("users", "id")},
			keys:    []catalog.ForeignKey{foreignKey("orders", nil, "users", nil)},
			wantErr: "has no columns",
		},
		{
			name:   "both sides need the same number of columns",
			tables: []catalog.Table{table("orders", "id", "user_id"), table("users", "id")},
			keys: []catalog.ForeignKey{
				foreignKey("orders", []string{"id", "user_id"}, "users", []string{"id"}),
			},
			wantErr: "child columns and",
		},
		{
			name:    "the child columns must exist",
			tables:  []catalog.Table{table("orders", "id"), table("users", "id")},
			keys:    []catalog.ForeignKey{foreignKey("orders", []string{"user_id"}, "users", []string{"id"})},
			wantErr: `unknown column "user_id" on table "orders"`,
		},
		{
			name:    "the parent columns must exist",
			tables:  []catalog.Table{table("orders", "id", "user_id"), table("users", "id")},
			keys:    []catalog.ForeignKey{foreignKey("orders", []string{"user_id"}, "users", []string{"email"})},
			wantErr: `unknown column "email" on table "users"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := catalog.New(tt.tables, tt.keys)

			require.Error(t, err)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestLookup(t *testing.T) {
	tests := []struct {
		name    string
		tables  []catalog.Table
		lookup  string
		want    string
		wantErr string
	}{
		{
			name:   "an exact name wins",
			tables: []catalog.Table{table("users", "id")},
			lookup: "users",
			want:   "users",
		},
		{
			name:   "an unqualified name reaches the only schema with it",
			tables: []catalog.Table{table("public.users", "id")},
			lookup: "users",
			want:   "public.users",
		},
		{
			name:   "a qualified name is matched exactly",
			tables: []catalog.Table{table("public.users", "id")},
			lookup: "public.users",
			want:   "public.users",
		},
		{
			name:    "an unknown table is an error",
			tables:  []catalog.Table{table("users", "id")},
			lookup:  "orders",
			wantErr: "not in the source",
		},
		{
			name:    "a qualified name does not fall back to the base name",
			tables:  []catalog.Table{table("public.users", "id")},
			lookup:  "other.users",
			wantErr: "not in the source",
		},
		{
			name:    "an unqualified name is ambiguous across schemas",
			tables:  []catalog.Table{table("public.users", "id"), table("other.users", "id")},
			lookup:  "users",
			wantErr: "is ambiguous",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := catalog.New(tt.tables, nil)
			require.NoError(t, err)

			found, err := c.Lookup(tt.lookup)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, found.Name)
		})
	}
}

func TestTablesAreSorted(t *testing.T) {
	c, err := catalog.New([]catalog.Table{
		table("users", "id"),
		table("orders", "id"),
		table("order_items", "id"),
	}, nil)
	require.NoError(t, err)

	names := make([]string, 0, 3)
	for _, table := range c.Tables() {
		names = append(names, table.Name)
	}

	assert.Equal(t, []string{"order_items", "orders", "users"}, names)
}

func TestParentsAndChildrenAreOrdered(t *testing.T) {
	c, err := catalog.New([]catalog.Table{
		table("orders", "id", "user_id", "approver_id"),
		table("users", "id"),
	}, []catalog.ForeignKey{
		foreignKey("orders", []string{"user_id"}, "users", []string{"id"}),
		foreignKey("orders", []string{"approver_id"}, "users", []string{"id"}),
	})
	require.NoError(t, err)

	parents := c.Parents("orders")
	require.Len(t, parents, 2)
	assert.Equal(t, []string{"approver_id"}, parents[0].ChildColumns)
	assert.Equal(t, []string{"user_id"}, parents[1].ChildColumns)

	children := c.Children("users")
	require.Len(t, children, 2)
	assert.Equal(t, []string{"approver_id"}, children[0].ChildColumns)
}
