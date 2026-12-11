# DB Slice

Move part of a database somewhere else.

`db-slice` takes a filtered, referentially consistent slice of a database and
loads it into another one. You name the tables and the predicates that cut them;
the tool follows foreign keys so the slice does not arrive broken.

The artifact is a bundle directory: a manifest describing the schema and the
rows, and one NDJSON file per table.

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
    000-public.plans.ndjson
    001-public.orders.ndjson
    ...
```

The manifest records the slice id, the source engine, the seed used for
sampling, the selection it was cut with, and for every table its role, depth,
columns, constraints, row count, byte count and SHA-256 checksum. Each NDJSON
line is one row: column name to string, or `null`. Values are the engine's own
text rendering, so a same-engine load can parse them back into the column type.

The manifest is written before any row. A bundle that did not finish stays
marked `incomplete`, and `load` refuses it. Export never overwrites a bundle:
delete an incomplete directory before running the export again.

## What a load does

`load` runs in one transaction. It creates the schemas and tables, inserts the
rows, adds the constraints, and advances identity sequences past the loaded
values. It refuses a target that already holds any of the bundle's tables.

It recreates tables with their columns, types, `NOT NULL`, defaults, identity
columns, and their primary, unique, check and foreign key constraints. It does
not recreate indexes, triggers, views, standalone sequences, extensions, or
custom types; the target needs those to exist already. Partitioned tables are
refused at export.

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
| Export |     3.81 s | 1,000,991 | 227.7 MiB |
| Load   |    19.60 s | 1,000,991 |           |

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
