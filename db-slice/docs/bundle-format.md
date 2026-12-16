# Bundle format 2

A bundle is a directory holding `manifest.json` and one Parquet file per table
under `data/`. The manifest is authoritative: it names the tables, their order,
their columns, the column order, and the canonical type of every column. Parquet
stores the rows.

```
slice/
  manifest.json
  data/
    000-public.plans.parquet
    001-public.orders.parquet
```

Format 1, the NDJSON bundle, is still readable for bundles exported before
format 2. This build writes format 2 only.

## Why Parquet

Parquet is the format choice because it is the only mature columnar format with
a maintained Go implementation. The alternatives were evaluated from their
current sources:

| Format | Status | Why not |
| --- | --- | --- |
| Apache Parquet | `github.com/parquet-go/parquet-go` v0.33.1, Apache-2.0, actively developed | Chosen: standard columnar storage, zstd, dictionary and delta encodings, page CRCs, row groups, and a wide reading ecosystem |
| Apache Arrow IPC | official Go implementation, stable | An in-memory and interprocess layout, not a storage format; poorer fit for an immutable bundle |
| Apache ORC | strong format, Java and C++ implementations | The Go writer is an old pseudo-version and its own README does not recommend it for writes |
| Lance | stable format, strong random access | No Go SDK |
| Vortex | LF AI project, stable format, strong compression claims | No Go SDK; Rust, Python, and Java only |
| Avro | mature | Row-oriented, so it does not get columnar compression |
| NDJSON plus zstd | trivial to implement | Row-oriented, repeats every column name, and leaves typed values as text |

Iceberg and Delta are table formats layered over Parquet for a changing table,
not a format for one immutable bundle.

## Manifest

`manifest.json` carries:

- `format`: `2`.
- `slice_id`, `created_at`, `status`: the slice identity and whether the export
  finished. The status is `incomplete` until the last table is written.
- `source_engine`, `seed`, and the selection `spec` the bundle was cut with.
- `tables`, in load order. A table has separate `schema` and `name` fields,
  `role`, `depth`, its Parquet `file`, its `columns`, its `constraints`, its
  `options`, its `rows`, its compressed `bytes`, and its `digest`.

`options` is the source engine's table-level DDL suffix, kept for a same-engine
load. MySQL puts its engine, charset, and collation there; ClickHouse puts its
engine, partition, order, and settings there. A cross-engine load ignores it.

A column records:

- `name` and `canonical`: the portable type described below.
- `source_type`: the source engine's type, kept for same-engine replay and for
  decisions that need its width.
- `nullable`, plus `unsigned`, `precision`, and `scale` where they apply.
- `identity`, `serial`, `default`, `generated`, and `generation`: the source's
  column facts. A same-engine load replays them. A cross-engine load uses only
  the canonical columns and ignores these extras.

An empty `canonical` means the column is source-native only: its Parquet values
are the source engine's text rendering as bytes. A cross-engine load must refuse
a table that has such a column. A same-engine load replays it.

A constraint records its `name`, full `kind` (`primary`, `unique`, `check`,
`foreign`, or `exclude`), its `columns`, its parent `parent_schema`,
`parent_table`, and `parent_columns` for a foreign key, its `on_delete` and
`on_update` actions, and optionally the source's SQL `definition`. The definition
is used for a same-engine load, so checks and other source details replay
exactly. A cross-engine load rebuilds the structural keys from the structured
fields.

Generated columns are part of the table's row data in the Parquet file. The
manifest also records the generation expression and mode. A same-engine load
recreates the generated column and skips inserting its values. A cross-engine
load can materialize the values as an ordinary column.

## Canonical types

The canonical types describe values, not engine storage.

| Canonical | Value contract | Parquet physical type | Encoding |
| --- | --- | --- | --- |
| `bool` | Go `bool` | `BOOLEAN` | plain |
| `int` | Go `int64`, or `uint64` when `unsigned` | `INT64`, or `UINT64` | `DELTA_BINARY_PACKED` |
| `float` | Go `float64`, IEEE bits preserved including NaN and infinities | `DOUBLE` | `BYTE_STREAM_SPLIT` |
| `decimal` | normalized decimal string at the declared `scale`; unscaled integer fits `precision` | `DECIMAL`: `INT32` at precision 9 or less, `INT64` at 18 or less, otherwise `BYTE_ARRAY` | `RLE_DICTIONARY` |
| `text` | Go `string` (UTF-8) | `STRING` | `RLE_DICTIONARY` |
| `bytes` | Go `[]byte` | `BYTE_ARRAY` | `RLE_DICTIONARY` |
| `date` | Go `int32`: days since 1970-01-01 | `DATE` | `DELTA_BINARY_PACKED` |
| `time` | Go `int64`: microseconds since midnight | `TIME(MICROS, local)` | `DELTA_BINARY_PACKED` |
| `timestamp` | Go `int64`: microseconds since 1970-01-01 in local wall time | `TIMESTAMP(MICROS, local)` | `DELTA_BINARY_PACKED` |
| `timestamptz` | Go `int64`: microseconds since the Unix epoch in UTC | `TIMESTAMP(MICROS, UTC)` | `DELTA_BINARY_PACKED` |
| `uuid` | Go `[16]byte` | `UUID`, fixed 16 bytes | `RLE_DICTIONARY` |
| empty | Go `[]byte`: the source's text rendering | `BYTE_ARRAY` | `RLE_DICTIONARY` |

