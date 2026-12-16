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
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/your-staging-database-does-not-need-to-be-a-copy-of-production.png
---

## Twitter

Your staging database does not need to be a copy of production. Full copies are
slow, fat, and leakier than they look. A slice keeps the rows a test needs, with
their parents and children.

DB Slice cuts that slice.

Check the product out here:
https://matto.club/products/db-slice/

## LinkedIn

Your staging database does not need to be a copy of production. Full copies are
slow, fat, and leakier than they look.

A full copy has every row, so it takes production-sized time to refresh and
storage to keep. It also carries customer data the test never needed into an
environment with different access rules.

Most work needs a smaller window into that data: one tenant, one customer, one
order. A useful slice keeps those rows and the parents and children they depend
on, so tests still run against a database with the right shape.

That is what DB Slice does. It follows foreign keys and loads the slice
somewhere else. The free tool is open source and works within PostgreSQL,
MySQL, and ClickHouse. Pro is paid and adds cross-engine loads, with a 15-day
trial.

Check the product out here: https://matto.club/products/db-slice/
