---
title: "Search latency over N bookmarks"
platforms:
  - twitter
  - linkedin
publish_date: 2027-01-03
topics:
  - bookmarks
  - we-measured
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/search-latency-over-n-bookmarks.png
---

## Twitter

Search latency over N bookmarks, same schema, same Postgres 17, warm cache: 1k is 1.4ms, 10k is 3.2ms, 100k is 23ms. And the term you type most is the one that matches nothing: 105ms at 100k, because nothing stops the scan early.

https://bookmarks.matto.club

## LinkedIn

Search feels instant until your library grows.

We ran the same query against a generated library at three sizes: 1,000, 10,000 and 100,000 bookmarks. Same schema, same Postgres 17, one warm connection, median latency. The median is 1.4ms at 1k, 3.2ms at 10k and 23ms at 100k. Roughly linear, because the cost tracks rows scanned, not matches found: the query walks ids backwards until it collects 50 matching rows.

The worst case is the one you type most. While you type, most terms match nothing yet, and an empty result never fills the page, so the walk covers the whole library: 1.9ms at 1k, 11ms at 10k, 105ms at 100k.

So "instant" has a size. Below ten thousand bookmarks every keystroke lands under 5ms and the promise holds. At a hundred thousand the common case is still fast, but the empty result is a tenth of a second, and that is the one your fingers notice.

Measured on a generated library, not a real one, so read the curve, not the exact numbers.

Check it out: https://bookmarks.matto.club
