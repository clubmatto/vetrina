# Schema

A neutral, read-only model of a database schema, with readers for PostgreSQL,
MySQL, ClickHouse, and SQLite.

`schema` carries facts: the engine's native type rendering, defaults, identity
and generation modes, constraints, tuple foreign keys, indexes, and table
kinds. Products project the facts they need. Generation policy, cross-engine
mapping, comparison, and slice closure stay in the products.

## Packages

- `schema`: the model and catalog.
- `schema/postgres`, `schema/mysql`, `schema/clickhouse`, `schema/sqlite`: readers
  over an open `*sql.DB`.
- `schema/dialect`: identifier and literal quoting shared by readers and SQL
  builders.

The caller owns the driver and the connection. The readers do not import a
driver.

## Usage

```go
db, err := sql.Open("postgres", dsn)
// handle err

catalog, err := postgres.Load(ctx, db)
// handle err

table, err := postgres.LoadTable(ctx, db, "", "orders")
```

`Load` reads every table in the named schemas, or every non-system schema when
none are named. `LoadTable` reads one table; an empty schema means the
connection's current schema.

## Development

```bash
make unit
make lint
make ci
```

## License

MIT. See [LICENSE](LICENSE).
