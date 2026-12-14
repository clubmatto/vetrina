# Benchmark

One million rows through both halves: export a slice to a bundle, then load the
bundle into an empty database.

`run.sh` starts a throwaway Postgres, seeds two tenants (1,000,000 events for
the big one, 10,000 for the small one), slices the big tenant with its parents
and children, and times `db-slice export` and `db-slice load` separately. It
then checks that the target holds exactly the tenant's rows: the event count,
the account count, one tenant, no orphans, and no rows from the other tenant.

```bash
./bench/run.sh
```

Requires Docker and about 300 MB of free space under `/tmp`. `KEEP=1` leaves the
container running so the databases can be inspected with psql.

## Results

Measured on 14 December 2026, against a Postgres container on the same machine:

| Step   | Wall clock | Rows      | Rate        | Bundle  |
| ------ | ---------: | --------: | ----------: | ------: |
| Export |     5.69 s | 1,000,991 | 175,983 rows/s | 27.2 MiB |
| Load   |    20.41 s | 1,000,991 |  49,044 rows/s |         |

- Apple M1 Max, 64 GiB, macOS 27.2.1, Docker 29.10.1
- PostgreSQL 17.12, `postgres:17-alpine`, served over localhost
- Go 1.27.5 built the binary; the seed itself took 15.35 s

The bundle is 28,569,057 bytes of compressed Parquet across three tables, down
from 238,805,493 bytes of uncompressed NDJSON, about 8.4 times smaller.

## What the numbers do and do not say

The export reads every table in pages of 1,000 rows, converts each value to the
portable canonical value, hashes the logical rows, and writes zstd-compressed
Parquet. It is slower than the NDJSON export because it encodes and compresses
columnar pages; the compressed bundle is much smaller as a result.

The load decodes Parquet, converts each canonical value back to its source type,
and inserts it with a type cast. It does one transaction for everything, and the
primary and foreign key constraints are added after the rows are in. Insert
batches are capped at 500 rows (about 3,000 parameters) so a statement stays
inside the protocol limit.

Both halves ran against localhost. A remote source pays network time per page,
and the export is the half that would notice.

The bundle is compressed Parquet. Compare the bytes here with a compressed
`pg_dump` of the same rows, not with an uncompressed archive.
