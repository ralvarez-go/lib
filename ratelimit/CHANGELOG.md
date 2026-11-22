# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.10.1] - 2026-11-22
### Changed
- The container-backed tests of `ratelimit/valkey` moved to `ratelimit/tests/valkey`, so `go.mod` no
  longer requires `ratelimit/valkeytest` and a consumer's module graph no longer reaches testcontainers
  or the Docker client. No API change.
### Removed
- `TestParseResult_ResetOptional`: it exercised the unexported `parseResult` against a live server, so
  it could not move with the others. The reset field it covered is asserted through `Allow` by the
  limiter tests; only the tolerance of a three-element or malformed reply is no longer tested.

## [0.10.0] - 2026-11-20
### Changed
- **Breaking:** `valkeytest` is its own module, `go.ralva.dev/lib/ratelimit/valkeytest` v0.1.0. The
  import path is unchanged; require it where the fixture is used.
- `valkey-go` moves to v1.0.80.


## [0.9.0] - 2026-11-13

## [0.8.0] - 2026-11-07

### Added

- `FailOpen(l, onError)` and `FailClosed(l, onError)`: one wrapper (`FailPolicyLimiter`) with the failure policy as its only difference, instead of every consumer repeating the same branch. On a limiter error both call `onError`; `FailOpen` then returns an allowed `Result` with the new `Degraded` flag and a nil error, `FailClosed` returns an error matching the new `ErrLimiterUnavailable` so a caller can answer 503 rather than 429. Both keep the wrapped limiter's `Refund` and `Policy`.
- `Result.Degraded`: set when a `FailOpen` wrapper allowed a call without a decision, so a caller can skip the refund and the quota headers.
- `PerWindow(n, window)`: the `Config` for "n requests per window" (`Burst` n, `Rate` n/window), for quotas such as "3 mails per hour".

### Changed
- **Breaking:** the module path is `go.ralva.dev/ratelimit` (was `go.ralvarez.dev/ratelimit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- Centralize the Valkey key namespace

### Fixed

- `Config.Policy` rounds the window to the nearest nanosecond instead of truncating it, so a rate derived from a window (`PerWindow(3, time.Hour)`) reports that window back instead of one nanosecond short.

## [0.7.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/ratelimit` (was `github.com/ralvarezdev/ratelimit`); every import changes. Minor bump.

## [0.5.3] - 2026-10-13

- No functional changes.

## [0.5.2] - 2026-10-13

### Changed

- `memory`'s refill test runs under `testing/synctest`, so it no longer sleeps
  on the wall clock.

## [0.5.1] - 2026-10-13

### Changed

- Use the standard library `uuid` package (Go 1.27) in place of
  `github.com/google/uuid`; the valkey tests mint v4 ids. The dependency is
  now only indirect, through `valkeytest`.

## [0.5.0] - 2026-10-11
### Added

- `ratelimit.Refunder`, an optional capability that gives back a token `Allow`
  spent (a 304 to a conditional GET should not cost budget). Implemented by
  `memory.Limiter`, `valkey.Limiter` and `valkey.GCRALimiter`; capped at the
  burst, a no-op for a key with no bucket.

## [0.4.0] - 2026-09-30

### Added

- `Result.Limit` (bucket capacity) and `Result.Reset` (time until the bucket
  is fully replenished); zero means unknown.
- `ratelimit.Policy{Quota, Window}` and `Config.Policy()`.
- `Policy()` accessor on `memory.Limiter`, `valkey.Limiter` and
  `valkey.GCRALimiter`.

### Changed

- The token-bucket and GCRA Lua scripts return a fourth reply element (reset
  seconds). The parser still accepts the old three-element reply and ignores a
  malformed fourth element.

## [0.3.2] - 2026-09-30

### Changed

- Require Go 1.27.1 and golangci-lint 2.14.0; fix remaining lint findings.

## [0.3.1] - 2026-09-30

### Fixed

- `memory`: evict idle keys lazily so the bucket map stays bounded.
- `valkey`: share one reply parser between the token-bucket and GCRA limiters.

## [0.3.0] - 2026-09-29

### Added

- `valkeytest`: throwaway Valkey container helper for tests.

## [0.2.1] - 2026-09-29

### Changed

- Bump `x/crypto` and `moby/go-archive`; normalize line endings to LF; add a
  manual-dispatch CI workflow; let `task tag` run unattended.

## [0.2.0] - 2026-07-17

### Added

- `valkey.GCRALimiter`, a GCRA-based distributed limiter, and the algorithm
  trade-off evaluation docs.

## [0.1.0] - 2026-07-17

### Added

- Initial release: `Limiter` port, `Config`/`Result`, token-bucket Valkey
  adapter (atomic Lua) and in-memory fallback.

[Unreleased]: https://github.com/ralvarezdev/ratelimit/compare/v0.5.3...HEAD
[0.1.0]: https://github.com/ralvarezdev/ratelimit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/ratelimit/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/ralvarezdev/ratelimit/compare/v0.2.0...v0.2.1
[0.3.0]: https://github.com/ralvarezdev/ratelimit/compare/v0.2.1...v0.3.0
[0.3.1]: https://github.com/ralvarezdev/ratelimit/compare/v0.3.0...v0.3.1
[0.3.2]: https://github.com/ralvarezdev/ratelimit/compare/v0.3.1...v0.3.2
[0.4.0]: https://github.com/ralvarezdev/ratelimit/compare/v0.3.2...v0.4.0
[0.5.0]: https://github.com/ralvarezdev/ratelimit/compare/v0.4.0...v0.5.0
[0.5.1]: https://github.com/ralvarezdev/ratelimit/compare/v0.5.0...v0.5.1
[0.5.2]: https://github.com/ralvarezdev/ratelimit/compare/v0.5.1...v0.5.2
[0.5.3]: https://github.com/ralvarezdev/ratelimit/compare/v0.5.2...v0.5.3
