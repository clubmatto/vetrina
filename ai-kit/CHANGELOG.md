# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

### Fixed

- TypeScript and Go rules document the commands the projects actually use
- README: correct Node version, detection behavior, command list, and example
  output
- README: document the update model, backups, and local edits

### Changed

- Remove the duplicate `format` script
- `fetch-playwright-skills` requires an explicit version

## [0.1.1] - 2026-11-27

### Changed

- Go rules default to flat domain packages; `internal/`, `pkg/`, and `cmd/`
  only appear when a concrete need does
- Go rules: import grouping example shows stdlib, third-party, and same-module
  packages
- Editorial profile: announce the shape before the detail, name sections after
  the reader's question, and state the count behind a finding
- Editorial profile: openings address the subject instead of the piece
- Writing rules: name the actor instead of letting an abstraction do the work,
  and drop weapon and military metaphors
- Marketing profile: examples use Guido 1.4 copy

## [0.1.0] - 2026-11-09

### Added

- Writing profiles: general `writing.md` plus `writing-technical.md`,
  `writing-editorial.md`, and `writing-marketing.md`

### Changed

- `writing.md` now holds only universal rules and routes to the profile that
  matches the task
- AGENTS.md templates point to the writing router instead of a single rule
- Website copy and README describe the writing profiles

## [0.0.11] - 2026-09-01

### Added

- Writing rule: progressive disclosure, active voice, and concise phrasing for all projects
- Writing & Docs reference in both AGENTS.md templates

### Changed

- Go rules: documented `make ci` as the aggregate check gate

## [0.0.10] - 2026-07-28

### Added

- Comprehensive README with badges, TOC, guides, and project tree
- Theme-aware demo GIFs for dark/light mode
- Smart Updates feature tab and demo on the website
- Go rules: semaphore pattern, Makefile conventions, templ/sqlc commands

### Changed

- Simplified single-repo AGENTS.md template
- Updated dependencies to latest compatible versions
- Regenerated all demo recordings
- Go rules: modernized all code examples (charmbracelet/log, go 1.24)
- Go rules: improved error handling section (%w best practices, CLI pattern)
- Go rules: flexible project structure guidance (flat vs layered)

### Removed

- Removed MiniMax AI integration (image-gen skill and MCP config)

## [0.0.4] - 2026-04-16

### Fixed

- Upgrade npm and add provenance for trusted publishing

## [0.0.3] - 2026-04-16

### Added

- Added prompt to ask user if unrelated changes should be included before committing

## [0.0.1] - 2026-02-21

### Added

- Initial release
