---
title: "The importer now reads the formats your old app exports"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-03
topics:
  - bookmarks
  - release
video: https://github.com/clubmatto/vetrina/blob/main/assets/posts/bookmarks-import.mp4
---

## Twitter

✨ The importer now reads the formats your old app exports. ✨

Browser HTML, CSV, and JSON backups from Pinboard, Linkding or
Firefox. Folders arrive as nested tags, wrappers like "Bookmarks bar"
are dropped, and nothing is written before you confirm.

https://matto.club/products/bookmarks

## LinkedIn

✨ The importer now reads the formats your old app exports. ✨

Importing bookmarks used to require a CSV in one exact shape. We
improved the importer, and it now reads the exports people actually
have: the HTML file every browser writes, CSV, and JSON backups from
Pinboard, Linkding or Firefox.

Folders come with you as nested tags. A bookmark filed under dev/go
arrives tagged dev/go, and the wrappers every export adds ("Bookmarks
bar", "Favorites") disappear. A folder someone genuinely called
"Bookmarks" deeper in the tree survives, because only the top level is
treated as a wrapper. If a CSV header has no URL column, the importer
asks you to map the columns instead of failing.

Nothing is written until you confirm: the preview shows the format, the
bookmark count, the tags and any duplicates first.

Check it out: https://matto.club/products/bookmarks
