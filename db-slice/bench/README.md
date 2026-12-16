# Benchmark

One million rows through both halves: export a slice to a bundle, then load the
bundle into an empty database.

`run.sh` starts a throwaway Postgres, seeds two tenants (1,000,000 events for
the big one, 10,000 for the small one), slices the big tenant with its parents
and children, and times `db-slice export` and `db-slice load` separately. It
then checks that the target holds exactly the tenant's rows: the event count,
the account count, one tenant, no orphans, and no rows from the other tenant.

The server is a native PostgreSQL when its binaries are on `PATH` (or `PG_BIN`
names their directory); otherwise it falls back to Docker. Set `RUNTIME=native`
or `RUNTIME=docker` to choose.

```bash
./bench/run.sh
RUNTIME=docker ./bench/run.sh
```

Needs native PostgreSQL or Docker, and about 1 GB of free space under `/tmp`.
`KEEP=1` leaves the database running so it can be inspected with psql.

## Results

Measured on 16 December 2026 against native PostgreSQL 17.12 on the same
machine, median of three runs:

| Step   | Wall clock | Rows      | Rate           | Bundle  |
| ------ | ---------: | --------: | -------------: | ------: |
| Export |     4.52 s | 1,000,991 | 221,409 rows/s | 27.2 MiB |
| Load   |     2.38 s | 1,000,991 | 421,115 rows/s |         |

- Apple M1 Max, 64 GiB, macOS 27.2.1
- PostgreSQL 17.12 (Homebrew), native local server, seeded in 7.76 s
- Go 1.27.5 built the binary

The bundle is 28,569,057 bytes of compressed Parquet across three tables, down
from 238,805,493 bytes of uncompressed NDJSON, about 8.4 times smaller. The
previous NDJSON build took a median of 2.78 s to export and 11.55 s to load
natively; the Parquet bundle spends more time on export and the COPY load takes
less.

Three runs with `RUNTIME=docker` on the same machine measured a median of 5.17 s
export and 2.33 s load. The older loader made 2,000 INSERT round trips, which
Docker Desktop's port-forwarding path amplified; the COPY loader sends each
table as one stream, so that hop matters much less.

## What the numbers do and do not say

The export reads every table in pages of 1,000 rows, converts each value to the
portable canonical value, hashes the logical rows, and writes zstd-compressed
Parquet. It is slower than the NDJSON export because it encodes and compresses
columnar pages; the compressed bundle is much smaller as a result.

The load decodes Parquet, converts each canonical value back to its source type,
and streams each PostgreSQL table through COPY. It does one transaction for
everything, and the primary and foreign key constraints are added after the rows
are in. MySQL and ClickHouse still insert in batches.

Both halves ran against localhost. A remote source pays network time per page;
the PostgreSQL target now gets one COPY stream per table instead of one INSERT
per 500 rows, so it is far less sensitive to round-trip latency than before.

The bundle is compressed Parquet. Compare the bytes here with a compressed
`pg_dump` of the same rows, not with an uncompressed archive.
