---
title: "Slicing by foreign keys, or the day the slice forgot its parents"
platforms:
  - twitter
  - linkedin
topics:
  - db-slice
  - postgres
  - mysql
  - open-source
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/slicing-by-foreign-keys-or-the-day-the-slice-forgot-its-parents.png
---

## Twitter

### 1

The day a slice forgets its parents, the row count still looks fine. The foreign key does not.

A slice is not a pile of rows. It is the rows you asked for and every row they depend on.

### 2

Start with a root: a table plus a predicate, like `orders:tenant_id = 42`. DB Slice follows foreign keys down to the children you ask for and up through every parent until the graph closes.

### 3

Following parents is on by default. Every table in the slice brings the parents its rows reference. Ask to exclude one and export refuses; it will not write a slice that cannot load. `--no-parents` turns that off.

### 4

Following children is separate. DB Slice follows them only from your roots, `--children` levels deep. A plan is a parent, but every other customer on that plan is not your customer's child.

### 5

DB Slice also sorts the tables for loading: parents before children. A foreign key cycle is reported, its tables go last, and the loader adds the constraints after the rows.

### 6

`--dry-run` prints the plan, with each table's role and load order, without reading a row.

https://matto.club/products/db-slice/

## LinkedIn

DB Slice moves a filtered slice of a database into another database, with every foreign key intact.

The hard part is keeping the slice consistent. You name a table and a predicate, like `orders:tenant_id = 42`. An order points at a customer, and a line item points at an order. Copy only the rows that match and the target cannot load them. A slice is not a pile of rows: it is the rows you asked for and every row they depend on.

Following parents is on by default, and every included table brings in the parents its rows reference. Exclude one and DB Slice refuses, instead of writing a bundle that cannot load. `--no-parents` turns that off. Following children is a separate option: `--children` defaults to one level and only follows down from your roots. A plan is a parent, but every other customer on that plan is not your customer's child.

DB Slice orders tables, parents before children. A cycle is reported and its tables go last; constraints go on after the rows. `--dry-run` prints the tables, their roles, and their order without reading a row.

Check it out: https://matto.club/products/db-slice/
