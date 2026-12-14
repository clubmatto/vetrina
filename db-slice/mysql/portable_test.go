package mysql

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/schema"
)

func TestPortableColumnMapsMySQLTypes(t *testing.T) {
	tests := []struct {
		name      string
		column    schema.Column
		canonical string
		unsigned  bool
		precision int
		scale     int
		wantError bool
	}{
		{
			name:      "boolean spelling",
			column:    schema.Column{Name: "c", Type: "tinyint(1)"},
			canonical: bundle.CanonicalBool,
		},
		{
			name:      "unsigned integer",
			column:    schema.Column{Name: "c", Type: "bigint unsigned"},
			canonical: bundle.CanonicalInt, unsigned: true,
		},
		{
			name:      "double",
			column:    schema.Column{Name: "c", Type: "double"},
			canonical: bundle.CanonicalFloat,
		},
		{
			name:      "decimal",
			column:    schema.Column{Name: "c", Type: "decimal(10,2)", Precision: 10, Scale: 2},
			canonical: bundle.CanonicalDecimal, precision: 10, scale: 2,
		},
		{
			name:      "varchar",
			column:    schema.Column{Name: "c", Type: "varchar(20)"},
			canonical: bundle.CanonicalText,
		},
		{
			name:      "blob",
			column:    schema.Column{Name: "c", Type: "longblob"},
			canonical: bundle.CanonicalBytes,
		},
		{
			name:      "date",
			column:    schema.Column{Name: "c", Type: "date"},
			canonical: bundle.CanonicalDate,
		},
		{
			name:      "time",
			column:    schema.Column{Name: "c", Type: "time(6)"},
			canonical: bundle.CanonicalTime,
		},
		{
			name:      "datetime",
			column:    schema.Column{Name: "c", Type: "datetime(6)"},
			canonical: bundle.CanonicalTimestamp,
		},
		{
			name:      "timestamp",
			column:    schema.Column{Name: "c", Type: "timestamp(6)"},
			canonical: bundle.CanonicalTimestampTZ,
		},
		{
			name:      "json is source native",
			column:    schema.Column{Name: "c", Type: "json"},
			canonical: "",
		},
		{
			name:      "enum is source native",
			column:    schema.Column{Name: "c", Type: "enum('a','b')"},
			canonical: "",
		},
		{
			name:      "geometry is refused",
			column:    schema.Column{Name: "c", Type: "geometry"},
			wantError: true,
		},
		{
			name:      "unknown type is refused",
			column:    schema.Column{Name: "c", Type: "madeuptype"},
			wantError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			portable, err := mysqlPortableColumn(test.column)
			if test.wantError {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.canonical, portable.Canonical)
			assert.Equal(t, test.unsigned, portable.Unsigned)
			assert.Equal(t, test.precision, portable.Precision)
			assert.Equal(t, test.scale, portable.Scale)
			assert.Equal(t, test.column.Type, portable.SourceType)
		})
	}
}

func TestParseMySQLTime(t *testing.T) {
	tests := []struct {
		text string
		want int64
	}{
		{"00:00:00", 0},
		{"12:34:56.789123", 45296789123},
		{"-12:34:56.789000", -45296789000},
		{"838:59:59.000000", 3020399000000},
	}

	for _, test := range tests {
		t.Run(test.text, func(t *testing.T) {
			got, err := parseMySQLTime(test.text)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}

	_, err := parseMySQLTime("12:34")
	require.Error(t, err)
}

func TestMySQLPortableFloat(t *testing.T) {
	portable := bundle.Column{Name: "c", Canonical: bundle.CanonicalFloat, SourceType: "double"}

	value, err := mysqlPortableValue(portable, []byte("1.5"))
	require.NoError(t, err)
	assert.Equal(t, 1.5, value)
}
