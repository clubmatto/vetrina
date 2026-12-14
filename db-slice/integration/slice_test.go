package integration_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/bundle"
)

func TestExportAndLoadRoundTrip(t *testing.T) {
	ctx := context.Background()

	sourceDSN := startPostgres(t, ctx)
	seed(t, ctx, sourceDSN)

	targetDSN := startPostgres(t, ctx)

	dir := "tmp-slice"
	require.NoError(t, os.RemoveAll(dir))
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	out, code := runBinary(t,
		"export",
		"--source", sourceDSN,
		"--table", "orders:total > 0",
		"--table", "notes",
		"--children", "1",
		"--reference", "plans",
		"--exclude-table", "events",
		"--out", dir,
	)
	require.Equal(t, 0, code, out)
	assertGolden(t, "export.golden", out)

	b, err := bundle.Open(dir)
	require.NoError(t, err)
	assert.Equal(t, bundle.StatusComplete, b.Manifest.Status)
	require.Len(t, b.Manifest.Tables, 5)
	assert.Equal(t, int64(3), tableRows(b.Manifest.Tables, "public.order_items"))
	assert.Equal(t, int64(1200), tableRows(b.Manifest.Tables, "public.notes"))

	out, code = runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 0, code, out)
	assertGolden(t, "load.golden", out)

	assertCounts(t, ctx, targetDSN)
	assertDataMatches(t, ctx, sourceDSN, targetDSN)
	assertSchema(t, ctx, targetDSN)
	assertSequence(t, ctx, targetDSN)
	assertForeignKeysEnforced(t, ctx, targetDSN)

	out, code = runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "target already has table")
}

func TestLoadRefusesAMissingBundle(t *testing.T) {
	ctx := context.Background()
	targetDSN := startPostgres(t, ctx)

	out, code := runBinary(t, "load", "--target", targetDSN, "--from", "does-not-exist")

	require.Equal(t, 2, code, out)
	assert.Contains(t, out, "read manifest")
}

func tableRows(tables []bundle.Table, name string) int64 {
	for _, table := range tables {
		if table.Key() == name {
			return table.Rows
		}
	}

	return -1
}

func assertCounts(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db := openDB(t, dsn)

	counts := map[string]int{
		"plans":       2,
		"users":       2,
		"orders":      3,
		"order_items": 3,
		"notes":       1200,
	}

	for table, want := range counts {
		var got int

		require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&got))
		assert.Equal(t, want, got, "row count of %s", table)
	}

	var events sql.NullString
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass('public.events')::text").Scan(&events))
	assert.False(t, events.Valid, "the excluded table must not exist on the target")
}

func assertDataMatches(t *testing.T, ctx context.Context, sourceDSN, targetDSN string) {
	t.Helper()

	assertSameRows(t, ctx, sourceDSN, targetDSN, "notes",
		`SELECT md5(string_agg(body, ',' ORDER BY body)) FROM notes`)

	query := `SELECT concat_ws('|', id::text, user_id::text, total::text)
		FROM orders WHERE total > 0 ORDER BY id`

	source := openDB(t, sourceDSN)
	target := openDB(t, targetDSN)

	assert.Equal(t, queryRows(t, ctx, source, query), queryRows(t, ctx, target, query))
}

func assertSchema(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db := openDB(t, dsn)

	var dataType string
	var precision, scale sql.NullInt64

	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT data_type, numeric_precision, numeric_scale
		FROM information_schema.columns
		WHERE table_name = 'orders' AND column_name = 'total'`).
		Scan(&dataType, &precision, &scale))

	assert.Equal(t, "numeric", dataType)
	assert.Equal(t, int64(10), precision.Int64)
	assert.Equal(t, int64(2), scale.Int64)

	var constraints int
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_constraint
		WHERE conname IN ('orders_pkey', 'orders_user_id_fkey', 'users_email_key')`).
		Scan(&constraints))

	assert.Equal(t, 3, constraints)
}

func assertSequence(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db := openDB(t, dsn)

	var id int64
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO users (email) VALUES ('c@example.com') RETURNING id`).Scan(&id))

	assert.Equal(t, int64(3), id, "the identity sequence must continue after the loaded rows")
}

func assertForeignKeysEnforced(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db := openDB(t, dsn)

	_, err := db.ExecContext(ctx,
		`INSERT INTO orders (id, user_id, total) VALUES (98, 77, 1)`)
	assert.Error(t, err, "a dangling parent must be refused")
}

func openDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()

	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func queryRows(t *testing.T, ctx context.Context, db *sql.DB, query string) []string {
	t.Helper()

	rows, err := db.QueryContext(ctx, query)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	var out []string

	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		out = append(out, line)
	}
	require.NoError(t, rows.Err())

	return out
}

func assertSameRows(t *testing.T, ctx context.Context, sourceDSN, targetDSN, name, query string) {
	t.Helper()

	source := openDB(t, sourceDSN)
	target := openDB(t, targetDSN)

	assert.Equal(t, queryRows(t, ctx, source, query), queryRows(t, ctx, target, query), name)
}
