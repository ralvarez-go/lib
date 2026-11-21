# Changelog

## Unreleased

## [0.7.1] - 2026-11-21
### Added
- A runnable `ExampleDeref` and the module's LICENSE.

## [0.7.0] - 2026-11-13

### Changed

- Moved to the `lib` workspace: `go.ralva.dev/corekit/xconv` → `go.ralva.dev/lib/conv`, package
  `xconv` → `conv`. Git history is carried from the `corekit` repository.
- `saturate.go` (`Signed`, `SatInt32`, `SatUint32`) moved here from the `corekit` root: the
  vocabulary module `errkind` no longer carries arithmetic.
- The module's `go` directive is 1.27.3, matching the workspace.

## v0.6.0 and earlier

See the `corekit` repository's `CHANGELOG.md`; the history is in `git log`, and the archived
repository keeps the released tags.
