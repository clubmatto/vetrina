---
title: "The build that never failed"
platforms:
  - twitter
  - linkedin
publish_date: 2027-01-08
topics:
  - ci
  - gradle
  - we-measured
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/the-build-that-never-failed.png
---

## Twitter

### 1

So far our CI work was about the build that has nothing to build. Then a test hung for 32 hours, nothing failed, and the whole queue waited. 🧐

### 2

A TestKit functional test stopped making progress. No layer had a timeout. The agent has one executor, so the build held it; nightly Renovate jobs queued behind it until someone cancelled by hand. 🧨

### 3

Now the pipeline gives up after 4h. Every test task gives up after 30m: JVM Test, Go's goTest, the Playwright e2e Exec tasks. "go test -timeout" is not enough: it bounds the test binary, not module download or toolchain setup.

### 4

The hub integration suite got 5m, not the plugin's 120s default: it boots Postgres and runs ~50 tests in ~40s idle. 120s is a unit-test budget; a busy box crossed it with every test passing.

### 5

Why 4h? A full rebuild with every project changed takes ~3h. A timeout is a promise about your slowest legitimate build, not your average. Tighter would cancel real work.

### 6

No failure is a failure mode. A queue of one turns any hang into a CI outage. Bounds belong at every layer, above the real work. That is the other half of the build work: own your scratch, build what you ship, give everything a deadline. 👋

## LinkedIn

🤔 Earlier CI work was about the build that has nothing to build. Then a TestKit test hung PR-82's build for 32 hours, and nothing failed.

Its nested Gradle build stopped making progress. No layer had a timeout. The agent has one executor, so the build held it; nightly Renovate jobs queued behind it until someone cancelled by hand.

Now the pipeline gives up after 4h. Every test task gives up after 30m: JVM Test, Go's goTest, the Playwright e2e Exec tasks. "go test -timeout" is not enough: it bounds the test binary, not module downloads or toolchain setup.

The hub integration suite got 5m instead of the plugin's 120s default. It boots Postgres and runs about 50 tests in 40s on an idle box; 120s is a unit-test budget.

Why 4h? A full rebuild with every project changed takes about 3h. A timeout is a promise about your slowest legitimate build.

No failure is a failure mode. A queue of one turns any hang into a CI outage. Bounds belong at every layer, above the real work. Own your scratch, build what you ship, give everything a deadline. One measured CI fix per post. 👋
