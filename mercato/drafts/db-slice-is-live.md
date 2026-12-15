---
title: "DB Slice is live"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-15
topics:
  - db-slice
  - open-source
  - pro
  - launch
video: https://github.com/clubmatto/vetrina/blob/main/assets/vhs/db-slice/basic-light.mp4
---

## Twitter

### 1

🚀 DB Slice is live 🚀

Move part of a database somewhere else. Name a table and a predicate, and DB
Slice brings the rows, every parent, and the children you ask for.

Free and open source. Pro adds cross-engine loads.

### 2

The command is the plan: no config file, no SQL script. Foreign keys are followed
to every parent and down to the child depth you set. Children come from the
parents already read, so the slice arrives with its foreign keys intact.

### 3

A bundle is a manifest plus one Parquet file per table. The load recreates
tables, constraints, and sequences, then inserts rows in dependency order.

One million rows on a local PostgreSQL 17 container: 5.69s to export, 20.41s to
load, 27.2 MiB bundle.

### 4

Free moves a slice within PostgreSQL, MySQL, or ClickHouse. DB Slice Pro is paid
and crosses engines, maps types between them, and refuses a type it cannot
carry. Pro has a 15-day trial, no card required.

https://matto.club/products/db-slice/

## LinkedIn

🚀 DB Slice is live 🚀

Name a table and a predicate, and DB Slice extracts those rows, every parent
they point at, and the children to the depth you choose, then loads them into
another database. The slice arrives with its foreign keys intact.

We built it for the cases a full dump is too much: reproducing one tenant in
staging, debugging what a customer sees, or giving a test run real rows. It
works within PostgreSQL, MySQL, and ClickHouse.

The export follows foreign keys and pages through each table, so a million rows
cost one page of memory. It writes a bundle with a manifest and one Parquet file
per table. The load recreates tables, constraints, and sequences, and refuses a
target that already holds one of them.

On a local PostgreSQL 17 container, one million rows exported in 5.69s, loaded
in 20.41s, and produced a 27.2 MiB bundle.

The free tool is MIT licensed. DB Slice Pro is paid and crosses engines, maps
types between PostgreSQL, MySQL, and ClickHouse, and refuses a type it cannot
carry. Pro comes with a 15-day trial, no card required.

Check it out: https://matto.club/products/db-slice/
