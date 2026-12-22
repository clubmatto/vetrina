---
title: "A killed build took the agent offline"
platforms:
  - twitter
  - linkedin
publish_date: 2027-01-06
topics:
  - ci
  - gradle
  - we-measured
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/a-killed-build-took-the-agent-offline.png
---

## Twitter

### 1

So far our CI work was about the build that has nothing to build: incremental work, configuration time, the 7m41s docs-only build. Then a killed build took the agent offline. 🧐

### 2

Nix writes its scratch under TMPDIR. When a build is killed, the directory stays. Ours is /tmp: a 5.84 GiB tmpfs. Enough aborts and the disk monitor took the node offline: 44.39 MiB free. 🧨

### 3

The obvious fix, cleaning /tmp by name at start and exit, deleted a live directory belonging to a build that had just started. That build died with "go: creating work dir: ... no such file". Cleanup by pattern is a guess. 🫠

### 4

The real fix: every build gets its own mktemp dir on the workspace disk. TMPDIR points at it, the path is recorded, traps remove exactly that dir however the step ends, and the next run reclaims a leftover record. Nix's dirs land inside. Nothing is matched by name.

### 5

One abandoned dir was 241 MB. Small, until it is one of many on a RAM disk. Build scratch now lives on the workspace disk and goes away with the build.

### 6

An abort is not a normal exit. A build has to own its scratch space across termination, and recovery has to be recorded, not guessed. Next time: the release variant nobody shipped. 👋

## LinkedIn

🤔 Our earlier CI work was about the build that has nothing to build. This is the other half: the build that actually builds.

Nix writes its scratch under TMPDIR. When a build is killed, the directory stays. Ours is /tmp, a 5.84 GiB tmpfs. Enough aborts and the disk monitor took the agent offline: 44.39 MiB left.

The obvious fix made it worse. Cleaning /tmp by name deleted a live directory from a build that had just started. That build died. Cleanup by pattern is a guess.

Each build now gets its own mktemp dir on the workspace disk. TMPDIR points at it, the path is recorded, traps remove exactly that dir however the step ends, and the next run reclaims a leftover record. Nix's dirs land inside; nothing is matched by name.

One abandoned dir was 241 MB, small until it is one of many on a RAM disk. Scratch now lives on the workspace disk and goes away with the build.

An abort is not a normal exit. A build has to own its scratch across termination, and recovery has to be recorded, not guessed.

Next time: the release variant nobody shipped. 👋
