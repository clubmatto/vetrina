# Architecture

`db-slice` has two halves. Export reads a referentially consistent closure out of
PostgreSQL, MySQL, or ClickHouse and writes a bundle. Load replays the bundle
into the same engine.

## Packages

| Package   | Responsibility                                                    |
| --------- | ----------------------------------------------------------------- |
| `cli`     | Flags, dispatch, exit codes, and plan printing                    |
| `schema`  | The shared catalog: tables, columns, constraints, and keys        |
| `slice`   | The selection spec and its validation                             |
| `closure` | Resolves the spec into a plan and a load order                    |
| `transfer` | Engine-independent export and load orchestration                 |
| `pg`      | The Postgres source and target                                    |
| `mysql`   | The MySQL source and target                                       |
| `clickhouse` | The ClickHouse source and target                               |
| `bundle`  | Format 2: manifest, Parquet files, logical digests                |
| `bundle/v1` | Format 1: the legacy NDJSON bundle, read-only for new exports   |

`schema`, `slice`, and `closure` do not import an engine package. `transfer`
holds the planning, key-table bookkeeping, manifest writing, and load loop;
the engine packages implement its `Driver` and `LoadDriver` interfaces. That
keeps the closure and transport logic independent of one engine's SQL.

## From spec to plan

- Roots are the `--table` specs. A predicate cuts each root.
- Children follow only from roots, `--children` levels deep (default 1). A
  parent does not pull in its own children.
- Parents are followed upward from every included table until the graph closes.
  A parent needed by an included row is always included, unless `--no-parents`
  is set.
- `--reference` tables are copied whole and are not traversed from. Their
  parents must also be reference tables, because a partial parent could not
  satisfy their foreign keys.
- `--exclude-table` is a hard boundary. Needing an excluded table as a parent
  is an error.
- Duplicate roots, a table that is both a root and a reference or excluded
  table, and a table in both lists are errors.

## Load order

The plan orders tables parents before children with a topological sort. A
foreign key cycle cannot be ordered, so its tables are reported in
`Plan.Cycles` and appended as a group. The loader adds foreign keys after every
row is inserted, so a cycle does not block the load.

## Export

- The catalog is read through the shared `schema` reader once, before any rows.
- PostgreSQL and MySQL read each table in a `REPEATABLE READ` transaction,
  paged 1000 rows at a time. PostgreSQL pages by primary key, or `ctid` when a
  table has none. MySQL pages by primary key or a non-null unique key; a table
  that feeds a key table needs one, while other tables can stream.
- ClickHouse has no foreign keys and no transactions. Each table is one
  streaming query.
- Sampling is pushed to the source: `setseed` plus `random()` on PostgreSQL,
  `RAND(seed)` on MySQL, and `rand(seed)` on ClickHouse.
- Tables are not read against one snapshot. A long export can see one table at
  an earlier moment than another. Foreign keys still hold because children are
  selected from parents already read.
- The manifest is written first with `status: incomplete`. Each Parquet table
  is written and its row count, compressed size, and logical digest are
  checkpointed into the manifest. The manifest is marked `complete` only after
  the last table.
- Export refuses a directory that already has a manifest, so a bundle is never
  overwritten.

## Bundle

`manifest.json` carries the format version, slice id, creation time, status,
source engine, sampling seed, the spec, and for each table its schema and name,
role, depth, file, columns, constraints, row count, compressed byte count, and
logical digest. A table may also carry the source's DDL options, which a
same-engine load appends to `CREATE TABLE`. The manifest is authoritative for
schema, table order, and column order.

`data/NNN-schema.table.parquet` holds one table's typed rows, compressed with
zstd. A column has a portable canonical type, and its source type and source
extras are kept for a same-engine replay. The full specification is in
[Bundle format 2](bundle-format.md).

Format 1, the NDJSON bundle, is still readable through `bundle/v1`. This build
writes format 2 only.

## Load

- PostgreSQL loads in one transaction: create schemas and tables, stream the
  rows through one COPY per table, add non-foreign constraints, add foreign
  keys, advance identity sequences.
- MySQL DDL commits implicitly; non-foreign constraints are part of
  `CREATE TABLE`, foreign keys are added after the rows, and auto-increment
  counters advance with the inserted values. A failed MySQL load can leave
  partial objects.
- ClickHouse has no transactions and no constraints; a failed load can leave
  partial objects.
- It refuses a target that already holds any of the bundle's tables. That is a
  refusal, not a failure.
- It recreates columns with their source types, defaults, identity and
  generated expressions, table options, and the constraints the engine has. It
  does not recreate indexes beyond those constraints, triggers, views,
  standalone sequences, extensions, or custom types.
- A format 2 load verifies each Parquet file against the manifest: schema, row
  count, size, page CRCs, and the logical digest.
- PostgreSQL streams each table through `transfer.BulkLoader` and COPY; MySQL
  and ClickHouse insert in batches that stay under the protocol's 30,000
  parameter limit.
- A free loader refuses a bundle whose source engine differs from its target
  engine. `transfer.LoadOptions.AllowCrossEngine` is the seam the Pro layer
  uses.

Exit codes are in the [README](../README.md#exit-codes).
