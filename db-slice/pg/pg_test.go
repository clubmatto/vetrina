package pg

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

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
		{"public", "users", "id", false},
		{"public", "users", "email", false},
		{"public", "orders", "id", false},
		{"public", "orders", "user_id", true},
	}}

	tables, err := readTables(rows)
	require.NoError(t, err)

	assert.Equal(t, []catalog.Table{
		{Name: "public.users", Columns: []catalog.Column{
			{Name: "id", Nullable: false},
			{Name: "email", Nullable: false},
		}},
		{Name: "public.orders", Columns: []catalog.Column{
			{Name: "id", Nullable: false},
			{Name: "user_id", Nullable: true},
		}},
	}, tables)
}

func TestReadTablesReportsAScanError(t *testing.T) {
	rows := &fakeRows{
		rows:    [][]any{{"public", "users", "id", false}},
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
