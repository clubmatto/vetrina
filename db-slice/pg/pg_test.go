package pg

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/catalog"
)

// fakeRows serves the rows a query would return, one at a time.
type fakeRows struct {
	rows    [][]any
	current int
	scanErr int // the 1-based row that fails to scan, zero for none
	err     error
}

func (f *fakeRows) Next() bool {
	if f.current >= len(f.rows) {
		return false
	}

	f.current++

	return true
}

func (f *fakeRows) Scan(dest ...any) error {
	if f.scanErr == f.current {
		return errors.New("scan failed")
	}

	row := f.rows[f.current-1]
	if len(dest) != len(row) {
		return fmt.Errorf("scan %d destinations for %d values", len(dest), len(row))
	}

	for i := range dest {
		if err := assign(dest[i], row[i]); err != nil {
			return err
		}
	}

	return nil
}

func (f *fakeRows) Err() error { return f.err }

func (f *fakeRows) Close() error { return nil }

func assign(dest, value any) error {
	target := reflect.ValueOf(dest)
	if target.Kind() != reflect.Pointer || target.IsNil() {
		return fmt.Errorf("scan destination is %T, not a pointer", dest)
	}

	source := reflect.ValueOf(value)
	if !source.Type().ConvertibleTo(target.Elem().Type()) {
		return fmt.Errorf("cannot scan %T into %T", value, dest)
	}

	target.Elem().Set(source.Convert(target.Elem().Type()))

	return nil
}

func TestReadTablesGroupsColumns(t *testing.T) {
	rows := &fakeRows{rows: [][]any{
		{"public", "users", false, "id", "bigint", false, "", "", "", ""},
		{"public", "users", false, "email", "text", false, "", "", "", ""},
		{"public", "orders", false, "id", "bigint", false, "nextval('orders_id_seq')", "", "", "orders_id_seq"},
		{"public", "orders", false, "user_id", "bigint", true, "", "", "", ""},
	}}

	tables, err := readTables(rows)
	require.NoError(t, err)

	assert.Equal(t, []catalog.Table{
		{Name: "public.users", Columns: []catalog.Column{
			{Name: "id", Type: "bigint"},
			{Name: "email", Type: "text"},
		}},
		{Name: "public.orders", Columns: []catalog.Column{
			{Name: "id", Type: "bigint", Default: "nextval('orders_id_seq')", Serial: true},
			{Name: "user_id", Type: "bigint", Nullable: true},
		}},
	}, tables)
}

func TestReadTablesKeepsIdentityAndGeneratedColumns(t *testing.T) {
	rows := &fakeRows{rows: [][]any{
		{"public", "orders", false, "id", "bigint", false, "", "d", "", "orders_id_seq"},
		{"public", "orders", false, "total", "numeric(10,2)", false, "", "", "", ""},
		{"public", "orders", false, "with_tax", "numeric", false, "", "", "s", ""},
	}}

	tables, err := readTables(rows)
	require.NoError(t, err)
	require.Len(t, tables, 1)

	assert.Equal(t, "d", tables[0].Columns[0].Identity)
	assert.Equal(t, "", tables[0].Columns[1].Generated)
	assert.Equal(t, "s", tables[0].Columns[2].Generated)
}

func TestReadTablesReportsAScanError(t *testing.T) {
	rows := &fakeRows{
		rows:    [][]any{{"public", "users", false, "id", "bigint", false, "", "", "", ""}},
		scanErr: 1,
	}

	_, err := readTables(rows)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read tables: scan failed")
}

func TestReadTablesReportsARowError(t *testing.T) {
	rows := &fakeRows{err: errors.New("connection lost")}

	_, err := readTables(rows)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read tables: connection lost")
}

func TestReadForeignKeysKeepsCompositeColumnOrder(t *testing.T) {
	rows := &fakeRows{rows: [][]any{
		{int64(1), "orders_user_id_fkey",
			"public", "orders", "user_id",
			"public", "users", "id"},
		{int64(2), "order_items_order_fkey",
			"public", "order_items", "tenant_id",
			"public", "orders", "tenant_id"},
		{int64(2), "order_items_order_fkey",
			"public", "order_items", "order_id",
			"public", "orders", "id"},
	}}

	keys, err := readForeignKeys(rows)
	require.NoError(t, err)

	assert.Equal(t, []catalog.ForeignKey{
		{
			Name:          "orders_user_id_fkey",
			ChildTable:    "public.orders",
			ChildColumns:  []string{"user_id"},
			ParentTable:   "public.users",
			ParentColumns: []string{"id"},
		},
		{
			Name:          "order_items_order_fkey",
			ChildTable:    "public.order_items",
			ChildColumns:  []string{"tenant_id", "order_id"},
			ParentTable:   "public.orders",
			ParentColumns: []string{"tenant_id", "id"},
		},
	}, keys)
}

func TestReadForeignKeysSeparatesKeysWithTheSameName(t *testing.T) {
	rows := &fakeRows{rows: [][]any{
		{int64(3), "fk", "public", "orders", "user_id", "public", "users", "id"},
		{int64(4), "fk", "public", "order_items", "order_id", "public", "orders", "id"},
	}}

	keys, err := readForeignKeys(rows)
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.Equal(t, "public.orders", keys[0].ChildTable)
	assert.Equal(t, "public.order_items", keys[1].ChildTable)
}

func TestReadConstraintsResolvesColumns(t *testing.T) {
	rows := &fakeRows{rows: [][]any{
		{
			"public", "orders", "orders_pkey", "p",
			"PRIMARY KEY (id)",
			pq.StringArray{"id"}, "", "", pq.StringArray{},
		},
		{
			"public", "orders", "orders_user_id_fkey", "f",
			"FOREIGN KEY (user_id) REFERENCES users(id)",
			pq.StringArray{"user_id"}, "public", "users", pq.StringArray{"id"},
		},
	}}

	constraints, err := readConstraints(rows)
	require.NoError(t, err)
	require.Len(t, constraints, 2)

	assert.Equal(t, "public.orders", constraints[0].Table)
	assert.Equal(t, "p", constraints[0].Constraint.Type)
	assert.Equal(t, []string{"id"}, []string(constraints[0].Constraint.Columns))
	assert.Equal(t, "public.users", constraints[1].Constraint.ParentTable)
	assert.Equal(t, []string{"id"}, []string(constraints[1].Constraint.ParentColumns))
}

func TestReadConstraintsReportsAScanError(t *testing.T) {
	rows := &fakeRows{
		rows:    [][]any{{"public", "a", "a_pkey", "p", "PRIMARY KEY (id)", pq.StringArray{"id"}, "", "", pq.StringArray{}}},
		scanErr: 1,
	}

	_, err := readConstraints(rows)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read constraints: scan failed")
}

func TestReadForeignKeysReportsAScanError(t *testing.T) {
	rows := &fakeRows{
		rows:    [][]any{{int64(1), "fk", "public", "a", "b_id", "public", "b", "id"}},
		scanErr: 1,
	}

	_, err := readForeignKeys(rows)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read foreign keys: scan failed")
}

func TestReadForeignKeysReportsARowError(t *testing.T) {
	rows := &fakeRows{err: errors.New("connection lost")}

	_, err := readForeignKeys(rows)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read foreign keys: connection lost")
}
