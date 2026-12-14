package schema_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/schema"
)

func table(name string, columns ...string) schema.Table {
	cols := make([]schema.Column, len(columns))
	for i, column := range columns {
		cols[i] = schema.Column{Name: column}
	}

	schemaName, tableName := splitTable(name)

	return schema.Table{Schema: schemaName, Name: tableName, Columns: cols}
}

func foreignKey(child string, childColumns []string, parent string, parentColumns []string) schema.ForeignKey {
	childSchema, childTable := splitTable(child)
	parentSchema, parentTable := splitTable(parent)

	return schema.ForeignKey{
		ChildSchema:   childSchema,
		ChildTable:    childTable,
		ChildColumns:  childColumns,
		ParentSchema:  parentSchema,
		ParentTable:   parentTable,
		ParentColumns: parentColumns,
	}
}

func splitTable(name string) (string, string) {
	schemaName, tableName, ok := strings.Cut(name, ".")
	if !ok {
		return "", name
	}

	return schemaName, tableName
}

func TestNewRejectsMalformedSchemas(t *testing.T) {
	tests := []struct {
		name    string
		tables  []schema.Table
		keys    []schema.ForeignKey
		wantErr string
	}{
		{
			name:    "a table needs a name",
			tables:  []schema.Table{{}},
			wantErr: "table name is empty",
		},
		{
			name:    "two tables cannot share a key",
			tables:  []schema.Table{table("public.users", "id"), table("public.users", "id")},
			wantErr: "listed more than once",
		},
		{
			name:    "a foreign key needs a known child",
			tables:  []schema.Table{table("users", "id")},
			keys:    []schema.ForeignKey{foreignKey("orders", []string{"user_id"}, "users", []string{"id"})},
			wantErr: "unknown child table",
		},
		{
			name:    "a foreign key needs a known parent",
			tables:  []schema.Table{table("orders", "id", "user_id"), table("users", "id")},
			keys:    []schema.ForeignKey{foreignKey("orders", []string{"user_id"}, "teams", []string{"id"})},
			wantErr: "unknown parent table",
		},
		{
			name:    "a foreign key needs columns",
			tables:  []schema.Table{table("orders", "id"), table("users", "id")},
			keys:    []schema.ForeignKey{foreignKey("orders", nil, "users", nil)},
			wantErr: "has no columns",
		},
		{
			name:   "both sides need the same number of columns",
			tables: []schema.Table{table("orders", "id", "user_id"), table("users", "id")},
			keys: []schema.ForeignKey{
				foreignKey("orders", []string{"id", "user_id"}, "users", []string{"id"}),
			},
			wantErr: "child columns and",
		},
		{
			name:    "the child columns must exist",
			tables:  []schema.Table{table("orders", "id"), table("users", "id")},
			keys:    []schema.ForeignKey{foreignKey("orders", []string{"user_id"}, "users", []string{"id"})},
			wantErr: `unknown column "user_id" on table "orders"`,
		},
		{
			name:    "the parent columns must exist",
			tables:  []schema.Table{table("orders", "id", "user_id"), table("users", "id")},
			keys:    []schema.ForeignKey{foreignKey("orders", []string{"user_id"}, "users", []string{"email"})},
			wantErr: `unknown column "email" on table "users"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := schema.New(schema.Postgres, tt.tables, tt.keys)

			require.Error(t, err)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestLookup(t *testing.T) {
	tests := []struct {
		name    string
		tables  []schema.Table
		lookup  string
		want    string
		wantErr string
	}{
		{
			name:   "an exact name wins",
			tables: []schema.Table{table("users", "id")},
			lookup: "users",
			want:   "users",
		},
		{
			name:   "an unqualified name reaches the only schema with it",
			tables: []schema.Table{table("public.users", "id")},
			lookup: "users",
			want:   "public.users",
		},
		{
			name:   "a qualified name is matched exactly",
			tables: []schema.Table{table("public.users", "id")},
			lookup: "public.users",
			want:   "public.users",
		},
		{
			name:    "an unknown table is an error",
			tables:  []schema.Table{table("users", "id")},
			lookup:  "orders",
			wantErr: "not in the source",
		},
		{
			name:    "a qualified name does not fall back to the base name",
			tables:  []schema.Table{table("public.users", "id")},
			lookup:  "other.users",
			wantErr: "not in the source",
		},
		{
			name:    "an unqualified name is ambiguous across schemas",
			tables:  []schema.Table{table("public.users", "id"), table("other.users", "id")},
			lookup:  "users",
			wantErr: "is ambiguous",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := schema.New(schema.Postgres, tt.tables, nil)
			require.NoError(t, err)

			found, err := c.Lookup(tt.lookup)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, found.Key())
		})
	}
}

func TestTablesAreSorted(t *testing.T) {
	c, err := schema.New(schema.Postgres, []schema.Table{
		table("users", "id"),
		table("orders", "id"),
		table("order_items", "id"),
	}, nil)
	require.NoError(t, err)

	names := make([]string, 0, 3)
	for _, table := range c.Tables {
		names = append(names, table.Key())
	}

	assert.Equal(t, []string{"order_items", "orders", "users"}, names)
}

func TestParentsAndChildrenAreOrdered(t *testing.T) {
	c, err := schema.New(schema.Postgres, []schema.Table{
		table("orders", "id", "user_id", "approver_id"),
		table("users", "id"),
	}, []schema.ForeignKey{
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

func TestPrimaryKeyFallsBackToSortingKey(t *testing.T) {
	c, err := schema.New(schema.ClickHouse, []schema.Table{
		{Schema: "default", Name: "events", SortingKey: []string{"tenant_id", "id"}},
	}, nil)
	require.NoError(t, err)

	assert.Equal(t, []string{"tenant_id", "id"}, c.PrimaryKey("default.events"))
}
