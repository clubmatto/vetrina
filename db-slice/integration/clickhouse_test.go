package integration_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	testch "github.com/testcontainers/testcontainers-go/modules/clickhouse"
	"github.com/testcontainers/testcontainers-go/wait"

	"matto.club/vetrina/db-slice/bundle"
)

func startClickHouse(t *testing.T, ctx context.Context) string {
	t.Helper()

	container, err := testch.Run(ctx, "clickhouse/clickhouse-server:26.3.77.6-alpine",
		testch.WithUsername("default"),
		testch.WithPassword("secret"),
		testch.WithDatabase("dbslice"),
		testcontainers.WithWaitStrategy(
			wait.NewHTTPStrategy("/").WithPort("8123/tcp").
				WithStatusCodeMatcher(func(status int) bool { return status == 200 }).
				WithStartupTimeout(2*time.Minute)),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	dsn, err := container.ConnectionString(ctx)
	require.NoError(t, err)

	db, err := sql.Open("clickhouse", dsn)
	require.NoError(t, err)
	require.NoError(t, db.PingContext(ctx))
	_ = db.Close()

	return dsn
}

func openClickHouseDB(t *testing.T, ctx context.Context, dsn string) *sql.DB {
	t.Helper()

	db, err := sql.Open("clickhouse", dsn)
	require.NoError(t, err)
	require.NoError(t, db.PingContext(ctx))
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestClickHouseExportAndLoad(t *testing.T) {
	ctx := context.Background()

	sourceDSN := startClickHouse(t, ctx)
	seedClickHouse(t, ctx, sourceDSN)
	targetDSN := startClickHouse(t, ctx)

	dir := filepath.Join(t.TempDir(), "slice")

	out, code := runBinary(t, "export",
		"--source", sourceDSN,
		"--table", "orders:id > 0",
		"--table", "notes",
		"--reference", "plans",
		"--out", dir,
	)
	require.Equal(t, 0, code, out)

	b, err := bundle.Open(dir)
	require.NoError(t, err)
	assert.Equal(t, "clickhouse", b.Manifest.SourceEngine)
	require.Len(t, b.Manifest.Tables, 3)

	orders := clickhouseTable(b.Manifest.Tables, "dbslice.orders")
	require.NotNil(t, orders)
	assert.Contains(t, orders.Options, "ENGINE = MergeTree")
	assert.Contains(t, orders.Options, "PARTITION BY")
	assert.Contains(t, orders.Options, "SETTINGS")
	assert.Equal(t, int64(2), orders.Rows)

	out, code = runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 0, code, out)

	source := openClickHouseDB(t, ctx, sourceDSN)
	target := openClickHouseDB(t, ctx, targetDSN)

	query := `SELECT concat(
		toString(id), '|', toString(user_id), '|', toString(total), '|',
		toString(created_at), '|', toString(created_rome), '|', toString(born), '|',
		toString(ratio), '|', toString(active), '|', toString(ident), '|',
		payload, '|', toString(tags), '|', ifNull(note, '<null>'), '|',
		computed, '|', defaulted)
		FROM orders ORDER BY id`
	assert.Equal(t, clickhouseQueryRows(t, ctx, source, query),
		clickhouseQueryRows(t, ctx, target, query))

	notes := `SELECT concat(body, '|', ifNull(toString(tag), '<null>')) FROM notes ORDER BY body`
	assert.Equal(t, clickhouseQueryRows(t, ctx, source, notes),
		clickhouseQueryRows(t, ctx, target, notes))

	var create string
	require.NoError(t, target.QueryRowContext(ctx, `
		SELECT create_table_query FROM system.tables
		WHERE database = 'dbslice' AND name = 'orders'`).Scan(&create))
	assert.Contains(t, create, "PARTITION BY toYYYYMM(born)")
	assert.Contains(t, create, "ORDER BY id")
	assert.Contains(t, create, "SETTINGS index_granularity = 8192")

	// The default and materialized expressions survive.
	_, err = target.ExecContext(ctx, `
		INSERT INTO orders (id, user_id, total, created_at, created_rome, born,
			ratio, active, ident, payload, tags, note)
		VALUES (12, 1, 5,
			toDateTime64('2022-01-01 00:00:00', 6, 'UTC'),
			toDateTime64('2022-01-01 01:00:00', 6, 'Europe/Rome'),
			'2022-01-01', 2, true,
			'00000000-0000-0000-0000-000000000001', 'new', [], NULL)`)
	require.NoError(t, err)

	rows := clickhouseQueryRows(t, ctx, target,
		`SELECT concat(defaulted, '|', computed) FROM orders WHERE id = 12`)
	assert.Equal(t, []string{"x|NEW"}, rows)

	out, code = runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "target already has table")
}

func seedClickHouse(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db := openClickHouseDB(t, ctx, dsn)

	statements := []string{
		`CREATE TABLE plans (id UInt64, name String) ENGINE = MergeTree ORDER BY id`,
		`CREATE TABLE orders (
			id UInt64,
			user_id UInt64,
			total Decimal(10, 2),
			created_at DateTime64(6, 'UTC'),
			created_rome DateTime64(6, 'Europe/Rome'),
			born Date,
			ratio Float64,
			active Bool,
			ident UUID,
			payload String,
			tags Array(String),
			note Nullable(String),
			computed String MATERIALIZED upper(payload),
			defaulted String DEFAULT 'x'
		) ENGINE = MergeTree
		PARTITION BY toYYYYMM(born)
		ORDER BY id
		SETTINGS index_granularity = 8192`,
		`CREATE TABLE notes (
			body String,
			tag Nullable(UInt8)
		) ENGINE = MergeTree ORDER BY tuple()`,
		`INSERT INTO plans (id, name) VALUES (1, 'basic'), (2, 'pro')`,
		`INSERT INTO orders (id, user_id, total, created_at, created_rome, born,
			ratio, active, ident, payload, tags, note)
		 VALUES
		 (10, 1, 42.00,
		  toDateTime64('2020-02-29 12:34:56.789123', 6, 'UTC'),
		  toDateTime64('2020-02-29 13:34:56.789123', 6, 'Europe/Rome'),
		  '2020-02-29', 1.5, true,
		  '01234567-89ab-cdef-fedc-ba9876543210', 'hello', ['a', 'b'], NULL),
		 (11, 2, 10.00,
		  toDateTime64('2021-01-01 00:00:00', 6, 'UTC'),
		  toDateTime64('2021-01-01 01:00:00', 6, 'Europe/Rome'),
		  '2021-01-01', nan, false,
		  '00000000-0000-0000-0000-000000000002', '', [], 'a note')`,
		`INSERT INTO notes (body, tag) VALUES ('one', 1), ('two', NULL), ('three', 3)`,
	}

	for _, statement := range statements {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err, "exec: %s", statement)
	}
}

func clickhouseTable(tables []bundle.Table, key string) *bundle.Table {
	for i := range tables {
		if tables[i].Key() == key {
			return &tables[i]
		}
	}

	return nil
}

func clickhouseQueryRows(t *testing.T, ctx context.Context, db *sql.DB, query string) []string {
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
