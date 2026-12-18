---
title: "DB Slice v0.2.1 is out"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-19
topics:
  - db-slice
  - release
  - open-source
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/db-slice-v0-2-1-is-out.png
---

## Twitter

🚀 DB Slice v0.2.1 is out 🚀

PostgreSQL loads now stream through COPY. In our one-million-row benchmark, the load took 2.38s, down from 11.55s. Export took 4.52s.

https://github.com/clubmatto/vetrina/releases/tag/db-slice/v0.2.1

## LinkedIn

🚀 DB Slice v0.2.1 is out 🚀

PostgreSQL loads now stream through COPY. On our one-million-row benchmark, loading took 2.38 seconds, down from 11.55 seconds. Export took 4.52 seconds and produced a 27.2 MiB bundle.

The numbers are the median of three runs on native PostgreSQL 17.12, on the same machine. The new loader sends one COPY stream per table instead of inserting in batches. MySQL and ClickHouse still insert in batches.

DB Slice cuts a filtered, referentially consistent slice of a database and loads it somewhere else. It is free and open source for PostgreSQL, MySQL, and ClickHouse. Cross-engine loads are in DB Slice Pro.

Get the release: https://github.com/clubmatto/vetrina/releases/tag/db-slice/v0.2.1
