package integration_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	testmysql "github.com/testcontainers/testcontainers-go/modules/mysql"

	"matto.club/vetrina/db-slice/bundle"
)

func startMySQL(t *testing.T, ctx context.Context) string {
	t.Helper()

	container, err := testmysql.Run(ctx, "mysql:8",
		testmysql.WithUsername("root"),
		testmysql.WithPassword("secret"),
		testmysql.WithDatabase("dbslice"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	host, err := container.Host(ctx)
	require.NoError(t, err)
	port, err := container.MappedPort(ctx, "3306")
	require.NoError(t, err)

	dsn := fmt.Sprintf("root:secret@tcp(%s:%s)/dbslice?parseTime=true", host, port.Port())
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	require.NoError(t, db.PingContext(ctx))
	_ = db.Close()

	return dsn
}

func openMySQLDB(t *testing.T, ctx context.Context, dsn string) *sql.DB {
	t.Helper()

	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	require.NoError(t, db.PingContext(ctx))
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestMySQLExportAndLoad(t *testing.T) {
	ctx := context.Background()

	sourceDSN := startMySQL(t, ctx)
	seedMySQL(t, ctx, sourceDSN)
	targetDSN := startMySQL(t, ctx)

	dir := filepath.Join(t.TempDir(), "slice")

	out, code := runBinary(t, "export",
		"--source", sourceDSN,
		"--table", "orders:total > 0",
		"--table", "notes",
		"--children", "1",
		"--reference", "plans",
		"--out", dir,
	)
	require.Equal(t, 0, code, out)

	b, err := bundle.Open(dir)
	require.NoError(t, err)
	assert.Equal(t, "mysql", b.Manifest.SourceEngine)
	require.Len(t, b.Manifest.Tables, 5)
	assert.Equal(t, int64(3), mysqlTableRows(b.Manifest.Tables, "dbslice.orders"))
	assert.Equal(t, int64(3), mysqlTableRows(b.Manifest.Tables, "dbslice.order_items"))
	assert.Equal(t, int64(10), mysqlTableRows(b.Manifest.Tables, "dbslice.notes"))

	out, code = runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 0, code, out)

	source := openMySQLDB(t, ctx, sourceDSN)
	target := openMySQLDB(t, ctx, targetDSN)

	query := `SELECT CONCAT_WS('|',
		id, user_id, total, COALESCE(created_at, '<null>'), COALESCE(note, '<null>'),
		COALESCE(HEX(payload), '<null>'), active, status, COALESCE(meta, '<null>'), doubled)
		FROM orders WHERE total > 0 ORDER BY id`
	assert.Equal(t, mysqlQueryRows(t, ctx, source, query), mysqlQueryRows(t, ctx, target, query))

	items := `SELECT CONCAT_WS('|', id, order_id, plan_id) FROM order_items
		WHERE order_id IN (SELECT id FROM orders WHERE total > 0) ORDER BY id`
	assert.Equal(t, mysqlQueryRows(t, ctx, source, items), mysqlQueryRows(t, ctx, target, items))

	assert.Equal(t, []string{"3"}, mysqlQueryRows(t, ctx, target, `SELECT COUNT(*) FROM orders`))
	assert.Equal(t, []string{"3"}, mysqlQueryRows(t, ctx, target, `SELECT COUNT(*) FROM order_items`))

	// The table options survive.
	var tableName, create string
	require.NoError(t, target.QueryRowContext(ctx, "SHOW CREATE TABLE orders").Scan(&tableName, &create))
	assert.Contains(t, create, "ENGINE=InnoDB")
	assert.Contains(t, create, "DEFAULT CHARSET=utf8mb4")

	// The enum default survives.
	_, err = target.ExecContext(ctx,
		`INSERT INTO orders (id, user_id, total) VALUES (13, 1, 5)`)
	require.NoError(t, err)

	var status string
	require.NoError(t, target.QueryRowContext(ctx,
		`SELECT status FROM orders WHERE id = 13`).Scan(&status))
	assert.Equal(t, "new", status)

	// The identity counter continues after the loaded rows.
	_, err = target.ExecContext(ctx,
		`INSERT INTO users (email) VALUES ('c@example.com')`)
	require.NoError(t, err)

	var id int64
	require.NoError(t, target.QueryRowContext(ctx,
		`SELECT id FROM users WHERE email = 'c@example.com'`).Scan(&id))
	assert.Equal(t, int64(3), id)

	// The foreign key still refuses an orphan.
	_, err = target.ExecContext(ctx,
		`INSERT INTO orders (id, user_id, total) VALUES (14, 77, 1)`)
	assert.Error(t, err)

	out, code = runBinary(t, "load", "--target", targetDSN, "--from", dir)
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "target already has table")
}

func seedMySQL(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db := openMySQLDB(t, ctx, dsn)

	statements := []string{
		`CREATE TABLE plans (
			id BIGINT PRIMARY KEY,
			name VARCHAR(50) NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE users (
			id BIGINT NOT NULL AUTO_INCREMENT,
			email VARCHAR(100) NOT NULL,
			PRIMARY KEY (id),
			UNIQUE KEY users_email_key (email)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE orders (
			id BIGINT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			total DECIMAL(10, 2) NOT NULL,
			created_at DATETIME(6) NULL,
			note TEXT NULL,
			payload VARBINARY(16) NULL,
			active TINYINT(1) NOT NULL DEFAULT 1,
			status ENUM('new', 'paid') NOT NULL DEFAULT 'new',
			meta JSON NULL,
			doubled DECIMAL(12, 2) GENERATED ALWAYS AS (total * 2) STORED,
			CONSTRAINT orders_user_fk FOREIGN KEY (user_id) REFERENCES users (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE order_items (
			id BIGINT PRIMARY KEY,
			order_id BIGINT NOT NULL,
			plan_id BIGINT NOT NULL,
			CONSTRAINT order_items_order_fk FOREIGN KEY (order_id) REFERENCES orders (id),
			CONSTRAINT order_items_plan_fk FOREIGN KEY (plan_id) REFERENCES plans (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE notes (body TEXT NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`INSERT INTO plans (id, name) VALUES (1, 'basic'), (2, 'pro')`,
		`INSERT INTO users (id, email) VALUES (1, 'a@example.com'), (2, 'b@example.com')`,
		`INSERT INTO orders (id, user_id, total, created_at, note, payload, active, status, meta)
		 VALUES
		 (10, 1, 42.00, '2020-02-29 12:34:56.789123', 'first', X'00FF', 1, 'paid', '{"a": 1}'),
		 (12, 1, 7.00, '2021-01-01 00:00:00', '', X'', 1, 'new', '[]')`,
		`INSERT INTO orders (id, user_id, total, active, status) VALUES (11, 2, 10.00, 0, 'new')`,
		`INSERT INTO orders (id, user_id, total, active, status) VALUES (99, 2, 0.00, 0, 'new')`,
		`INSERT INTO order_items (id, order_id, plan_id) VALUES
		 (100, 10, 1), (101, 10, 2), (102, 11, 1), (103, 99, 1)`,
		`INSERT INTO notes (body) VALUES
		 ('note 1'), ('note 2'), ('note 3'), ('note 4'), ('note 5'),
		 ('note 6'), ('note 7'), ('note 8'), ('note 9'), ('note 10')`,
	}

	for _, statement := range statements {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err, "exec: %s", statement)
	}
}

func mysqlTableRows(tables []bundle.Table, key string) int64 {
	for _, table := range tables {
		if table.Key() == key {
			return table.Rows
		}
	}

	return -1
}

func mysqlQueryRows(t *testing.T, ctx context.Context, db *sql.DB, query string) []string {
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
