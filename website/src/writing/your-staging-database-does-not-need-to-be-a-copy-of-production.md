---
title: "Your staging database does not need to be a copy of production"
description: "Full copies are slow, fat, and leakier than they look. A slice keeps the rows a test needs and the relationships that hold them together."
date: 2026-12-16
image: /assets/writing/your-staging-database-does-not-need-to-be-a-copy-of-production.png
image_width: 2400
image_height: 1260
tags:
  - db-slice
  - postgres
  - testing
  - launch
draft: true
---

A staging database built from production is easy to trust. It has the same
schema, the same types, the same rows, and every relationship. It is also a
second copy of production, with production's size, its refresh time, and its
customer data.

It is a sensible default. If you do not know which rows a bug needs, the safest
answer is all of them. But most of the work that needs staging needs a much
smaller window into production: one tenant, one customer, one order, a slice
with the rows around it. The copy answers a specific question with the whole
database, and we pay for that generality every time we refresh it.

This is the case for subsets.

## The copy is slow

A full copy starts with a dump of the source and ends with a restore into the
target. Every table, every row, every index, every constraint. The work is
proportional to production, not to the test.

That tradeoff is fine once. It becomes expensive when staging is supposed to be
disposable. A new feature branch, a reproduction of a customer report, a test run
that needs realistic rows: each one waits for the whole database. The bigger
production is, the less often anyone refreshes staging, and the more stale it
gets.

A subset starts from the question. If you are debugging tenant 42's checkout,
the rows you need are that tenant's orders, their customers, their line items,
and the plan rows they reference. The other tenants cannot affect the answer.
They only add time.

## The copy is fat

A full copy does not just take time to make. It also takes the same space as
production. The data is duplicated, then the indexes, then the backup of the
copy. The staging database becomes an expensive replica that nobody treats as
production.

This cost is easy to hide because it arrives as infrastructure. Disk, snapshots,
I/O, and the time to move all of it around. It shows up again when there are
several staging environments, or when every preview deployment wants a database.

The subset is not the same size as production. It contains only the rows needed
for the task. It probably still includes the reference data: plans, statuses,
currencies, feature flags, the tables those foreign keys point at. Those are
usually small, and they are part of what makes a test realistic.

## The copy is leaky

The security problem is the one that matters most.

Production data includes customer records, email addresses, support notes,
payment metadata, access logs, and whatever else the product has collected. A
full copy moves all of it into an environment with a different purpose, a
different set of users, and probably a different security posture. Staging is
often shared with contractors, reachable from laptops, or seeded with demo
accounts. The copy does not know any of that.

Masking is the obvious mitigation, and it is worth doing. But masking a full
copy still means moving the full copy. The masking job has to see every
sensitive column, and the pipeline has to carry it all first. A subset narrows
the data before you mask it. Fewer rows, fewer tenants, fewer columns the test
did not need in the first place.

A subset is not a replacement for masking. It is a smaller surface to protect.

## What a slice needs

The obvious way to make a smaller database is to pick a few rows from each
table. That usually produces a database that is worse than either a full copy or
a useful subset. A random order points at a customer you did not include. A line
item points at an order you dropped. The tests fail for reasons that have
nothing to do with the change.

A useful slice is closed over its relationships. It starts from a set of roots:
the tables and predicates that describe the case. It follows foreign keys up to
every parent, and down to the children you ask for. It keeps the reference rows.
The result is a database that is smaller, but still has the same shape.

If you are reproducing a bug for one customer, the roots might be that customer
and the records they can see. If you are rebuilding a tenant in staging, the
root might be a tenant ID and a set of tables that belong to it. The predicate
is the selection. The foreign keys are the rest.

The hard part is not reading the rows. It is making sure the slice reflects the
question: for every row, its parents are there. For every foreign key, both
sides are in the bundle. When the engine enforces those foreign keys, the slice
can be loaded into a real schema and behave like the real database.

## When a full copy is still right

A slice is not the right answer for every test.

If you are benchmarking query performance, the shape is not enough. Row count,
data distribution, index selectivity, and the size of the working set all
matter. A thousand rows that look like production will not tell you how a query
behaves over a hundred million. Use a full copy, a masked copy, or a synthetic
dataset sized for the test.

If you are running a migration, you probably want production volume and the odd
data that production has accumulated. A slice can prove that the migration
works on the common shape. It cannot prove it survives the long tail.

And if you are investigating a bug and do not know which rows matter, a full
copy is a reasonable way to stop guessing. A good subset makes that question
easier to answer, but it does not eliminate it. "I do not know which rows
matter" and "I need all of them" are different problems.

The useful rule is not "never copy production." It is "choose the smallest copy
that can answer the question."

## What DB Slice does

We built [DB Slice](https://matto.club/products/db-slice/) for that smaller copy.
The command takes a source, one or more table and predicate pairs, and writes a
portable bundle. It follows the foreign keys to every parent and down to the
child depth you set. Reference tables and exclusions give you a way to narrow
the selection further.

The smallest useful version looks like this:

```bash
db-slice export \
  --source "$PROD" \
  --table 'orders:tenant_id = 42' \
  --children 1 \
  --reference plans \
  --out ./slice

db-slice load --target "$LOCAL" --from ./slice
```

The export writes a manifest and one Parquet file per table. The manifest records
the selection, the tables, their roles, row counts, and the constraints. The load
recreates the target schema, loads the rows, and restores the constraints and
sequences. A bundle is not a dump. It is a description of the slice that can be
validated before it is loaded.

We also [measured what that costs](https://github.com/clubmatto/vetrina/blob/main/db-slice/bench/README.md).
In our benchmark, moving 1,000,991 rows through both halves took a median of
4.52 seconds to export and 2.38 seconds to load, producing a 27.2 MiB bundle on
a native local PostgreSQL 17 server. That is a subset, not a production copy,
which is the point. A remote source still pays network time, and a full copy at
production volume is a different job.

DB Slice is free and open source for moving a slice within PostgreSQL, MySQL, or
ClickHouse. [DB Slice Pro](https://matto.club/products/db-slice/) adds
cross-engine loads, maps types between engines, and refuses a type it cannot
carry. Pro has a 15-day trial, no card required.

The staging database is there to answer a question. Most of the time, the
question only needs a slice. [DB Slice is out](https://matto.club/products/db-slice/),
and it is the tool we use to make that slice.
