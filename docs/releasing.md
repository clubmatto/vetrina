# Releasing

Every project ships from a tag. The tag name carries the project so one
repository can hold several release lines.

| Project  | Example tag       | Publishes to              |
| -------- | ----------------- | ------------------------- |
| ai-kit   | `ai-kit/v0.1.1`   | npm                       |
| fakedata | `fakedata/v0.1.3` | GitHub Releases, Homebrew |
| db-diff  | `db-diff/v0.0.5`  | GitHub Releases, Homebrew |
| db-slice | `db-slice/v0.1.0` | GitHub Releases, Homebrew |

## Before you tag

- The project is green. Run `npm run ci` in `ai-kit`, `make lint && make test`
  in `fakedata`, and `make ci` in `db-diff` or `db-slice`.
- For ai-kit, bump `version` in `ai-kit/package.json` and add a CHANGELOG
  entry. The workflow publishes the version in `package.json`, not the tag
  name.
- Tag the current tip of `main`. The Go release tool commits the Homebrew
  formula on top of the tagged commit and pushes to `main`. A tag on an older
  commit makes that push non-fast-forward, and the job fails after publishing
  the release.
- Do not move a tag after pushing it. The Go release tool creates the GitHub
  release and fails when a release already exists for the tag.

## Tag and push

```bash
git switch main && git pull
git tag fakedata/v0.1.3
git push origin fakedata/v0.1.3
```

The tag triggers `.github/workflows/<project>-release.yml`.

## What the workflows do

**ai-kit** installs dependencies with `npm ci`, builds, then runs
`npm publish --access public --provenance`. Provenance needs `id-token: write`,
which the workflow already sets.

**The Go tools** run `tools/go-release`. It builds six binaries (darwin, linux,
and windows on amd64 and arm64), archives them, writes a checksums file,
creates the GitHub release, uploads seven assets, regenerates the project
formula in `Formula/`, and commits and pushes it to `main` as
`clubmatto-bot`.

## Verify the release

Run these once the workflow is green:

```bash
gh release view fakedata/v0.1.3 --json assets --jq '.assets[].name'
git show origin/main:Formula/fakedata.rb | grep version
brew update && brew info clubmatto/vetrina/fakedata
```

The release lists six archives and one checksums file, the formula version
matches the tag, and Homebrew offers the same version. If any of the three
disagrees, treat the release as incomplete.

## When a release fails

The Go tool publishes the release before it updates the formula, so a failure
can leave a published release with a stale formula.

- **Failed before the release exists** (build or checksums): rerun the job with
  `gh run rerun <run-id>`.
- **Release exists, formula is stale**: do not rerun, because the tool fails
  when the release already exists. Bump `Formula/<project>.rb` by hand from the
  checksums in the release's `<project>_<version>_checksums.txt`, then commit
  and push.
- **The tag has to move**: delete the GitHub release, delete the tag, retag the
  new commit, and push the tag.

## The fakedata v0.1.3 failure

The fakedata release published on 2026-08-11, but the formula stayed at 0.1.2
until December. Both release runs failed: the first published the release and
its assets, then failed before the formula commit landed; the second started
two minutes later on a different commit. Nobody checked the formula, so the
drift went unnoticed for four months.

The run above is why the verification step matters. The formula update is the
part of the release that users feel, and it is the part that can fail after
everything else looks done.
