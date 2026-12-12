---
title: "Every commit looked like a release"
platforms:
  - twitter
  - linkedin
topics:
  - ci
  - gradle
  - we-measured
---

## Twitter

### 1

Our private monorepo republished every project on every commit. Fix a typo in
a README, wait at least three minutes of publishing, and every artifact had
changed though none of them had.

### 2

The cause was one word in the build: HEAD. The Go binary, the UI bundle, the
build stamp and the image tag all embedded the commit SHA. HEAD moves on every
commit, so every artifact looked new.

### 3

The build was honest about what it contained and wrong about whether it needed
to run.

### 4

The fix keeps the SHA and removes the noise. Each project stamps the commit that
last changed anything it builds from: its own directory, its project
dependencies, the root build surface.

### 5

The rule we wrote down: the commit SHA contributes to the final artifact, but
never decides whether that artifact gets built again.

### 6

On a commit that touches nothing a project builds: 11 seconds of publishing,
zero pushes. Before: at least three minutes and a republish for every project.

## LinkedIn

Our private monorepo republished every project on every commit. Fix a typo in a
README and you waited at least three minutes of publishing, and every artifact
had changed though none of them had.

The cause was one word in the build: HEAD. The Go binary, the UI bundle, the
build stamp and the image tag all embedded the commit SHA. HEAD moves on every
commit, so every artifact carried a stamp that had never existed before, and
every project looked like new content.

The build was honest about what it contained and wrong about whether it needed
to run.

The fix keeps the SHA and removes the noise. Each project stamps the commit that
last changed anything it builds from: its own directory, its transitive project
dependencies, and the root build surface.

The rule we wrote down: the commit SHA contributes to the final artifact, but
never decides whether that artifact gets built again.

On a commit that touches nothing a project builds, publishing now takes 11
seconds and pushes nothing.
