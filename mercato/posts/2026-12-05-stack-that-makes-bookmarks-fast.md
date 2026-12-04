---
title: "For the nerds: the stack that makes Bookmarks fast"
platforms:
  - twitter
  - linkedin
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/stack-that-makes-bookmarks-fast.png
topics:
  - bookmarks
  - how-we-work
---

## Twitter

Bookmarks is fast because nothing in the stack waits.

Go renders the HTML, htmx swaps it into place, Postgres answers in about 3ms
at 10,000 bookmarks. No SPA, no JSON round trip, no client render, no second
deploy.

https://bookmarks.matto.club

## LinkedIn

We get asked why Bookmarks feels instant 🚀 

The answer is that we chose the stack carefully so it'd make it easier for us 
to achieve "local-feel".

The server is Go, and the pages are templ templates compiled to Go functions.
There is no client-side app: no router, no state store, no hydration. When you
type in the search box, htmx sends the term and swaps the returned HTML
fragment into the list. No JSON to serialise on one side and re-render on the
other.

Everything ships in one binary: the CSS, the JavaScript, the icons and the
manifest are embedded at build time. There is no separate frontend to deploy
so this is also a simpler stack.

Postgres does the rest, through pgx and sqlc-generated queries, no ORM. One
search is one query. At 10,000 bookmarks it executes in about 3ms, and the
whole request, render included, lands around 20ms. That is why the demo looks
like cheating.

The trade is real: every interaction is a round trip. It stays cheap because
the payload is small HTML, not JSON plus a client render.

Check it out here: https://bookmarks.matto.club
