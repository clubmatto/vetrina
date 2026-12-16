# DB Slice

Move part of a database somewhere else.

`db-slice` takes a filtered, referentially consistent slice of a database and
loads it into another one. You name the tables and the predicates that cut them;
the tool follows foreign keys so the slice does not arrive broken.

The artifact is a bundle directory: a portable manifest describing the schema
and the rows, and one Parquet file per table, compressed with zstd.

## Engines

Free db-slice moves a slice within one engine:

| Engine | Export | Load |
| --- | --- | --- |
| PostgreSQL | yes | yes |
| MySQL | yes | yes |
| ClickHouse | yes | yes |

The source and target must be the same engine. A cross-engine load is refused;
crossing engines is the Pro build's job.

Connection strings are:

- PostgreSQL: `postgres://user:pass@host:5432/db`
- MySQL: `mysql://user:pass@host:3306/db` or the driver form
  `user:pass@tcp(host:3306)/db`
- ClickHouse: `clickhouse://user:pass@host:9000/db`

ClickHouse has no foreign keys, so its closure follows no edges: the slice is
the tables you name, plus reference tables. MySQL follows foreign keys like
PostgreSQL.

## Install

```bash
# Go
go install matto.club/vetrina/db-slice@latest

# Homebrew
brew tap clubmatto/vetrina https://github.com/clubmatto/vetrina
brew install clubmatto/vetrina/db-slice
```

Releases are tagged `db-slice/v*.*.*`. `db-slice version` prints the installed
version.

## Usage

```bash
# Cut a tenant's orders, their customers, their line items, and every plan.
db-slice export \
  --source "$PROD" \
  --table 'orders:tenant_id = 42' \
  --children 1 \
  --reference plans \
  --out ./slice

# Create the target schema and load the slice.
db-slice load --target "$LOCAL" --from ./slice
```

A table spec is `name` or `name:predicate`, where the predicate is SQL that cuts
the table. Repeat `--table` for more roots. Foreign keys are followed: every
parent, and children to `--children` levels. `--dry-run` resolves the plan
against the source and prints every table it would read, with its role and load
order, without reading a row.

`--columns`, `--exclude-columns`, `--sample`, `--reference`, `--exclude-table`,
and `--no-parents` narrow the slice. `--children` defaults to 1, `--sample` to
100, and `--out` to `slice`. Run `db-slice export --help` for the full set.

## The bundle

```
slice/
  manifest.json
  data/
    000-public.plans.parquet
    001-public.orders.parquet
    ...
```

The manifest records the slice id, the source engine, the seed used for
sampling, the selection it was cut with, and for every table its role, depth,
columns, constraints, table options, row count, compressed size and logical
digest. Each column records a portable canonical type plus the source type and
source extras needed for a same-engine replay. Table options are the source's
DDL suffix: MySQL's engine, charset and collation, or ClickHouse's engine,
partition, order and settings.

Parquet files hold one row group or more of typed values. The manifest, not the
Parquet field order, is authoritative for table and column order. The digest is
SHA-256 over the portable values, so it does not depend on the Parquet library,
compression, or encoding. Parquet page CRCs check the physical bytes as well.
The format, the canonical type contract, and the encoding policy are in
[docs/bundle-format.md](docs/bundle-format.md).

The manifest is written before any row. A bundle that did not finish stays
marked `incomplete`, and `load` refuses it. Export never overwrites a bundle:
delete an incomplete directory before running the export again.

Format 1, the earlier NDJSON bundle, is still readable. New exports are always
format 2.

## What a load does

`load` refuses a target that already holds any of the bundle's tables. It
creates the namespaces and tables, loads the rows (PostgreSQL streams each
table through COPY), adds the constraints, and finishes the engine's sequences
or counters.

It recreates tables with their columns, source types, defaults, identities,
generated columns, engine table options, and primary, unique, check and foreign
key constraints where the engine has them. MySQL's non-foreign constraints are
part of `CREATE TABLE`; its foreign keys are added after the rows. ClickHouse
has no constraints. Indexes beyond those constraints, triggers, views,
standalone sequences, extensions, and custom types are not recreated; the
target needs those to exist already. Partitioned tables are refused at export.

PostgreSQL loads in one transaction. MySQL DDL commits implicitly and
ClickHouse has no transactions, so a failed MySQL or ClickHouse load can leave
partial objects and rows on the target.

On load, each Parquet file is checked against the manifest: schema, row count,
size, page CRCs, and the logical digest. A bad bundle stops the load before it
finishes.

## Exit codes

| Code | Meaning |
| ---- | ------- |
| 0 | The command did what was asked |
| 1 | The tool refused, for example because the target already holds a table |
| 2 | The command could not complete |

A refusal is separate from a failure, so a script can tell "this was declined"
from "this broke".

## Consistency

PostgreSQL reads each table in its own repeatable read transaction, paged by
primary key (or `ctid` when a table has none). MySQL reads in a repeatable read
transaction, paged by the primary key or a non-null unique key; a table with
neither is streamed when it does not feed a key table. ClickHouse has no
transactions; each table is one streaming query. Rows are not held in memory
beyond a page or batch.

Tables are not read against one snapshot, so a long export can see one table at
an earlier moment than another; the foreign keys still hold because children
are selected from the parents already read where the engine has them.

## Performance

One million rows, through both halves, against a native local PostgreSQL 17.12:

| Step   | Wall clock | Rows      | Bundle    |
| ------ | ---------: | --------: | --------: |
| Export |     4.52 s | 1,000,991 | 27.2 MiB |
| Load   |     2.38 s | 1,000,991 |           |

`bench/run.sh` seeds the data, slices one tenant, loads it into an empty
database, and checks that the other tenant stayed behind. The method, the
machine, and what the numbers do not say are in
[bench/README.md](bench/README.md).

## Status

Free db-slice moves PostgreSQL, MySQL, and ClickHouse to themselves end to end.
Cross-engine movement is available in DB Slice Pro.

## Development

```bash
make unit          # fast, no Docker
make integration   # Postgres, MySQL, and ClickHouse in containers, plus the binary
make test          # both
make bench         # one million rows through export and load (native or Docker)
make lint
make build
make ci
```

See [docs/architecture.md](docs/architecture.md) for the package map and the
export and load internals.

## License

MIT. See [LICENSE](LICENSE).
