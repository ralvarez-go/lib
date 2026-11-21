# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.4.2] - 2026-11-21
### Changed
- goose v3.30.1 (was v3.30.0), with interpolate v0.2.0, libc v1.82.9 and memory v1.13.0 in the
  transitive graph. No API change.

## [0.4.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`sqlite: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.4.0] - 2026-11-13

## [0.3.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/sqlitekit` (was `go.ralvarez.dev/sqlitekit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

## [0.2.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/sqlitekit` (was `github.com/ralvarezdev/sqlitekit`); every import changes. Minor bump.

## [0.1.1] - 2026-10-13

- No functional changes.

## [0.1.0] - 2026-09-30

### Added

- Add `Open`, `OpenMemory`, `DSN` and the `goose` migrate subpackage.

[Unreleased]: https://github.com/ralvarezdev/sqlitekit/compare/v0.1.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/sqlitekit/releases/tag/v0.1.0
[0.1.1]: https://github.com/ralvarezdev/sqlitekit/compare/v0.1.0...v0.1.1
