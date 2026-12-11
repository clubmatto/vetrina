# Architecture

`db-slice` has two halves. Export reads a referentially consistent closure out of
Postgres and writes a bundle. Load replays the bundle into another Postgres.

## Packages

| Package   | Responsibility                                                    |
| --------- | ----------------------------------------------------------------- |
| `cli`     | Flags, dispatch, exit codes, and plan printing                    |
| `catalog` | Tables, columns, constraints, and foreign keys from introspection |
| `slice`   | The selection spec and its validation                             |
| `closure` | Resolves the spec into a plan and a load order                    |
| `pg`      | The Postgres source and target                                    |
| `bundle`  | The on-disk format: manifest, NDJSON files, checksums             |

`catalog`, `slice`, and `closure` do not import `pg`. The engine-specific code
sits behind the source and target interfaces, which is what keeps the closure
algorithm engine independent.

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

- The catalog is read from `pg_catalog` once, before any rows.
- Each table is read in its own `REPEATABLE READ` read-only transaction, and
  paged 1000 rows at a time by primary key, or by `ctid` when the table has no
  primary key. Memory does not grow with table size.
- Tables are not read against one snapshot. A long export can see one table at
  an earlier moment than another. Foreign keys still hold because children are
  selected from parents already read.
- The manifest is written first with `status: incomplete`. Each table file is
  checksummed with SHA-256 as it is written. The manifest is marked `complete`
  only after the last table.
- Export refuses a directory that already has a manifest, so a bundle is never
  overwritten.

## Bundle

`manifest.json` carries the format version, slice id, creation time, status,
engine, sampling seed, the spec, and for each table its role, depth, file,
columns, constraints, row count, byte count, and SHA-256.

`data/NNN-schema.table.ndjson` holds one JSON object per row. Values are the
engine's own text rendering, or `null`.

## Load

- One transaction: create schemas and tables, insert rows, add non-foreign
  constraints, add foreign keys, advance identity sequences.
- It refuses a target that already holds any of the bundle's tables. That is a
  refusal, not a failure.
- It recreates columns, types, `NOT NULL`, defaults, identity, and primary,
  unique, check, and foreign key constraints. It does not recreate indexes,
  triggers, views, standalone sequences, extensions, or custom types.
- Rows go in batches that stay under the protocol's 30,000 parameter limit.

Exit codes are in the [README](../README.md#exit-codes).
