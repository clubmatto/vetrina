---
title: "Up to date is a promise you write in the build file"
platforms:
  - twitter
  - linkedin
topics:
  - ci
  - gradle
  - how-we-work
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/up-to-date-is-a-promise.png
publish_date: 2026-12-12
---

## Twitter

### 1

A Gradle task with no declared outputs can never be up to date. It runs every
single time, and nothing in the build tells you it will.

### 2

Ours were like that on purpose. GoTestTask carried a comment saying it always
runs, as deliberate parity with go test -count=1. That flag also disables Go's
own test cache, so we paid twice.

### 3

Caching is not a flag. We declared each task's inputs, the source tree and the
platform and cgo it compiles with, and the report it writes as an output. Then
we marked it cacheable and dropped -count=1.

### 4

The opposite mistake is worse. Our e2e task depended on goBuild and npmInstall,
and declared e2e/** as its only inputs. It never declared their outputs, and
never listed the UI sources.

### 5

So Gradle considered e2e up to date across UI changes. main stayed green through
a catalog redesign while every PR build ran the suite and failed.

### 6

Caching is a contract the task declares, and a wrong contract fails silently. A
green build is the most expensive lie a pipeline can tell.

## LinkedIn

A Gradle task with no declared outputs can never be up to date. It runs every
single time, and nothing in the build tells you.

Ours were like that on purpose. GoTestTask carried a comment saying it always
runs, as deliberate parity with go test -count=1. That flag also disables Go's
own test cache, so we were paying twice for the same decision.

The fix is not a flag. We declared each task's inputs, the source tree and the
platform and cgo it compiles with, and the report it writes as an output. Then
we marked the task cacheable and dropped -count=1.

The opposite mistake is worse. Our e2e task depended on goBuild and npmInstall
but declared only e2e/** as its inputs. It never declared their outputs and
never listed the UI sources, so Gradle considered the suite up to date across UI
changes. main stayed green through a catalog redesign while every PR build ran
the suite and failed.

Caching is a contract the task declares. A wrong contract does not fail loudly,
it fails silently, and a green build is the most expensive lie a pipeline can
tell.
