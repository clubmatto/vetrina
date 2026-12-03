---
title: "Why nested tags beat folders, with the data model to prove it"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-03
topics:
  - bookmarks
  - take
---

## Twitter

Nested tags beat folders, and the schema is the proof.

One flat tag table, no parent pointers anywhere. Tag something "dev/go" and
it lives under "dev" by typing, not by structure. Selecting "dev" is one
prefix match that pulls in everything under "dev/".

Three tables, zero tree code: https://matto.club/products/bookmarks

## LinkedIn

Why nested tags beat folders: the data model is the argument.

Folders nest by pointing at each other. Every folder carries a parent id, and
"everything under X" means walking the tree with a recursive query. That is
how folder trees work, in bookmark apps and filesystems alike, and it costs
you structure you have to maintain.

Our bookmarking app does none of that. The whole model is three tables:
bookmarks, tags, and a join table between them. A tag is just a name in one
flat table with a unique index. Nesting is a naming convention: tag something
"dev/go" and it lives under "dev" because you typed it that way.

So selecting a tag is one query with one condition: names equal to "dev",
plus names starting with "dev/". No tree walk, no recursion. The count query
is the same shape.

Two details worth stealing: the join table refuses to delete a tag that is
still in use, and every query is scoped to one account, so nothing crosses
users.

Folders are structure you maintain. Nested tags are structure you type.

Check it out: https://matto.club/products/bookmarks
