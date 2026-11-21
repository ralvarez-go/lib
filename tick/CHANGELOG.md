# Changelog
All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.4.1] - 2026-11-21
### Added
- A runnable `ExampleStart` and the module's LICENSE.

### Fixed
- `TestNoGoroutineLeak` waits for the ticker to run instead of sleeping a fixed delay, so it no
  longer flakes under load. Test-only.

## [0.4.0] - 2026-11-13
### Changed
- Moved to the `lib` workspace as `go.ralva.dev/lib/tick` (was `go.ralva.dev/tick`); package `tick` → `tick`. Git history is carried
  from the source repository.

## [0.3.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/tick` (was `go.ralvarez.dev/tick`); every import changes. The old host keeps serving the earlier tags. Minor bump.

### Added

- `tick.Every`: blocking periodic runner with drift-free ticking, optional
  immediate first run, jitter, per-run timeout, panic recovery, error and run
  hooks, and structured logging.
- `tick.Start` and `tick.Runner`: background runner with `Stop` that waits for
  the in-flight run.
- `tick.Config`, `tick.Clock`, `tick.SystemClock` and `tick.PanicError`.

## [0.2.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/tick` (was `github.com/ralvarezdev/tick`); every import changes. Minor bump.

## [0.1.1] - 2026-10-13

- No functional changes.

## [0.1.0] - 2026-09-30

### Added

- Add periodic runner with jitter, timeout, panic recovery and graceful stop

[Unreleased]: https://github.com/ralvarezdev/tick/compare/v0.1.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/tick/releases/tag/v0.1.0
[0.1.1]: https://github.com/ralvarezdev/tick/compare/v0.1.0...v0.1.1
