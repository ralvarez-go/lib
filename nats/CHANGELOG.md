# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.7.2] - 2026-11-21
### Changed
- `github.com/nats-io/nats.go` v1.56.0 (was v1.55.0).

### Fixed
- `ExampleDial` closes the connection before a possible `log.Fatal`, which skips deferred calls.

## [0.7.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`nats: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.7.0] - 2026-11-14

### Added

- `NewKV`/`KV`: a bucket wrapper that retries transient NATS failures
  (`ErrConnectionClosed`, `ErrConnectionReconnecting`, `ErrTimeout`,
  `ErrNoServers`) with bounded exponential backoff and structured logs, leaving
  permanent errors (missing key, missing bucket, canceled context) untouched.
  Backlog `v4jswk`.

## [0.6.0] - 2026-11-13

### Changed
- **Breaking:** the module path is `go.ralva.dev/lib/nats` (was `go.ralva.dev/natskit`);
  every import changes.

## [0.5.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/natskit` (was `go.ralvarez.dev/natskit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

## [0.4.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/natskit` (was `github.com/ralvarezdev/natskit`); every import changes. Minor bump.

## [0.3.1] - 2026-10-19

### Fixed

- `RunSingleton`: a holder that could not renew its lease could keep running the job for a few seconds
  after the lease had expired, overlapping the next elected replica (it noticed only at the first renewal
  tick past two thirds of the lease, then waited out the failed request). The job's context is now canceled
  a sixth of the lease before the lease can expire, counted from before the last renewal was sent, and a
  renewal is abandoned once that point passes. The job must wind down within that margin.
- `Client.Pending` raced with `Consume` (`go test -race`): it called `Info` on the consumer handle, which
  writes a cached field that `Messages` reads without a lock. It now reads the backlog through a fresh handle
  of the same consumer. Do not call `Info` on a handle a `Consume` loop uses; read the live info with
  `js.Consumer(ctx, stream, name)` instead.

## [0.3.0] - 2026-10-17

### Added

- `Config.InboxPrefix`: the client's reply inbox defaults to `_INBOX.<User>` (the library default when no user is
  set), so a user's permissions can be limited to its own replies. A user or prefix that is not a plain subject
  (a wildcard, a space, an empty token) is refused at `Dial`.
- An async error handler: a permission violation is logged and counted in `<ns>_nats_permission_violations_total`
  (the refused call itself only times out); other async errors are logged at warn.
- Isolation tests that prove what a per-app user can and cannot do on a shared account.

### Changed

- A user whose permissions allow only `_INBOX.>` keeps working. A user restricted to a different inbox must set
  `InboxPrefix` to match; the default is now the per-user prefix.

## [0.2.1] - 2026-10-17

### Changed

- The singleton metrics are labeled `task`, not `job`: `job` is Prometheus' own target label and a scrape
  would have renamed it to `exported_job`. No release has been deployed with the old label.

## [0.2.0] - 2026-10-17

### Added

- `EnsureLockBucket` and `RunSingleton`: run a job on one replica at a time with a lease in a JetStream
  key-value bucket (create to acquire, compare-and-set to renew every third, delete to release; the job's
  context is canceled when the lease is lost).
- Metrics `<ns>_nats_singleton_leader` and `<ns>_nats_singleton_lease_lost_total`.

## [0.1.0] - 2026-10-17

### Added

- `Dial`, `Client`, `Config`: an authenticated connection with the password read from a file.
- `EnsureStream`, `EnsureConsumer`, `Pending`: idempotent setup and backlog gauges.
- `Publish`: dedupe message id, bounded wait for the server's acknowledgement.
- `Consume` with `Handler` and `Disposition` (`Ack`, `Nak`, `Term`, `Leave`): a bounded pull loop that
  reopens a failed iterator.
- `Run`: workers with a drain timeout; handler context outlives shutdown.
- `WatchMaxDeliver`: max-delivery advisories.
- `NewMetrics`: `<namespace>_nats_*` instruments.

[Unreleased]: https://github.com/ralvarezdev/natskit/compare/v0.3.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/natskit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/natskit/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/ralvarezdev/natskit/compare/v0.2.0...v0.2.1
[0.3.0]: https://github.com/ralvarezdev/natskit/compare/v0.2.1...v0.3.0
[0.3.1]: https://github.com/ralvarezdev/natskit/compare/v0.3.0...v0.3.1
