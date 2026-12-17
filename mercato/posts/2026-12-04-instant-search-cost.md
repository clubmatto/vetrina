---
title: "Instant search: what it costs to always be ready"
platforms:
  - twitter
  - linkedin
video: https://github.com/clubmatto/vetrina/blob/main/assets/posts/bookmarks-search.mp4
topics:
  - bookmarks
---

## Twitter

Instant search is not free: every 100ms pause while typing runs a query. At 100k bookmarks, a matching term takes 23ms. A term that matches nothing takes 105ms. Two trigram indexes cost 9MB and changed nothing.

https://bookmarks.matto.club

## LinkedIn

Search should feel like the list was already filtered before you finished the word.

Bookmarks searches as you type. Pause for a moment and the results replace the list in place: no page reload, no spinner, no button to press. We tested it with 10,000 bookmarks, and it still feels immediate.

"Fast" is easy to claim, so we measured it instead. The same search at 1,000, 10,000 and 100,000 bookmarks. At ten thousand, every search lands in a few milliseconds, which is why the clip looks like cheating.

At a hundred thousand we know where the edge is: normal searches are still quick, and a search that finds nothing takes just a little longer, because there is nothing to stop the work early. We would rather tell you where the line is than let you find it.

Search everything instantly. That is the promise, and it holds for a library most people will never fill.

https://bookmarks.matto.club
