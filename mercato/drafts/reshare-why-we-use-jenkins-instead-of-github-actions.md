---
title: "Reshare: Why we use Jenkins instead of GitHub Actions"
platforms:
  - twitter
  - linkedin
topics:
  - clubmatto
  - how-we-work
  - reshare
image: https://github.com/clubmatto/vetrina/blob/main/website/src/assets/writing/why-we-use-jenkins-instead-of-github-actions.png
---

## Twitter

### 1

A two-person company self-hosts its CI. People ask why.

Our Gradle monorepo wants a warm build cache and a persistent daemon. Hosted runners start every job on an empty machine.

### 2

A persistent agent keeps the daemon running and the cache on disk. We back the cache up to R2, so both of us get warm local builds too.

The honest tradeoff is memory: hosted runners just go slower, while our first Jenkins setup OOM-killed the agent.

### 3

The fix was explicit memory caps for each toolchain and process. Once ported, the build got much faster. One more server to care for, and it pays for itself every day.

### 4

We wrote the whole argument in October:

https://github.com/clubmatto/vetrina/blob/main/mercato/posts/2026-10-02-why-we-use-jenkins-instead-of-github-actions.md

## LinkedIn

People ask why a two-person company self-hosts its CI.

Our monorepo builds with Gradle, and Gradle performs best with a warm build cache and a persistent daemon. Hosted runners give us neither. Every job starts on an empty machine, so the daemon boots cold and the cache is empty. Persisting the cache helps, but we pay to upload it at the end and download it at the start.

A persistent agent has the daemon running and the cache on disk already. We also back the cache up to an R2 bucket, so intermediate artifacts are shared and local builds start warm too.

Memory was the one honest downside: hosted runners just built slower, while our first Jenkins setup OOM-killed the agent. Explicit caps for each toolchain and process fixed it.

Once ported, the build got much faster. It is one more server to care for, but it pays for itself every day.

We wrote the original post in October. Read it here:

https://github.com/clubmatto/vetrina/blob/main/mercato/posts/2026-10-02-why-we-use-jenkins-instead-of-github-actions.md
