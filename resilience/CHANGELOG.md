# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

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
