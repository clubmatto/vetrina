# Writing docs

Documentation is organized by reach, not by project convenience.

## Structure

- The root README is the entry point: project table, quick commands, and links.
- `docs/` holds cross-project material, meaning anything two or more projects
  need.
- A project README covers install, quickstart, the full command reference, and
  development.
- A project `docs/` holds depth the README should not carry: architecture,
  benchmarks, authoring guides.

A project `docs/` earns its place when the topic is deeper than a README or
shared by more than one project. Keep TODO lists, plans, and scripts out of it.

## Rules

- One canonical home per topic. Link to it instead of restating it.
- Every docs directory starts with an index README.
- Scripts live in `scripts/` or `tools/`, never in `docs/`.

## Voice

The rules are in `.agents/rules/writing.md` and the three profiles. Read the
one that matches the work:

- `writing-technical.md` for READMEs, docs, changelogs, and commits
- `writing-editorial.md` for blog posts and essays
- `writing-marketing.md` for launches and social

The Club Matto-specific layer lives under [brand/](brand/): [voice](brand/voice.md)
and [OG image style](brand/og-style.md). Mercato's format and platform mechanics
stay in [mercato/README.md](../mercato/README.md).

Do not copy the rules into project docs. Link them.
