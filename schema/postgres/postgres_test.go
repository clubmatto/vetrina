package postgres

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/schema"
)

type fakeRows struct {
	rows    [][]any
	current int
	scanErr int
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

func (f *fakeRows) Err() error   { return f.err }
func (f *fakeRows) Close() error { return nil }

func assign(dest, value any) error {
	switch d := dest.(type) {
	case *sql.NullString:
		if value == nil {
			d.Valid = false

			return nil
		}
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("cannot scan %T into sql.NullString", value)
		}
		d.String, d.Valid = s, true

		return nil
	case *sql.NullInt64:
		if value == nil {
			d.Valid = false

			return nil
		}
		n, ok := value.(int64)
		if !ok {
			return fmt.Errorf("cannot scan %T into sql.NullInt64", value)
		}
		d.Int64, d.Valid = n, true

		return nil
	}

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

func TestReadTablesGroupsColumnsAndKeepsFacts(t *testing.T) {
	rows := &fakeRows{rows: [][]any{
		{"public", "users", "r", int64(20), "id", 1, "bigint", false, "", "d", "", "users_id_seq"},
		{"public", "users", "r", int64(100), "state", 2, "myenum", false, "", "", "", ""},
		{"public", "users", "r", int64(20), "width", 3, "integer", true, "", "", "", ""},
		{"public", "users", "r", int64(20), "computed", 4, "integer", true,
			"(width + 1)", "", "s", ""},
		{"public", "orders", "p", int64(1700), "id", 1, "numeric(10,2)", false, "", "", "", ""},
		{"public", "orders", "p", int64(25), "tags", 2, "text[]", true, "", "", "", ""},
	}}

	tables, err := readTables(rows, map[int64][]string{100: {"open", "closed"}})
	require.NoError(t, err)
	require.Len(t, tables, 2)

	users := tables[0]
	assert.Equal(t, "public", users.Schema)
	assert.Equal(t, "users", users.Name)
	assert.Equal(t, schema.TableOrdinary, users.Kind)
	require.Len(t, users.Columns, 4)
	assert.Equal(t, schema.IdentityByDefault, users.Columns[0].Identity)
	assert.Equal(t, "users_id_seq", users.Columns[0].Sequence)
	assert.Equal(t, []string{"open", "closed"}, users.Columns[1].EnumValues)
	assert.Equal(t, "computed", users.Columns[3].Name)
	assert.Equal(t, schema.GenerationStored, users.Columns[3].Generation)
	assert.Equal(t, "(width + 1)", users.Columns[3].Generated)
	assert.Empty(t, users.Columns[3].Default)

	orders := tables[1]
	assert.Equal(t, schema.TablePartitioned, orders.Kind)
	require.Len(t, orders.Columns, 2)
	assert.Equal(t, 10, orders.Columns[0].Precision)
	assert.Equal(t, 2, orders.Columns[0].Scale)
	assert.True(t, orders.Columns[1].Array)
}

func TestReadTablesReportsScanAndRowErrors(t *testing.T) {
	_, err := readTables(&fakeRows{
		rows:    [][]any{{"public", "users", "r", int64(1), "id", 1, "bigint", false, "", "", "", ""}},
		scanErr: 1,
	}, nil)
	require.Error(t, err)
	assert.ErrorContains(t, err, "scan failed")

	_, err = readTables(&fakeRows{err: errors.New("connection lost")}, nil)
	require.Error(t, err)
	assert.ErrorContains(t, err, "connection lost")
}

func TestReadConstraintsKeepsCompositeOrderAndActions(t *testing.T) {
	rows := &fakeRows{rows: [][]any{
		{"public", "order_items", "orders_items_fkey", "f",
			"FOREIGN KEY (tenant_id, order_id) REFERENCES orders(tenant_id, id)",
			"c", "a", "tenant_id", "public", "orders", "tenant_id"},
		{"public", "order_items", "orders_items_fkey", "f",
			"FOREIGN KEY (tenant_id, order_id) REFERENCES orders(tenant_id, id)",
			"c", "a", "order_id", "public", "orders", "id"},
		{"public", "orders", "orders_pkey", "p", "PRIMARY KEY (id)",
			" ", " ", "id", "", "", nil},
	}}

	constraints, keys, err := readConstraints(rows)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, "orders_items_fkey", keys[0].Name)
	assert.Equal(t, []string{"tenant_id", "order_id"}, keys[0].ChildColumns)
	assert.Equal(t, []string{"tenant_id", "id"}, keys[0].ParentColumns)
	assert.Equal(t, "CASCADE", keys[0].OnDelete)
	assert.Equal(t, "NO ACTION", keys[0].OnUpdate)

	require.Len(t, constraints, 2)
	assert.Equal(t, schema.ConstraintPrimary, constraints[1].Constraint.Kind)
	assert.Equal(t, []string{"id"}, constraints[1].Constraint.Columns)
}

func TestTypeModifiers(t *testing.T) {
	tests := []struct {
		native    string
		maxLength int
		precision int
		scale     int
		array     bool
	}{
		{native: "character varying(255)", maxLength: 255},
		{native: "numeric(10,2)", precision: 10, scale: 2},
		{native: "timestamp(6) without time zone"},
		{native: "text[]", array: true},
	}

	for _, tt := range tests {
		t.Run(tt.native, func(t *testing.T) {
			_, maxLength, precision, scale, array := typeModifiers(tt.native)
			assert.Equal(t, tt.maxLength, maxLength)
			assert.Equal(t, tt.precision, precision)
			assert.Equal(t, tt.scale, scale)
			assert.Equal(t, tt.array, array)
		})
	}
}
