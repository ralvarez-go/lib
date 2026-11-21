# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.1] - 2026-11-21
### Added
- A runnable `ExampleNew` for `resilience/backoff` and the module's LICENSE.

## [0.5.0] - 2026-11-13

## [0.4.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/resilience` (was `go.ralvarez.dev/resilience`); every import changes. The old host keeps serving the earlier tags. Minor bump.

## [0.3.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/resilience` (was `github.com/ralvarezdev/resilience`); every import changes. Minor bump.

## [0.2.1] - 2026-10-13

- No functional changes.

## [0.2.0] - 2026-10-01

### Added

- `backoff`: `Linear` (initial, step, max, jitter; saturates instead of
  overflowing), for contention that needs spreading without compounding — CAS
  retry loops on a hot key, where an exponential curve backs off far harder
  than the collision window warrants. The zero value is usable; `Step`
  defaults to a third of `Initial`.

### Changed

- The `[Unreleased]` block that described v0.1.0 has been folded into the
  `[0.1.0]` section below; it was still open after v0.1.0 was tagged.

## [0.1.0] - 2026-09-30

### Added

- `backoff`: `Strategy`, `Exponential` (overflow-safe), `Constant`, `Jitter`
  modes (none, full, equal) with an injectable `Rand`, and the stateful
  `Backoff` with `Next`, `Reset` and `Attempts`.
- `retry`: `Do` and `DoErr` with `Policy` (`MaxAttempts`, `Backoff`,
  `Retryable`, `OnRetry`, `PerAttemptTimeout`, `Sleep`), `Permanent`, `After`
  and the typed `*Error` carrying the attempt count.
- `supervise`: `Run` with a panic firewall (`*PanicError`), restart budget
  (`MaxRestarts` / `RestartWindow`, `ErrRestartBudget`), backoff reset after a
  healthy run (`HealthyAfter`), `RestartOnExit` and `OnRestart`; and `Group` to
  supervise several functions concurrently.

[Unreleased]: https://github.com/ralvarezdev/resilience/compare/v0.2.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/resilience/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/resilience/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/ralvarezdev/resilience/compare/v0.2.0...v0.2.1
