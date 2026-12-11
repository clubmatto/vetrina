# ai-kit

[![CI](https://github.com/clubmatto/vetrina/actions/workflows/ai-kit-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/ai-kit-ci.yml)
[![npm version](https://img.shields.io/npm/v/@clubmatto/ai-kit)](https://www.npmjs.com/package/@clubmatto/ai-kit)
[![License: MIT](https://img.shields.io/npm/l/@clubmatto%2Fai-kit)](/LICENSE)

The AI configuration CLI from Club Matto. Sync rules, skills, and commands to
power up your AI coding workflow.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/vhs/ai-kit/basic-dark.gif">
  <img alt="AI Kit basic usage" src="../assets/vhs/ai-kit/basic-light.gif">
</picture>

## Table of Contents

- [Install](#install)
- [Quick Start](#quick-start)
- [Usage](#usage)
- [Options Reference](#options-reference)
- [Language Detection](#language-detection)
- [What's Installed](#whats-installed)
- [Commands Reference](#commands-reference)
- [Local Development](#local-development)
- [Release](#release)
- [License](#license)

## Install

```bash
npm install -g @clubmatto/ai-kit
```

Requires Node.js 20 or newer. Development and CI use Node 22, pinned in
`.nvmrc`.

## Quick Start

```bash
# Sync AI configuration to your project
ai-kit sync
```

That's it. AI Kit detects your project's languages and installs the right
rules, skills, and commands automatically.

```bash
# Run from your project root
ai-kit sync

# Example output:
#   ai-kit v<version>  The AI configuration CLI
#   from Club Matto
#
#     Syncing AI rules, skills, and commands to your project...
#
#       ✓ + opencode.json
#       ✓ + AGENTS.md
#       ✓ + .agents/rules/typescript.md
#       ✓ + .agents/rules/writing.md
#
#     ✓ Done!
#     +17 added
```

## Usage

```bash
# Initialize or update AI configuration
ai-kit sync

# Skip installing opencode.json
ai-kit sync --skip-opencode

# Language detection & filtering
ai-kit sync --all-rules              # Install all language rules
ai-kit sync --languages=go,kotlin    # Install specific language rules
ai-kit sync --monorepo               # Force monorepo AGENTS.md template
ai-kit sync --single-repo            # Force single-repo AGENTS.md template
```

### Detected Languages

| Language                | Detection File                                                                |
| ----------------------- | ----------------------------------------------------------------------------- |
| TypeScript / JavaScript | `package.json`, `.ts` / `.tsx` / `.js` / `.jsx` / `.mjs` / `.cjs` files       |
| Go                      | `go.mod`, `.go` files                                                         |
| Kotlin                  | `build.gradle`, `build.gradle.kts`, `pom.xml`, `.kt` / `.kts` / `.java` files |
| Generic                 | Fallback when nothing matches                                                 |

Multiple languages trigger monorepo mode: a monorepo AGENTS.md plus the rule
file for each detected language. Single language triggers single-repo mode.
`--all-rules` installs every language rule regardless of detection.

## Options Reference

| Option                | Description                                        |
| --------------------- | -------------------------------------------------- |
| `--skip-opencode`     | Skip installing `opencode.json` to project root    |
| `--all-rules`         | Install all language rules regardless of detection |
| `--languages=<langs>` | Comma-separated language list (e.g. `go,kotlin`)   |
| `--monorepo`          | Force monorepo AGENTS.md template                  |
| `--single-repo`       | Force single-repo AGENTS.md template               |

## Language Detection

AI Kit scans your project directory for language signatures:

- **TypeScript / JavaScript**: Looks for `package.json`, `tsconfig.json`, or
  `.ts` / `.tsx` / `.js` / `.jsx` / `.mjs` / `.cjs` files
- **Go**: Looks for `go.mod` or `.go` files
- **Kotlin**: Looks for `build.gradle`, `build.gradle.kts`, `pom.xml` or
  `.kt` / `.kts` / `.java` files

If no languages are detected, AI Kit installs the general rules only (writing,
plan mode, and so on) and uses monorepo mode.

### Rule Files

Each detected language gets its own rule file. Rules are self-contained
markdown files under `.agents/rules/`.

Writing rules are not language-specific. `writing.md` is installed in every
project and routes to the profile that matches the task.

### Ordered Setup

When multiple languages are detected, each language's rule file is installed
once. The AGENTS.md template adapts to monorepo or single-repo mode
automatically.

## What's Installed

| Location          | Description                                           |
| ----------------- | ----------------------------------------------------- |
| `.agents/rules/`  | Language, framework, and writing rules                |
| `.agents/skills/` | Reusable AI capabilities                              |
| `opencode.json`   | Opencode configuration (optional)                     |
| `AGENTS.md`       | Agent instructions (monorepo / single-repo)           |
| `.agents/.ai-kit` | Install manifest: the hash of every file ai-kit wrote |

### File Details

**Language Rules** (`.agents/rules/`):

| Rule File       | Description                               |
| --------------- | ----------------------------------------- |
| `typescript.md` | TypeScript conventions, project structure |
| `go.md`         | Go conventions, project structure         |
| `kotlin.md`     | Kotlin conventions, project structure     |

**General And Writing Rules** (always installed):

| Rule File              | Description                                             |
| ---------------------- | ------------------------------------------------------- |
| `plan-mode.md`         | Plan mode: concise plans, no time estimates             |
| `unsure.md`            | When instructions are ambiguous, ask for clarity        |
| `writing.md`           | General writing rules and the router to the profiles    |
| `writing-technical.md` | READMEs, docs, code comments, commits, and changelogs   |
| `writing-editorial.md` | Blog posts, essays, series, reviews, and narratives     |
| `writing-marketing.md` | Launches, social posts, product pages, and landing copy |

The writing rules share one general file and three profiles. `writing.md` is
always installed; it routes to the profile that matches the task.

New rules are added over time. Run `ai-kit sync --all-rules` to install
everything available.

**Skills** (`.agents/skills/`):

| Skill File       | Description                                       |
| ---------------- | ------------------------------------------------- |
| `playwright-cli` | Playwright CLI integration for browser automation |

Refresh the vendored skills with `npm run fetch-playwright-skills`. The upstream
version is pinned in `package.json`; bump it there and run the script again.

### Updates and local edits

The first sync writes the files and records each one in `.agents/.ai-kit` with
the hash of the shipped content. Later syncs use that record and the file on
disk:

| Situation                                    | What happens                                                                 |
| -------------------------------------------- | ---------------------------------------------------------------------------- |
| The shipped file and the file on disk match  | Skipped                                                                      |
| AI Kit ships a changed file                  | The file is overwritten, including local edits                               |
| AI Kit ships a changed `AGENTS.md`           | The old file is copied to `.agents/AGENTS.md.bak.<timestamp>`, then replaced |
| You edited a file that AI Kit did not change | A warning, and your file is left alone                                       |
| `opencode.json`                              | Merged, not overwritten                                                      |
| A file is no longer shipped                  | Removed                                                                      |

`--skip-opencode` leaves `opencode.json` untouched. Run `ai-kit sync` again
after upgrading to pick up the new rules.

**Commands** (configured in `opencode.json`):

| Command     | Description                                          |
| ----------- | ---------------------------------------------------- |
| `commit`    | Generate conventional commit messages                |
| `interview` | Turn a feature interview into an implementation plan |
| `synth`     | Synthesize technical decisions                       |

## Commands Reference

| Command       | Description                           |
| ------------- | ------------------------------------- |
| `ai-kit sync` | Initialize or update AI configuration |

## Local Development

```bash
npm install

# Format check, typecheck, lint, unit and integration tests
npm run ci

# Unit tests only
npm run test:watch

# Build and link for local testing
npm run build
npm link
```

### Project Structure

```
ai-kit/
├── src/
│   ├── index.ts              # CLI entry point (commander setup)
│   ├── cmd/
│   │   └── sync.ts           # sync command implementation
│   ├── commands/             # Agent command definitions
│   │   ├── commit.md
│   │   ├── interview.md
│   │   └── synth.md
│   ├── detection/            # Language detection
│   │   ├── detect.ts
│   │   └── language-detectors.ts
│   ├── rules/                # Language and writing rule files
│   │   ├── go.md
│   │   ├── typescript.md
│   │   ├── kotlin.md
│   │   ├── writing.md
│   │   ├── writing-technical.md
│   │   ├── writing-editorial.md
│   │   └── writing-marketing.md
│   ├── skills/               # Skill files
│   │   └── playwright-cli/
│   ├── agents/               # AGENTS.md templates
│   ├── logger.ts
│   ├── manifest.ts
│   ├── output.ts
│   ├── plan.ts
│   ├── reader.ts
│   └── template.ts
├── package.json
└── tsconfig.json
```

### Adding a Rule

1. Add a markdown file to `src/rules/<language>.md`
2. Add a corresponding detector in `src/detection/language-detectors.ts`
3. The rule becomes available via `ai-kit sync` for matching projects

### Adding a Command

1. Add a markdown file to `src/commands/<name>.md`
2. Run `ai-kit sync` — commands are automatically wired into `opencode.json`

## Release

```bash
# Bump version in package.json first
git add ai-kit/package.json
git commit -m "release: bump version to <version>"

# Create git tag and push both (tag triggers automated release)
git tag -a ai-kit/v<version> -m "v<version>"
git push origin main --follow-tags
```

See [docs/releasing.md](../docs/releasing.md) for verification and recovery.

## License

MIT — see [LICENSE](/LICENSE) for details.
