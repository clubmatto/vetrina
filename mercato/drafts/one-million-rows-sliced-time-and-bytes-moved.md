---
title: "One million rows sliced: time and bytes moved"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-18
topics:
  - db-slice
  - we-measured
  - open-source
---

## Twitter

### 1

One million rows through both halves of DB Slice: export a slice to a bundle,
then load it into an empty Postgres. 5.69s out, 20.41s in, 27.2 MiB on disk.

### 2

The bundle is 27.2 MiB of compressed Parquet, 8.4x smaller than the 238 MB of
uncompressed NDJSON we used before. Export went from 3.81s to 5.69s. Load
stayed near 20s.

### 3

The run also checks the result: exact event count, account count, one tenant,
no orphans, no rows from the other tenant. Both halves ran on localhost, so a
remote source pays network time.

https://github.com/clubmatto/vetrina/blob/main/db-slice/bench/README.md

## LinkedIn

We moved one million rows through both halves of DB Slice: 5.69s to export a
slice to a bundle, 20.41s to load it into an empty database. The bundle is 27.2
MiB on disk.

The bundle is compressed Parquet, 8.4x smaller than the 238 MB of uncompressed
NDJSON we used before. Export went from 3.81s to 5.69s; load stayed around 20s.
Export does more work now: it encodes and compresses columnar pages.

The benchmark is also an acceptance test. It slices the big tenant with its
parents and children, then verifies the target holds the exact event count, the
account count, one tenant, no orphans, and no rows from the other tenant.

Both halves ran against local PostgreSQL 17 on the same machine. A remote source
pays network time per page, and export is the half that would notice. Compare
the bundle with a compressed pg_dump of the same rows, not an uncompressed
archive.

Read it here: https://github.com/clubmatto/vetrina/blob/main/db-slice/bench/README.md
