---
title: "Why nested tags beat folders, with the data model to prove it"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-03
topics:
  - bookmarks
  - take
video: https://github.com/clubmatto/vetrina/blob/main/assets/posts/bookmarks-nested-tags.mp4
---

## Twitter

Nested tags beat folders, and the schema is the proof.

One flat tag table, no parent pointers. "dev/go" lives under "dev"
because you typed it. Selecting "dev" is one prefix match.

Three tables, no tree to maintain.

https://matto.club/products/bookmarks

## LinkedIn

Why nested tags beat folders: the data model is the argument.

Folders nest by pointing at each other. Every folder carries a parent id,
and "everything under X" means walking the tree with a recursive query.
That is how folder trees work, in bookmark apps and filesystems alike,
and it leaves you a structure to maintain.

Our bookmarking app does none of that. The whole model is three tables:
bookmarks, tags, and a join table between them. A tag is just a name in
one flat table with a unique index per account. Nesting is a naming
convention: tag something "dev/go" and it lives under "dev" because you
typed it that way.

Selecting a tag is one query: names equal to "dev", plus names starting
with "dev/". No tree walk, no recursion. The count query is the same
shape.

Two details worth stealing: the join table refuses to delete a tag that
is still in use, and every query is scoped to one account, so nothing
crosses users.

Folders are structure you maintain. Nested tags are structure you type.

Check it out: https://matto.club/products/bookmarks