A nullable column is an optional Parquet field; a non-null column is required.

Parquet sorts a schema's fields by name, and this format's schema uses that
order. The manifest's column order is authoritative, and the reader and writer
translate between the two orders.

## Compression and encoding

Each table is written with:

- zstd at `SpeedBetterCompression`.
- At most 1,000,000 rows per row group.
- A dictionary page of at most 64 MiB.

The encodings in the table above are chosen per type: dictionary encoding for
repeated values, delta encoding for ordered numbers, and byte-stream split for
floats. A column whose values do not suit its encoding falls back the way
Parquet readers require.

`time` is microseconds for an engine whose TIME is a time of day. MySQL also
allows negative TIME values and hours beyond a day; those are carried as signed
microseconds and should be refused by a target that can only represent a time
of day.

## Source engine mappings

The canonical set is the same from every engine, but what an engine can map is
not. Anything an engine cannot map stays in the source-native form described
above.

| Engine | Canonical types | Source-native (opaque) | Refused |
| --- | --- | --- | --- |
| PostgreSQL | integers, booleans, floats, bounded numeric, text, bytea, date, time, timestamp, timestamptz, uuid | arrays, json/jsonb, enums, domains, unbounded numeric, other types | none |
| MySQL | integers, `tinyint(1)` booleans, floats, decimal, text, binary, date, time, datetime, timestamp | json, enum, set, year, bit | spatial types and unknown types |
| ClickHouse | booleans, 8-64 bit integers, floats, Decimal up to 38 digits, String, Date/Date32, DateTime/DateTime64 up to microseconds, UUID | arrays, tuples, enums, FixedString, IP addresses, 128/256 bit integers, Decimal256, DateTime64 with more than microsecond precision | Map, JSON, Dynamic, Variant, aggregate-state types, unknown types |

## Integrity

The manifest is written before any row and is rewritten as each table finishes.
An interrupted export stays marked `incomplete` and is refused by a load. A
finished export marks the bundle `complete` only after every table has a digest.

Each table has a SHA-256 `digest` over the portable schema and the logical
values, not over the Parquet bytes. A reader that decodes the same rows gets the
same digest regardless of the Parquet library, compression, or encoding. The
digest covers the table's schema and name, each column's name, canonical type,
source type, nullability, unsigned flag, precision, and scale, and every row in
manifest column order. A row is a null marker or a non-null marker followed by
the length-prefixed canonical value bytes.

A load also checks:

- the Parquet schema against the manifest, so a manifest that does not describe
  the file is refused;
- the row count from the Parquet metadata against the manifest;
- the file size against the manifest;
- the logical digest, row by row, at the end of the table;
- Parquet page CRCs, which the writer emits and the reader verifies.

The writer counts only the Parquet bytes in `bytes`. A missing or altered file
is a failure, never a partial load.

## Loading

A same-engine load uses the source type and source extras. It creates schemas
and tables, loads rows (PostgreSQL streams each table through COPY; the other
engines insert in batches), adds primary, unique, check, and foreign key
constraints in two passes, and advances identity sequences. Generated columns
are recreated and not inserted. Identity columns marked `always` are reinserted
with their bundle values.

The engines differ in how much of that is transactional. PostgreSQL does it in
one transaction. MySQL DDL commits implicitly, so its non-foreign constraints
are part of `CREATE TABLE`, foreign keys are added after the rows, and a failed
load can leave partial objects. ClickHouse has no transactions and no
constraints; its table options recreate the engine, partition, order, and
settings, and a failed load can leave partial objects.

A cross-engine load is a target-side mapping over the canonical columns. It
refuses a table with an empty canonical type and omits defaults, checks, and
indexes in its first release.

## Relationship to format 1

Format 1 is the original bundle: `manifest.json` with `format: 1` and one NDJSON
file per table. Values are the source engine's text rendering, one JSON object
per row, and each table has a SHA-256 checksum over its lines. The load path
detects the format from the manifest and keeps format 1 readable through the
`bundle/v1` package. New exports are always format 2.
