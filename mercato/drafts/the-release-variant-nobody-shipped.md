---
title: "The release variant nobody shipped"
platforms:
  - twitter
  - linkedin
publish_date: 2027-01-07
topics:
  - ci
  - gradle
  - we-measured
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/the-release-variant-nobody-shipped.png
---

## Twitter

### 1

So far our CI work was about the build that has nothing to build. Then we noticed every run was also building a release variant nobody would ship. 🤔

### 2

AGP assembles every variant by default. So every branch and PR run also ran minifyReleaseWithR8 and lintVitalAnalyzeRelease: hours each. 🧨

### 3

On an agent with one executor, that is the whole queue. The publish step never got a turn: the builds that were supposed to publish never reached it. 🧐

### 4

The fix: enable release only when the commit is a release: a guido/vX.Y.Z tag or an explicit -PversionName, exactly when uploadPlayAab runs anyway. Branch and PR builds compile and test debug only; a tag still produces the AAB. 🚀

### 5

The trade worth naming: release-only problems (R8, release lint) now surface on the tag build, not on every PR. That is the right place for them, but it is a trade.

### 6

Build the artifact when something consumes it. The build graph does not know what you will do with the output. Next time: the build with no deadline. 👋

## LinkedIn

🤔 So far our CI work was about the build that has nothing to build. Then we noticed every run was also building an Android release variant nobody would ship.

AGP assembles every variant by default. So every branch and PR run also ran minifyReleaseWithR8 and lintVitalAnalyzeRelease: hours each. On an agent with one executor, that is the whole queue. The publish step never got a turn, and the builds that were supposed to publish never reached it.

The fix: enable the release variant only when the commit is a release, meaning a guido/vX.Y.Z tag or an explicit -PversionName, exactly when uploadPlayAab runs anyway. Branch and PR builds compile and test the debug variant only; a tag still produces the AAB.

The trade is worth naming: release-only problems (R8, release lint) now surface on the tag build instead of every PR. That is the right place for them, but it is a trade, not a free win.

Build the artifact when something consumes it. The build graph does not know what you will do with the output.

Next time: the build with no deadline. One measured CI fix per post. 👋
