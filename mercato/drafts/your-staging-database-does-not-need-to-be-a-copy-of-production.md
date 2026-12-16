---
title: "Your staging database does not need to be a copy of production"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-16
topics:
  - db-slice
  - postgres
  - testing
  - open-source
image: https://github.com/clubmatto/vetrina/blob/main/website/src/assets/writing/your-staging-database-does-not-need-to-be-a-copy-of-production.png
---

## Twitter

Your staging database does not need to be a copy of production. Full copies are
slow, fat, and leakier than they look. A slice keeps the rows a test needs and
the parents and children that hold them together.

https://matto.club/writing/your-staging-database-does-not-need-to-be-a-copy-of-production/

## LinkedIn

A staging database built from production is easy to trust. It has the schema,
the rows, and the relationships. It is also a second copy of production: slow to
refresh, as big as the original, and full of customer rows the test never
needed.

Most work needs a smaller window into that data. One tenant, one customer, one
order. A useful subset keeps those rows and the parents and children they
depend on, so the database still behaves like a real one.

We built DB Slice to cut a slice that stays consistent. The article makes the
case for subsets, including when a full copy is still the right call, and what
we measured.

Read it here: https://matto.club/writing/your-staging-database-does-not-need-to-be-a-copy-of-production/
