---
title: "Your data drifts; you just don't know it yet"
platforms:
  - twitter
  - linkedin
publish_date: 2027-01-02
topics:
  - db-diff
  - take
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/your-data-drifts-you-just-dont-know-it-yet.png
---

## Twitter

### 1

Your data drifts; you just don't know it yet.

### 2

A migration, a replica, a restored backup: the schema matches, the rows quietly differ. DB Diff checksums tables in the database and names the primary keys that changed.

https://matto.club/products/db-diff/

## LinkedIn

Your data drifts; you just don't know it yet.

A migration "finished" without copying every row. A replica is a minute behind. A restored backup is one transaction off. The schema matches, the application starts, and the numbers quietly disagree.

A row count can miss it. Comparing full tables is expensive. DB Diff pushes the comparison into the database: it checksums table segments and only reads the parts that differ. When something changed, it hands you the primary keys that drifted.

Use it after a migration, against a replica, or around a backup restore. PostgreSQL, MySQL, and ClickHouse, within one engine for free; across engines in Pro.

Check it out: https://matto.club/products/db-diff/
