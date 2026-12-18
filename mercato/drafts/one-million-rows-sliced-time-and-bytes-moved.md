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
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/one-million-rows-sliced-time-and-bytes-moved.png
---

## Twitter

### 1

One million rows through both halves of DB Slice: 4.52s out, 2.38s in, 27.2 MiB on disk.

### 2

The bundle is 27.2 MiB of compressed Parquet, 8.4x smaller than the 228 MiB of uncompressed NDJSON we used before. Export went from 2.78s to 4.52s. We also switched PostgreSQL loads to COPY: load went from 11.55s to 2.38s.

### 3

The earlier ~20s load was Docker Desktop amplifying 2,000 INSERT round trips. One COPY per table brings the same Docker setup to 2.33s.

### 4

The benchmark also checks exact event and account counts, one tenant, no orphans, and no rows from the other tenant. Both halves ran against native PostgreSQL 17 on the same machine; a remote source or target still pays network time.

https://github.com/clubmatto/vetrina/blob/main/db-slice/bench/README.md

## LinkedIn

We moved one million rows through both halves of DB Slice: 4.52s to export a slice to a bundle, 2.38s to load it into an empty database. The bundle is 27.2 MiB on disk.

The bundle is compressed Parquet, 8.4x smaller than the 228 MiB of uncompressed NDJSON we used before. Export went from 2.78s to 4.52s because it now encodes and compresses columnar pages. We also switched PostgreSQL loads to COPY; load went from 11.55s to 2.38s.

The earlier ~20s load was Docker Desktop amplifying 2,000 INSERT round trips. With one COPY per table, the same Docker setup now loads in 2.33s.

The benchmark also verifies the result: exact event and account counts, one tenant, no orphans, and no rows from the other tenant. Both halves ran against native PostgreSQL 17 on the same machine. A remote source pays network time per page; a remote target receives one COPY per table instead of one INSERT per 500 rows. Compare the bundle with a compressed pg_dump of the same rows, not an uncompressed archive.

Read it here: https://github.com/clubmatto/vetrina/blob/main/db-slice/bench/README.md
