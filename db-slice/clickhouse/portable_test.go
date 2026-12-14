package clickhouse

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/schema"
)

func TestPortableColumnMapsClickHouseTypes(t *testing.T) {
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
			name:      "bool",
			column:    schema.Column{Name: "c", Type: "Bool"},
			canonical: bundle.CanonicalBool,
		},
		{
			name:      "unsigned int",
			column:    schema.Column{Name: "c", Type: "UInt64"},
			canonical: bundle.CanonicalInt, unsigned: true,
		},
		{
			name:      "float",
			column:    schema.Column{Name: "c", Type: "Float32"},
			canonical: bundle.CanonicalFloat,
		},
		{
			name:      "decimal",
			column:    schema.Column{Name: "c", Type: "Decimal(10, 2)"},
			canonical: bundle.CanonicalDecimal, precision: 10, scale: 2,
		},
		{
			name:      "decimal128",
			column:    schema.Column{Name: "c", Type: "Decimal128(4)"},
			canonical: bundle.CanonicalDecimal, precision: 38, scale: 4,
		},
		{
			name:      "nullable low cardinality string",
			column:    schema.Column{Name: "c", Type: "LowCardinality(Nullable(String))", Nullable: true},
			canonical: bundle.CanonicalText,
		},
		{
			name:      "date32",
			column:    schema.Column{Name: "c", Type: "Date32"},
			canonical: bundle.CanonicalDate,
		},
		{
			name:      "datetime",
			column:    schema.Column{Name: "c", Type: "DateTime('UTC')"},
			canonical: bundle.CanonicalTimestampTZ,
		},
		{
			name:      "datetime64",
			column:    schema.Column{Name: "c", Type: "DateTime64(6, 'UTC')"},
			canonical: bundle.CanonicalTimestampTZ,
		},
		{
			name:      "datetime64 nanoseconds are source native",
			column:    schema.Column{Name: "c", Type: "DateTime64(9, 'UTC')"},
			canonical: "",
		},
		{
			name:      "uuid",
			column:    schema.Column{Name: "c", Type: "UUID"},
			canonical: bundle.CanonicalUUID,
		},
		{
			name:      "array is source native",
			column:    schema.Column{Name: "c", Type: "Array(String)"},
			canonical: "",
		},
		{
			name:      "decimal256 is source native",
			column:    schema.Column{Name: "c", Type: "Decimal256(2)"},
			canonical: "",
		},
		{
			name:      "map is refused",
			column:    schema.Column{Name: "c", Type: "Map(String, UInt64)"},
			wantError: true,
		},
		{
			name:      "unknown type is refused",
			column:    schema.Column{Name: "c", Type: "MadeUp"},
			wantError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			portable, err := clickhousePortableColumn(test.column)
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

func TestClickHouseFloatText(t *testing.T) {
	got, err := clickhouseFloat("3ff8000000000000")
	require.NoError(t, err)
	assert.Equal(t, 1.5, got)

	nan, err := clickhouseFloat("nan")
	require.NoError(t, err)
	assert.True(t, math.IsNaN(nan))

	_, err = clickhouseFloat("1.5")
	require.Error(t, err)
}

func TestClickHouseTypeTimezone(t *testing.T) {
	assert.Equal(t, "Europe/Rome", clickhouseTypeTimezone("DateTime64(6, 'Europe/Rome')"))
	assert.Equal(t, "UTC", clickhouseTypeTimezone("DateTime('UTC')"))
	assert.Equal(t, "UTC", clickhouseTypeTimezone("DateTime64(6)"))
	assert.Equal(t, "UTC", clickhouseTypeTimezone("Nullable(DateTime)"))
}
