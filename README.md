<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banners/x-banner.png">
    <img src="assets/banners/x-banner-light.png" alt="Club Matto" width="100%">
  </picture>
</p>

# Club Matto

[![ai-kit CI](https://github.com/clubmatto/vetrina/actions/workflows/ai-kit-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/ai-kit-ci.yml)
[![fakedata CI](https://github.com/clubmatto/vetrina/actions/workflows/fakedata-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/fakedata-ci.yml)
[![db-diff CI](https://github.com/clubmatto/vetrina/actions/workflows/db-diff-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/db-diff-ci.yml)
[![db-slice CI](https://github.com/clubmatto/vetrina/actions/workflows/db-slice-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/db-slice-ci.yml)
[![schema CI](https://github.com/clubmatto/vetrina/actions/workflows/schema-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/schema-ci.yml)
[![website CI](https://github.com/clubmatto/vetrina/actions/workflows/website-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/website-ci.yml)
[![whatsmylocalai CI](https://github.com/clubmatto/vetrina/actions/workflows/whatsmylocalai-ci.yml/badge.svg)](https://github.com/clubmatto/vetrina/actions/workflows/whatsmylocalai-ci.yml)
[![License: MIT](https://img.shields.io/github/license/clubmatto/vetrina)](LICENSE)

The Club Matto monorepo — open source CLI tools and projects for developers.

## Projects

| Project                | Description                                          | Language              | Install                                                                                 |
|------------------------|------------------------------------------------------|-----------------------|-----------------------------------------------------------------------------------------|
| [ai-kit](./ai-kit)     | Sync AI rules, skills, and commands into any project | TypeScript            | `npm install -g @clubmatto/ai-kit`                                                      |
| [fakedata](./fakedata) | Generate fake data rows for testing and development  | Go                    | `go install matto.club/vetrina/fakedata@latest` / `brew tap clubmatto/vetrina https://github.com/clubmatto/vetrina && brew install clubmatto/vetrina/fakedata` |
| [db-diff](./db-diff)   | Compare tables across two databases by checksumming | Go                  | `go install matto.club/vetrina/db-diff@latest` / `brew tap clubmatto/vetrina https://github.com/clubmatto/vetrina && brew install clubmatto/vetrina/db-diff` |
| [db-slice](./db-slice) | Cut a filtered, consistent slice out of a database and load it elsewhere | Go | `go install matto.club/vetrina/db-slice@latest` / `brew tap clubmatto/vetrina https://github.com/clubmatto/vetrina && brew install clubmatto/vetrina/db-slice` |
| [schema](./schema)     | Read a database schema into a neutral Go model      | Go                    | `go get matto.club/vetrina/schema`                                                      |
| [mercato](./mercato)   | Public social media posts by the team                | Markdown              | —                                                                                       |
| [website](./website)   | Club Matto website                                   | TypeScript / Eleventy | —                                                                                       |
| [whatsmylocalai](./whatsmylocalai) | Which local AI can your machine run?     | TypeScript / Eleventy | —                                                                                       |

See individual project READMEs for detailed usage and development guides.
Cross-project docs live in [docs/](docs): development, demos, writing and brand
conventions, and the release runbook.

## Development

This monorepo contains projects in multiple languages. Each project manages its
own dependencies and has its own build, test, and lint commands.

```bash
# ai-kit (TypeScript)
cd ai-kit && npm install && npm run ci

# fakedata (Go)
cd fakedata && make test

# db-diff (Go)
cd db-diff && make test

# db-slice (Go)
cd db-slice && make test

# schema (Go)
cd schema && make ci

# mercato (content)
# No build step — posts are plain markdown

# website (TypeScript / Eleventy)
cd website && npm install && npm run lint && npm run build

# whatsmylocalai (TypeScript / Eleventy)
cd whatsmylocalai && npm install && npm run lint && npm test && npm run build
```

db-diff and db-slice start containers with Docker for their integration tests.
Keep Docker running when you run `make test` in either project.

### CI/CD

Each workflow below runs on every push and pull request that touches its project:

| Workflow                                               | Status                                                                                                 | Projects                                      |
|--------------------------------------------------------|--------------------------------------------------------------------------------------------------------|-----------------------------------------------|
| [ai-kit CI](.github/workflows/ai-kit-ci.yml)           | ![ai-kit CI](https://github.com/clubmatto/vetrina/actions/workflows/ai-kit-ci.yml/badge.svg)           | TypeScript lint, typecheck, test, integration |
| [fakedata CI](.github/workflows/fakedata-ci.yml)       | ![fakedata CI](https://github.com/clubmatto/vetrina/actions/workflows/fakedata-ci.yml/badge.svg)       | Go lint + test                                |
| [db-diff CI](.github/workflows/db-diff-ci.yml)         | ![db-diff CI](https://github.com/clubmatto/vetrina/actions/workflows/db-diff-ci.yml/badge.svg)         | Go lint + unit + integration                  |
| [db-slice CI](.github/workflows/db-slice-ci.yml)       | ![db-slice CI](https://github.com/clubmatto/vetrina/actions/workflows/db-slice-ci.yml/badge.svg)       | Go lint + unit + integration                  |
| [schema CI](.github/workflows/schema-ci.yml)           | ![schema CI](https://github.com/clubmatto/vetrina/actions/workflows/schema-ci.yml/badge.svg)           | Go lint + test                                |
| [website CI](.github/workflows/website-ci.yml)         | ![website CI](https://github.com/clubmatto/vetrina/actions/workflows/website-ci.yml/badge.svg)         | TypeScript lint + build                       |
| [whatsmylocalai CI](.github/workflows/whatsmylocalai-ci.yml) | ![whatsmylocalai CI](https://github.com/clubmatto/vetrina/actions/workflows/whatsmylocalai-ci.yml/badge.svg) | TypeScript lint, test, build, e2e |

The [whatsmylocalai catalog workflow](.github/workflows/whatsmylocalai-catalog.yml)
refreshes the model data every Monday. Mercato has no automated checks yet.

Releases are triggered by version tags (`ai-kit/v*.*.*`, `fakedata/v*.*.*`, `db-diff/v*.*.*`,
`db-slice/v*.*.*`). ai-kit publishes to npm; the Go tools publish GitHub Releases
and update their Homebrew formulas. See [docs/releasing.md](docs/releasing.md) for
the checklist, verification steps, and recovery.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and
our [Code of Conduct](CODE_OF_CONDUCT.md).

## License

MIT — see [LICENSE](LICENSE) for details.
