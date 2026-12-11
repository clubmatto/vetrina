# Development

One repository, several toolchains. Run each command from the project
directory.

## Toolchain

- Go 1.26 in CI. The modules declare their own minimum: fakedata 1.25, db-diff
  1.24, db-slice 1.26.
- Node 22. ai-kit and website pin it in `.nvmrc`; whatsmylocalai uses the CI
  version without a pin.
- Docker, for the db-diff and db-slice integration tests.
- Python 3, for the mercato board check and the image scripts.

## Commands by project

| Project        | Install       | Check                                                      |
| -------------- | ------------- | ---------------------------------------------------------- |
| ai-kit         | `npm install` | `npm run ci`                                               |
| fakedata       | Go modules    | `make test`                                                |
| db-diff        | Go modules    | `make ci` (Docker)                                         |
| db-slice       | Go modules    | `make ci` (Docker)                                         |
| website        | `npm install` | `npm run lint && npm run build`                            |
| whatsmylocalai | `npm install` | `npm run lint && npm test && npm run build`                |
| mercato        | none          | `python3 mercato/scripts/invariants.py` (manual, needs token) |

`npm run ci` in ai-kit runs the Prettier check, typecheck, ESLint and knip, unit
tests, and integration tests.

`make test` and `make ci` differ by project. fakedata has no `ci` target: its
workflow runs `make lint` and `make test`, and the integration tests build a
coverage binary and compare golden files, so they need no Docker. db-diff
defines `make ci` as lint and test; db-slice adds build. Their integration
tests start containers, so keep Docker running.

The full target list is in each project's Makefile or `package.json`. The
project READMEs explain the flags and design.

## Local servers

- website: `npm run dev` serves http://localhost:8080/.
- whatsmylocalai: `npm run dev` serves the site. For e2e, run
  `npx playwright install chromium`, then `npm run build && npm run e2e`.

Benchmarks are manual and need Docker. Run `make bench` in db-slice, or
`docs/benchmark.sh` in db-diff; the latter also needs `python3` and the `db-diff`
binary on your PATH.

## Continuous integration

GitHub Actions runs one workflow per project. Most filter on paths under their
project; changes under `assets/` also run website and whatsmylocalai, because
both copy from it. The workflow list is in the root
[README](../README.md#cicd).

The whatsmylocalai catalog workflow runs weekly, regenerates the GPU data, and
commits the result.

Mercato has no workflow. Its board check is manual; see
[mercato/README.md](../mercato/README.md#validation).

## Dependency updates

Renovate is not a GitHub Actions workflow here. It runs from a Jenkins job in
the bottega internal-tools stack. [Jenkinsfile.renovate](../Jenkinsfile.renovate)
is the pipeline and [renovate.json](../renovate.json) is the policy.

## Agent rules

Agents start from [AGENTS.md](../AGENTS.md) and load the matching language file
from `.agents/rules/`. ai-kit ships the same rules to other projects. This
repository's copy and ai-kit's template are kept in sync and differ only in the
footer line.

The `.agents/.ai-kit` manifest records the hashes of the files ai-kit installed.

## Docs and releases

[docs/README.md](README.md) lists the cross-project docs.
[releasing.md](releasing.md) covers tags, release workflows, verification, and
recovery.
