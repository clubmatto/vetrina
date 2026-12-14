package integration_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/pg"
	"matto.club/vetrina/db-slice/slice"
	dbschema "matto.club/vetrina/schema"
)

// schema is a shop with a parent chain, two levels of children, a reference
// table, a self-reference, a composite foreign key, and a two-table cycle.
var schema = []string{
	`CREATE TABLE plans (id bigint PRIMARY KEY, name text NOT NULL)`,
	`CREATE TABLE users (id bigint PRIMARY KEY, email text NOT NULL UNIQUE)`,
	`CREATE TABLE orders (
		id bigint PRIMARY KEY,
		user_id bigint NOT NULL REFERENCES users (id),
		total numeric(10, 2) NOT NULL
	)`,
	`CREATE TABLE order_items (
		id bigint PRIMARY KEY,
		order_id bigint NOT NULL REFERENCES orders (id),
		plan_id bigint NOT NULL REFERENCES plans (id)
	)`,
	`CREATE TABLE events (
		id bigint PRIMARY KEY,
		order_id bigint REFERENCES orders (id),
		payload jsonb NOT NULL DEFAULT '{}'::jsonb
	)`,
	`CREATE TABLE categories (
		id bigint PRIMARY KEY,
		parent_id bigint REFERENCES categories (id)
	)`,
	`CREATE TABLE accounts (
		tenant_id bigint NOT NULL,
		id bigint NOT NULL,
		PRIMARY KEY (tenant_id, id)
	)`,
	`CREATE TABLE entries (
		id bigint PRIMARY KEY,
		tenant_id bigint NOT NULL,
		account_id bigint NOT NULL,
		FOREIGN KEY (tenant_id, account_id) REFERENCES accounts (tenant_id, id)
	)`,
	`CREATE TABLE fk_a (id bigint PRIMARY KEY, b_id bigint NOT NULL)`,
	`CREATE TABLE fk_b (
		id bigint PRIMARY KEY,
		a_id bigint NOT NULL REFERENCES fk_a (id)
	)`,
	`ALTER TABLE fk_a ADD CONSTRAINT fk_a_b_fkey FOREIGN KEY (b_id) REFERENCES fk_b (id)`,
}

func TestPostgresCatalogResolvesTheClosure(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t, ctx)

	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	for _, statement := range schema {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err, "exec: %s", statement)
	}

	src, err := pg.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = src.Close() })

	cat, err := src.Catalog(ctx)
	require.NoError(t, err)

	assert.Len(t, cat.Tables, 10)
	assert.Equal(t, "public.orders", mustLookup(t, cat, "orders").Key())

	assert.Equal(t, []string{"id", "user_id", "total"}, columnNames(mustLookup(t, cat, "orders")))

	orders := mustLookup(t, cat, "orders")
	assert.Equal(t, "numeric(10,2)", columnType(orders, "total"))
	assert.False(t, columnNullable(orders, "total"))

	events := mustLookup(t, cat, "events")
	assert.Equal(t, []string{"id", "order_id", "payload"}, columnNames(events))
	assert.True(t, columnNullable(events, "order_id"))
	assert.False(t, columnNullable(events, "payload"))
	assert.Equal(t, "jsonb", columnType(events, "payload"))

	parents := cat.Parents("public.order_items")
	require.Len(t, parents, 2)
	assert.ElementsMatch(t,
		[]string{"order_items_order_id_fkey", "order_items_plan_id_fkey"},
		[]string{parents[0].Name, parents[1].Name})

	composite := cat.Parents("public.entries")
	require.Len(t, composite, 1)
	assert.Equal(t, []string{"tenant_id", "account_id"}, composite[0].ChildColumns)
	assert.Equal(t, []string{"tenant_id", "id"}, composite[0].ParentColumns)

	spec := slice.Spec{
		Roots:           []slice.Root{{Table: "orders", Predicate: "total > 0"}},
		Children:        1,
		Parents:         true,
		Sample:          100,
		ReferenceTables: []string{"plans"},
		ExcludeTables:   []string{"events"},
	}

	plan, err := closure.Build(spec, cat)
	require.NoError(t, err)

	assert.Equal(t, []closure.Table{
		{Name: "public.plans", Role: closure.RoleReference},
		{Name: "public.users", Role: closure.RoleParent},
		{Name: "public.orders", Role: closure.RoleRoot},
		{Name: "public.order_items", Role: closure.RoleChild, Depth: 1},
	}, plan.Tables)
	assert.Empty(t, plan.Cycles)
}

func TestPostgresCatalogReportsAForeignKeyCycle(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t, ctx)

	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	for _, statement := range schema[8:] {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err, "exec: %s", statement)
	}

	src, err := pg.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = src.Close() })

	cat, err := src.Catalog(ctx)
	require.NoError(t, err)

	plan, err := closure.Build(slice.Spec{
		Roots:    []slice.Root{{Table: "fk_a"}},
		Children: 0,
		Parents:  true,
		Sample:   100,
	}, cat)
	require.NoError(t, err)

	require.Len(t, plan.Cycles, 1)
	assert.Equal(t, []string{"public.fk_a", "public.fk_b"}, plan.Cycles[0])
}

func startPostgres(t *testing.T, ctx context.Context) string {
	t.Helper()

	container, err := postgres.Run(
		ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("dbslice"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("secret"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second)),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	return dsn
}

func columnNames(table *dbschema.Table) []string {
	names := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		names[i] = column.Name
	}

	return names
}

func columnType(table *dbschema.Table, name string) string {
	for _, column := range table.Columns {
		if column.Name == name {
			return column.Type
		}
	}

	return ""
}

func columnNullable(table *dbschema.Table, name string) bool {
	for _, column := range table.Columns {
		if column.Name == name {
			return column.Nullable
		}
	}

	return false
}

func mustLookup(t *testing.T, cat *dbschema.Catalog, name string) *dbschema.Table {
	t.Helper()

	table, err := cat.Lookup(name)
	require.NoError(t, err)

	return table
}
