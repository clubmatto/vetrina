package integration_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/bundle"
	v1 "matto.club/vetrina/db-slice/bundle/v1"
)

func TestPortableTypesRoundTrip(t *testing.T) {
	ctx := context.Background()

	sourceDSN := startPostgres(t, ctx)
	seedAllTypes(t, ctx, sourceDSN)
	targetDSN := startPostgres(t, ctx)

	dir := t.TempDir()

	out, code := runBinary(t, "export",
		"--source", sourceDSN,
		"--table", "everything",
		"--out", dir,
	)
	require.Equal(t, 0, code, out)

	b, err := bundle.Open(dir)
	require.NoError(t, err)
	require.Len(t, b.Manifest.Tables, 1)

	table := b.Manifest.Tables[0]
	assert.Equal(t, "public.everything", table.Key())

	columns := make(map[string]bundle.Column, len(table.Columns))
	for _, column := range table.Columns {
		columns[column.Name] = column
	}

	assert.Equal(t, bundle.CanonicalInt, columns["id"].Canonical)
	assert.Equal(t, "always", columns["id"].Identity)
	assert.Equal(t, bundle.CanonicalBool, columns["active"].Canonical)
	assert.Equal(t, bundle.CanonicalFloat, columns["ratio"].Canonical)
	assert.Equal(t, bundle.CanonicalDecimal, columns["amount"].Canonical)
	assert.Equal(t, 10, columns["amount"].Precision)
	assert.Equal(t, 2, columns["amount"].Scale)
	assert.Equal(t, bundle.CanonicalBytes, columns["payload"].Canonical)
	assert.Equal(t, bundle.CanonicalDate, columns["born"].Canonical)
	assert.Equal(t, bundle.CanonicalTime, columns["at"].Canonical)
	assert.Equal(t, bundle.CanonicalTimestamp, columns["logged"].Canonical)
	assert.Equal(t, bundle.CanonicalTimestampTZ, columns["logged_tz"].Canonical)
	assert.Equal(t, bundle.CanonicalUUID, columns["ident"].Canonical)
	assert.Empty(t, columns["raw"].Canonical, "jsonb is source-native only")
	assert.Equal(t, "stored", columns["computed"].Generation)
	assert.Equal(t, "upper(name)", columns["computed"].Generated)

	out, code = runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 0, code, out)

	query := `SELECT concat_ws('|',
		id::text, coalesce(name, '<null>'), active::text, ratio::text,
		coalesce(amount::text, '<null>'), big_amount::text,
		coalesce(encode(payload, 'hex'), '<null>'), born::text, at::text,
		coalesce(logged::text, '<null>'),
		coalesce(extract(epoch from logged_tz)::text, '<null>'),
		coalesce(ident::text, '<null>'), coalesce(raw::text, '<null>'),
		coalesce(computed, '<null>'))
		FROM everything ORDER BY id`

	assertSameRows(t, ctx, sourceDSN, targetDSN, "everything", query)

	target := openDB(t, targetDSN)

	var id int64
	require.NoError(t, target.QueryRowContext(ctx,
		`INSERT INTO everything (name, active, ratio, big_amount, born, at)
		 VALUES ('Beta', true, 1, 1, '2020-01-01', '00:00:00') RETURNING id`).Scan(&id))
	assert.Equal(t, int64(3), id, "the identity sequence must continue after the loaded rows")
}

func seedAllTypes(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db := openDB(t, dsn)

	statements := []string{
		`CREATE TABLE everything (
			id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			name text,
			active boolean NOT NULL,
			ratio double precision NOT NULL,
			amount numeric(10, 2),
			big_amount numeric(38, 6) NOT NULL,
			payload bytea,
			born date NOT NULL,
			at time without time zone NOT NULL,
			logged timestamp without time zone,
			logged_tz timestamp with time zone,
			ident uuid,
			raw jsonb,
			computed text GENERATED ALWAYS AS (upper(name)) STORED
		)`,
		`INSERT INTO everything (name, active, ratio, amount, big_amount, payload, born, at, logged, logged_tz, ident, raw)
		 VALUES
		 ('Alpha', true, 1.5, 12.34, 12345678901234567890123456789012.123456,
		  '\x00ff'::bytea, '2020-02-29', '12:34:56.789',
		  '2020-02-29 12:34:56.789123', '2020-02-29 12:34:56.789123+05',
		  '01234567-89ab-cdef-fedc-ba9876543210', '{"b": 2, "a": 1}'::jsonb),
		 (NULL, false, -0.0, NULL, -1.000001, NULL, '1969-12-31', '00:00:00',
		  NULL::timestamp without time zone, NULL::timestamp with time zone,
		  NULL::uuid, NULL::jsonb)`,
	}

	for _, statement := range statements {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err, "exec: %s", statement)
	}
}

func TestFormatOneBundleStillLoads(t *testing.T) {
	ctx := context.Background()
	targetDSN := startPostgres(t, ctx)

	dir := t.TempDir()

	manifest := v1.Manifest{
		SliceID: "legacy-slice",
		Engine:  "postgres",
		Tables: []v1.Table{
			{
				Name: "public.legacy",
				Role: "root",
				File: v1.FileName(0, "public.legacy"),
				Columns: []v1.Column{
					{Name: "id", Type: "bigint"},
					{Name: "name", Type: "text", Nullable: true},
				},
				Constraints: []v1.Constraint{
					{
						Name:       "legacy_pkey",
						Type:       "p",
						Definition: "PRIMARY KEY (id)",
						Columns:    []string{"id"},
					},
				},
			},
		},
	}

	writer, err := v1.Create(dir, manifest)
	require.NoError(t, err)

	table, err := writer.TableWriter(0)
	require.NoError(t, err)

	require.NoError(t, table.WriteLine([]byte(`{"id":"1","name":"alpha"}`)))
	require.NoError(t, table.WriteLine([]byte(`{"id":"2","name":null}`)))

	rows, bytes, checksum, err := table.Close()
	require.NoError(t, err)
	require.NoError(t, writer.CompleteTable(0, rows, bytes, checksum))
	require.NoError(t, writer.Finish())

	out, code := runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 0, code, out)

	target := openDB(t, targetDSN)

	assert.Equal(t, []string{"1|alpha", "2|<null>"}, queryRows(t, ctx, target,
		`SELECT concat_ws('|', id::text, coalesce(name, '<null>')) FROM legacy ORDER BY id`))
}
