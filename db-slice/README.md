# DB Slice

Move part of a database somewhere else.

`db-slice` takes a filtered, referentially consistent slice of a database and
loads it into another one. You name the tables and the predicates that cut them;
the tool follows foreign keys so the slice does not arrive broken.

The artifact is a bundle directory: a portable manifest describing the schema
and the rows, and one Parquet file per table, compressed with zstd.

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
columns, constraints, row count, compressed size and logical digest. Each
column records a portable canonical type plus the source type and source extras
needed for a same-engine replay.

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

`load` runs in one transaction. It creates the schemas and tables, inserts the
rows, adds the constraints, and advances identity sequences past the loaded
values. It refuses a target that already holds any of the bundle's tables.

It recreates tables with their columns, source types, `NOT NULL`, defaults,
identity and generated columns, and their primary, unique, check and foreign
key constraints. It does not recreate indexes, triggers, views, standalone
sequences, extensions, or custom types; the target needs those to exist
already. Partitioned tables are refused at export.

On load, each Parquet file is checked against the manifest: schema, row count,
size, page CRCs, and the logical digest. A bundle cannot load partially.

## Exit codes

| Code | Meaning |
| ---- | ------- |
| 0 | The command did what was asked |
| 1 | The tool refused, for example because the target already holds a table |
| 2 | The command could not complete |

A refusal is separate from a failure, so a script can tell "this was declined"
from "this broke".

## Consistency

Each table is read in its own repeatable read transaction, paged by primary key
(or `ctid` when a table has none). Rows are never held in memory beyond a page.
Tables are not read against one snapshot, so a long export can see one table at
an earlier moment than another; the foreign keys still hold because children are
selected from the parents already read.

## Performance

One million rows, through both halves, against a local PostgreSQL 17 container:

| Step   | Wall clock | Rows      | Bundle    |
| ------ | ---------: | --------: | --------: |
| Export |     5.69 s | 1,000,991 | 27.2 MiB |
| Load   |    20.41 s | 1,000,991 |           |

`bench/run.sh` seeds the data, slices one tenant, loads it into an empty
database, and checks that the other tenant stayed behind. The method, the
machine, and what the numbers do not say are in
[bench/README.md](bench/README.md).

## Status

Postgres to Postgres works end to end. MySQL and ClickHouse are next, and the
Pro build crosses engines.

## Development

```bash
make unit          # fast, no Docker
make integration   # a real Postgres in a container, plus the built binary
make test          # both
make bench         # one million rows through export and load (needs Docker)
make lint
make build
make ci
```

See [docs/architecture.md](docs/architecture.md) for the package map and the
export and load internals.

## License

MIT. See [LICENSE](LICENSE).
