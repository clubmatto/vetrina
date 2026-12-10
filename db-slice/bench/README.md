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

Measured on 10 December 2026, against a Postgres container on the same machine:

| Step   | Wall clock | Rows      | Rate        | Bundle  |
| ------ | ---------: | --------: | ----------: | ------: |
| Export |     3.81 s | 1,000,991 | 262,589 rows/s | 227.7 MiB |
| Load   |    19.60 s | 1,000,991 |  51,071 rows/s |         |

- Apple M1 Max, 64 GiB, macOS 27.2.1, Docker 29.10.1
- PostgreSQL 17.12, `postgres:17-alpine`, served over localhost
- Go 1.27.4 built the binary; the seed itself took 15.86 s

The bundle is 238,805,493 bytes of uncompressed NDJSON across three tables:
manifests and rows are written as they are read, with no compression step.

## What the numbers do and do not say

The export reads every table in pages of 1,000 rows, renders each column to the
engine's text form, and hashes each file as it writes it. 228 MB leaves the
database in under four seconds, so the source query and the text rendering are
not the bottleneck.

The load is slower because it does more per row: JSON decode, a type cast in the
insert, one transaction for everything, and the primary and foreign key
constraints are added after the rows are in. Insert batches are capped at 500
rows (about 3,000 parameters) so a statement stays inside the protocol limit.

Both halves ran against localhost. A remote source pays network time per page,
and the export is the half that would notice.

The bundle is uncompressed text. Compressing it is not part of v1, so compare
the bytes here with a `pg_dump` of the same rows rather than with a compressed
archive.
