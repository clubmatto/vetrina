---
title: "Slicing by foreign keys, or the day the slice forgot its parents"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-17
topics:
  - db-slice
  - postgres
  - mysql
  - open-source
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/slicing-by-foreign-keys-or-the-day-the-slice-forgot-its-parents.png
---

## Twitter

### 1

The day a slice forgets its parents, the row count still looks fine. The foreign
key does not.

A slice is not a pile of rows. It is the rows you asked for and every row they
depend on.

### 2

Start with a root: a table plus a predicate, like `orders:tenant_id = 42`. DB
Slice follows foreign keys down to the children you ask for and up through
every parent until the graph closes.

### 3

Parents are on by default. Every table in the slice brings the parents its rows
reference. Ask to exclude one and export refuses; it will not write a slice
that cannot load. `--no-parents` exists, if you want to take that on.

### 4

Children are different. DB Slice follows them only from your roots,
`--children` levels deep. A plan is a parent, but every other customer on that
plan is not your customer's child.

### 5

The plan also gives the load an order: parents before children. A foreign key
cycle is reported, its tables go last, and the loader adds the constraints
after the rows.

### 6

`--dry-run` prints the plan, with each table's role and load order, without
reading a row.

https://github.com/clubmatto/vetrina/blob/main/db-slice/README.md

## LinkedIn

The day a slice forgets its parents, the row count still looks fine. The foreign
key does not.

A slice is not a pile of rows. It is the rows you asked for and every row they
depend on. DB Slice starts from a root table and a predicate, like
`orders:tenant_id = 42`, then follows foreign keys to build that closure.

Parents are on by default. Every included table brings the parents its rows
reference. Exclude one and DB Slice refuses, instead of writing a bundle that
cannot load. `--no-parents` exists, if you want to take that on. Children are
different: they follow only from your roots, `--children` levels deep. A plan
is a parent, but every other customer on that plan is not your customer's
child.

The plan orders tables parents before children. A cycle is reported and its
tables go last; constraints go on after the rows. `--dry-run` prints the tables,
their roles, and their order without reading a row.

Read the docs: https://github.com/clubmatto/vetrina/blob/main/db-slice/README.md
