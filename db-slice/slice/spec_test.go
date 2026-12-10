package slice_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/slice"
)

func TestParseRoot(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    slice.Root
		wantErr string
	}{
		{
			name:  "a table with no predicate takes every row",
			value: "orders",
			want:  slice.Root{Table: "orders"},
		},
		{
			name:  "a predicate cuts the table",
			value: "orders:tenant_id = 42",
			want:  slice.Root{Table: "orders", Predicate: "tenant_id = 42"},
		},
		{
			name:  "only the first colon separates the table from the predicate",
			value: "orders:created_at > now()::date",
			want:  slice.Root{Table: "orders", Predicate: "created_at > now()::date"},
		},
		{
			name:  "a schema qualified table is allowed",
			value: "public.orders:status = 'new'",
			want:  slice.Root{Table: "public.orders", Predicate: "status = 'new'"},
		},
		{
			name:  "space around either side is trimmed",
			value: " orders : tenant_id = 42 ",
			want:  slice.Root{Table: "orders", Predicate: "tenant_id = 42"},
		},
		{
			name:    "an empty value has no table",
			value:   "",
			wantErr: "table name is empty",
		},
		{
			name:    "an empty predicate is a mistake",
			value:   "orders:",
			wantErr: "empty predicate",
		},
		{
			name:    "a predicate without a table is a mistake",
			value:   ":tenant_id = 42",
			wantErr: "table name is empty",
		},
		{
			name:    "whitespace in a table name is rejected",
			value:   "ord ers",
			wantErr: "contains a separator",
		},
		{
			name:    "a comma in a table name is rejected",
			value:   "orders,users",
			wantErr: "contains a separator",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := slice.ParseRoot(tt.value)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, root)
		})
	}
}

func TestParseTableList(t *testing.T) {
	tests := []struct {
		name    string
		values  []string
		want    []string
		wantErr string
	}{
		{
			name:   "comma separated values are split",
			values: []string{"plans,countries", "users"},
			want:   []string{"plans", "countries", "users"},
		},
		{
			name:   "space around the names is trimmed",
			values: []string{" plans , countries "},
			want:   []string{"plans", "countries"},
		},
		{
			name:   "no values means no tables",
			values: nil,
			want:   nil,
		},
		{
			name:    "a duplicate is rejected",
			values:  []string{"plans", "plans"},
			wantErr: "listed more than once",
		},
		{
			name:    "an empty entry is rejected",
			values:  []string{"plans,,"},
			wantErr: "table name is empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tables, err := slice.ParseTableList(tt.values)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, tables)
		})
	}
}

func TestParseColumns(t *testing.T) {
	tests := []struct {
		name        string
		value       string
		wantTable   string
		wantColumns []string
		wantErr     string
	}{
		{
			name:        "a column list is parsed",
			value:       "orders:id,status,total",
			wantTable:   "orders",
			wantColumns: []string{"id", "status", "total"},
		},
		{
			name:        "space around the names is trimmed",
			value:       "orders: id , status ",
			wantTable:   "orders",
			wantColumns: []string{"id", "status"},
		},
		{
			name:    "a spec without a colon is rejected",
			value:   "orders",
			wantErr: "missing a colon",
		},
		{
			name:    "an empty list is rejected",
			value:   "orders:",
			wantErr: "column list for table \"orders\" is empty",
		},
		{
			name:    "a duplicate column is rejected",
			value:   "orders:id,id",
			wantErr: "listed more than once",
		},
		{
			name:    "an empty column name is rejected",
			value:   "orders:id,,total",
			wantErr: "column name is empty",
		},
		{
			name:    "a table without a name is rejected",
			value:   ":id",
			wantErr: "table name is empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, columns, err := slice.ParseColumns(tt.value)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantTable, table)
			assert.Equal(t, tt.wantColumns, columns)
		})
	}
}

func TestSpecValidate(t *testing.T) {
	valid := func() slice.Spec {
		return slice.Spec{
			Roots:   []slice.Root{{Table: "orders", Predicate: "tenant_id = 42"}},
			Parents: true,
			Sample:  100,
		}
	}

	tests := []struct {
		name    string
		spec    func() slice.Spec
		wantErr string
	}{
		{
			name: "a minimal spec is valid",
			spec: valid,
		},
		{
			name: "no roots is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Roots = nil

				return s
			},
			wantErr: "at least one table is required",
		},
		{
			name: "negative children is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Children = -1

				return s
			},
			wantErr: "children cannot be negative",
		},
		{
			name: "a sample below one is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Sample = 0

				return s
			},
			wantErr: "sample must be between 1 and 100",
		},
		{
			name: "a sample above one hundred is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Sample = 101

				return s
			},
			wantErr: "sample must be between 1 and 100",
		},
		{
			name: "a root listed twice is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Roots = append(s.Roots, slice.Root{Table: "orders"})

				return s
			},
			wantErr: "is a root more than once",
		},
		{
			name: "a table that is a root and a reference is an error",
			spec: func() slice.Spec {
				s := valid()
				s.ReferenceTables = []string{"orders"}

				return s
			},
			wantErr: "is both a root and a reference table",
		},
		{
			name: "a table that is a root and excluded is an error",
			spec: func() slice.Spec {
				s := valid()
				s.ExcludeTables = []string{"orders"}

				return s
			},
			wantErr: "is both a root and excluded",
		},
		{
			name: "a table that is a reference and excluded is an error",
			spec: func() slice.Spec {
				s := valid()
				s.ReferenceTables = []string{"plans"}
				s.ExcludeTables = []string{"plans"}

				return s
			},
			wantErr: "is both a reference table and excluded",
		},
		{
			name: "columns for an excluded table are an error",
			spec: func() slice.Spec {
				s := valid()
				s.ExcludeTables = []string{"events"}
				s.Columns = map[string]slice.ColumnSet{
					"events": {Include: []string{"id"}},
				}

				return s
			},
			wantErr: "is excluded but has column selections",
		},
		{
			name: "both included and excluded columns are an error",
			spec: func() slice.Spec {
				s := valid()
				s.Columns = map[string]slice.ColumnSet{
					"orders": {Include: []string{"id"}, Exclude: []string{"total"}},
				}

				return s
			},
			wantErr: "has both included and excluded columns",
		},
		{
			name: "an empty column set is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Columns = map[string]slice.ColumnSet{"orders": {}}

				return s
			},
			wantErr: "has no columns",
		},
		{
			name: "a duplicate column is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Columns = map[string]slice.ColumnSet{
					"orders": {Include: []string{"id", "id"}},
				}

				return s
			},
			wantErr: "listed more than once",
		},
		{
			name: "valid column selections are allowed",
			spec: func() slice.Spec {
				s := valid()
				s.Columns = map[string]slice.ColumnSet{
					"orders": {Include: []string{"id", "status"}},
					"users":  {Exclude: []string{"email"}},
				}

				return s
			},
		},
		{
			name: "a duplicate reference table is an error",
			spec: func() slice.Spec {
				s := valid()
				s.ReferenceTables = []string{"plans", "plans"}

				return s
			},
			wantErr: "is a reference table more than once",
		},
		{
			name: "a column name with a space is an error",
			spec: func() slice.Spec {
				s := valid()
				s.Columns = map[string]slice.ColumnSet{
					"orders": {Include: []string{"ord er"}},
				}

				return s
			},
			wantErr: "contains a separator",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.spec().Validate()

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
		})
	}
}
