# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.3.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/protokit` (was `go.ralvarez.dev/protokit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.2.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/protokit` (was `github.com/ralvarezdev/protokit`); every import changes. Minor bump.

## [0.1.0] - 2026-10-15

### Added

- Add shared proto contract module

[Unreleased]: https://github.com/ralvarezdev/protokit/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/ralvarezdev/protokit/releases/tag/v0.1.0
