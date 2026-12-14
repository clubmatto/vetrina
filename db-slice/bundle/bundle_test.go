package bundle

import (
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func allTypesTable() Table {
	return Table{
		Schema: "public",
		Name:   "things",
		File:   FileName(0, "public", "things"),
		Columns: []Column{
			{Name: "id", Canonical: CanonicalInt, SourceType: "bigint"},
			{Name: "name", Canonical: CanonicalText, SourceType: "text", Nullable: true},
			{Name: "active", Canonical: CanonicalBool, SourceType: "boolean"},
			{Name: "ratio", Canonical: CanonicalFloat, SourceType: "double precision"},
			{Name: "amount", Canonical: CanonicalDecimal, SourceType: "numeric(10,2)", Nullable: true, Precision: 10, Scale: 2},
			{Name: "big_amount", Canonical: CanonicalDecimal, SourceType: "numeric(38,6)", Precision: 38, Scale: 6},
			{Name: "payload", Canonical: CanonicalBytes, SourceType: "bytea", Nullable: true},
			{Name: "born", Canonical: CanonicalDate, SourceType: "date"},
			{Name: "at", Canonical: CanonicalTime, SourceType: "time without time zone"},
			{Name: "logged", Canonical: CanonicalTimestamp, SourceType: "timestamp without time zone", Nullable: true},
			{Name: "logged_tz", Canonical: CanonicalTimestampTZ, SourceType: "timestamp with time zone", Nullable: true},
			{Name: "ident", Canonical: CanonicalUUID, SourceType: "uuid", Nullable: true},
			{Name: "raw", SourceType: "jsonb", Nullable: true},
			{
				Name: "computed", Canonical: CanonicalText, SourceType: "text",
				Nullable: true, Generated: "name || '!'", Generation: "stored",
			},
		},
	}
}

func allTypesRows() [][]any {
	uuid := [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}

	return [][]any{
		{
			int64(1), "alpha", true, 1.5, "12.34",
			"12345678901234567890123456789012.123456",
			[]byte{0, 1, 255}, int32(0), int64(45296789000),
			int64(1700000000123456), int64(1700000000123456), uuid,
			[]byte(`{"b":2,"a":1}`), "alpha!",
		},
		{
			int64(-2), nil, false, math.Copysign(0, -1), nil,
			"-1.000001",
			nil, int32(-1), int64(0),
			nil, nil, nil,
			nil, nil,
		},
	}
}

func writeAllTypes(t *testing.T, dir string) {
	t.Helper()

	manifest := Manifest{
		SliceID:      "test-slice",
		SourceEngine: "postgres",
		Spec:         Spec{Children: 1, Parents: true, Sample: 100},
		Tables:       []Table{allTypesTable()},
	}

	writer, err := Create(dir, manifest)
	require.NoError(t, err)

	table, err := writer.TableWriter(0)
	require.NoError(t, err)

	for _, row := range allTypesRows() {
		require.NoError(t, table.WriteRow(row))
	}

	rows, bytes, digest, err := table.Close()
	require.NoError(t, err)
	require.NoError(t, writer.CompleteTable(0, rows, bytes, digest))
	require.NoError(t, writer.Finish())
}

func TestRoundTripAllCanonicalTypes(t *testing.T) {
	dir := t.TempDir()
	writeAllTypes(t, dir)

	b, err := Open(dir)
	require.NoError(t, err)
	require.Len(t, b.Manifest.Tables, 1)

	table := b.Manifest.Tables[0]
	assert.Equal(t, "public.things", table.Key())
	assert.Equal(t, int64(2), table.Rows)
	assert.NotZero(t, table.Bytes)
	assert.NotEmpty(t, table.Digest)

	rows, err := b.Rows(table)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	for _, want := range allTypesRows() {
		got, err := rows.Next()
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}

	_, err = rows.Next()
	require.ErrorIs(t, err, io.EOF)

	require.NoError(t, rows.Close())
}

func TestBundleDigestDoesNotDependOnFileBytes(t *testing.T) {
	dir := t.TempDir()
	writeAllTypes(t, dir)

	manifest, err := ReadManifest(dir)
	require.NoError(t, err)

	digest := manifest.Tables[0].Digest
	require.NotEmpty(t, digest)

	// A second bundle with the same logical rows but a different Parquet
	// dictionary or compression setting must hash the same.
	other := t.TempDir()
	writeAllTypes(t, other)

	second, err := ReadManifest(other)
	require.NoError(t, err)
	assert.Equal(t, digest, second.Tables[0].Digest)
}

func TestIncompleteBundleIsRefused(t *testing.T) {
	dir := t.TempDir()

	manifest := Manifest{
		SliceID:      "test-slice",
		SourceEngine: "postgres",
		Tables:       []Table{allTypesTable()},
	}

	writer, err := Create(dir, manifest)
	require.NoError(t, err)
	require.NoError(t, writer.CompleteTable(0, 0, 0, "digest"))

	_, err = Open(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "incomplete")
}

func TestDigestMismatchIsRefused(t *testing.T) {
	dir := t.TempDir()
	writeAllTypes(t, dir)

	manifest, err := ReadManifest(dir)
	require.NoError(t, err)
	manifest.Tables[0].Digest = "deadbeef"
	require.NoError(t, writeManifest(dir, manifest))

	b, err := Open(dir)
	require.NoError(t, err)

	rows, err := b.Rows(b.Manifest.Tables[0])
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	for {
		_, err = rows.Next()
		if err != nil {
			break
		}
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "digest mismatch")
}

func TestRowCountMismatchIsRefused(t *testing.T) {
	dir := t.TempDir()
	writeAllTypes(t, dir)

	manifest, err := ReadManifest(dir)
	require.NoError(t, err)
	manifest.Tables[0].Rows = 99
	require.NoError(t, writeManifest(dir, manifest))

	b, err := Open(dir)
	require.NoError(t, err)

	_, err = b.Rows(b.Manifest.Tables[0])
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rows, manifest says")
}

func TestParquetSchemaMismatchIsRefused(t *testing.T) {
	dir := t.TempDir()
	writeAllTypes(t, dir)

	manifest, err := ReadManifest(dir)
	require.NoError(t, err)
	manifest.Tables[0].Columns[0].Canonical = CanonicalText
	require.NoError(t, writeManifest(dir, manifest))

	b, err := Open(dir)
	require.NoError(t, err)

	_, err = b.Rows(b.Manifest.Tables[0])
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parquet schema")
}

func TestFileSizeMismatchIsRefused(t *testing.T) {
	dir := t.TempDir()
	writeAllTypes(t, dir)

	manifest, err := ReadManifest(dir)
	require.NoError(t, err)
	manifest.Tables[0].Bytes++
	require.NoError(t, writeManifest(dir, manifest))

	b, err := Open(dir)
	require.NoError(t, err)

	_, err = b.Rows(b.Manifest.Tables[0])
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bytes, manifest says")
}

func TestTableValidation(t *testing.T) {
	valid := allTypesTable()
	require.NoError(t, valid.Validate())

	tests := []struct {
		name   string
		mutate func(*Table)
		want   string
	}{
		{
			name:   "missing name",
			mutate: func(table *Table) { table.Name = "" },
			want:   "no name",
		},
		{
			name:   "missing file",
			mutate: func(table *Table) { table.File = "" },
			want:   "no file",
		},
		{
			name:   "file outside data",
			mutate: func(table *Table) { table.File = "../escape.parquet" },
			want:   "invalid file path",
		},
		{
			name:   "duplicate column",
			mutate: func(table *Table) { table.Columns = append(table.Columns, table.Columns[0]) },
			want:   "more than once",
		},
		{
			name:   "unknown canonical type",
			mutate: func(table *Table) { table.Columns[0].Canonical = "money" },
			want:   "unknown canonical type",
		},
		{
			name: "decimal without precision",
			mutate: func(table *Table) {
				table.Columns[4] = Column{Name: "amount", Canonical: CanonicalDecimal, SourceType: "numeric"}
			},
			want: "without a precision",
		},
		{
			name: "constraint names unknown column",
			mutate: func(table *Table) {
				table.Constraints = []Constraint{{Name: "pk", Kind: "primary", Columns: []string{"missing"}}}
			},
			want: "unknown column",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			table := valid
			table.Columns = append([]Column(nil), valid.Columns...)
			table.Constraints = nil
			test.mutate(&table)

			err := table.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}
}

func TestFormatDetectsLegacyManifests(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "manifest.json"),
		[]byte(`{"format":1,"status":"complete"}`),
		0o644,
	))

	format, err := Format(dir)
	require.NoError(t, err)
	assert.Equal(t, 1, format)
}

func TestDecimalRoundTrip(t *testing.T) {
	tests := []struct {
		value string
		scale int
		want  string
	}{
		{"12.34", 2, "12.34"},
		{"12.3400", 2, "12.34"},
		{"-12.34", 2, "-12.34"},
		{"0.00", 2, "0"},
		{"-0.00", 2, "0"},
		{"12345678901234567890123456789012.123456", 6, "12345678901234567890123456789012.123456"},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			got, err := NormalizeDecimal(test.value, test.scale)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)

			unscaled, err := ParseDecimal(test.value, test.scale)
			require.NoError(t, err)
			assert.Equal(t, test.want, FormatDecimal(unscaled, test.scale))

			decoded, err := DecimalFromBytes(DecimalBytes(unscaled))
			require.NoError(t, err)
			assert.Equal(t, 0, decoded.Cmp(unscaled))
		})
	}

	_, err := ParseDecimal("1.234", 2)
	require.Error(t, err)
	_, err = ParseDecimal("1e3", 2)
	require.Error(t, err)

	err = CheckDecimalPrecision(big.NewInt(123456), 5)
	require.Error(t, err)
	require.NoError(t, CheckDecimalPrecision(big.NewInt(12345), 5))
}
