---
title: "We gave Jenkins a merge button (teaser)"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-28
topics:
  - clubmatto
  - shipped
  - ci
  - jenkins
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/we-gave-jenkins-a-merge-button-teaser.png
---

## Twitter

### 1

Merging a dependency PR had one pointless trip: wait for a green Jenkins build, then go to GitHub to press merge. We gave Jenkins a merge button instead.

### 2

A green pull request or branch build now has a merge action on its Jenkins page.

### 3

The dialog shows the commit, repository, and source and target branches. Confirm, and the merge runs from Jenkins. If the branch is behind, it is rebased first; conflicts push nothing.

### 4

The build already knows exactly what it tested. Going to another site to say so was the part that never made sense.

## LinkedIn

Merging a dependency PR had one pointless trip: wait for a green Jenkins build, then go to GitHub to press merge. We gave Jenkins a merge button instead.

A green pull request or branch build now has a merge action on its Jenkins page. A dialog shows the commit, repository, and source and target branches. Confirm it, and the merge runs from Jenkins. If the branch is behind, it is rebased first. Conflicts push nothing, and Jenkins builds the target branch as usual.

The build already knows exactly what it tested. Going to another site to say so was the part that never made sense.

That is the whole argument for moving the merge action next to the build result: less switching, and one place where a green build turns into a merged change.
