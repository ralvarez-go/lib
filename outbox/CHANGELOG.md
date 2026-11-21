# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.6.2] - 2026-11-21
### Added
- A runnable `ExampleNewEvent`.

### Changed
- `go.ralva.dev/lib/db/postgres` v0.16.1 (was v0.15.0), with `db/postgres/pgtest` v0.1.0 for the
  tests.

## [0.6.1] - 2026-11-20
### Changed
- `db/postgres` v0.15.0: one pgx (5.13) across the estate. No API change.

## [0.6.0] - 2026-11-13

## [0.5.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/outbox` (was `go.ralvarez.dev/outbox`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.2.0] - 2026-11-01

Found while moving the notifier's event relay onto the kit; no breaking changes.

### Added

- `Delay(attempts, base, limit)` and `Jitter(delay, rand)`: the two halves of `Backoff`,
  exported because `Delay` is the unjittered schedule an operator console shows (the
  notifier's console lists it), which `Backoff` could only give with a pinned `rand`.
  `Backoff` is now `Jitter(Delay(...))` and returns the same values.

- `Relay.Prune(ctx)`: the purge `Run` schedules, exported and returning how many events it
  removed, so a caller can trigger it or report it.

### Changed

- `Relay.Run` follows a full batch with another pass at once, so a backlog drains
  without waiting out `Interval`; a pass that publishes less than `Batch` ends the run
  until the next tick. Found while reading the notifier's relay, which already did this.

## [0.1.0] - 2026-11-01

First release: the **Relay** half of the design in identity's
`docs/designs/2026-10-31-outbox-and-notifier-libraries.md` (ADR 0003). The job
Queue is specified there and deliberately not shipped. Module path
`go.ralva.dev/outbox`; Go 1.27.1.

### Added

#### Core (`outbox`)

- `Event`: one fact to announce (`ID`, `Type`, `AggregateID`, `Payload`,
  `OccurredAt`, `Tries`). The kit never interprets `Payload`. `ID` is text so
  every adapter accepts the same ids.
- `NewEvent(typ, aggregateID, payload, at)`: builds an event and mints a UUID v7
  id whose first 48 bits are the Unix milliseconds of `at`, so ids sort by time.
- `ParkedEvent` and `Backlog` (`Oldest`, `Unpublished`, `Parked`): the read models
  for an operator console and for metrics.
- Ports:
  - `Store`: `Claim`, `MarkPublished`, `Reschedule`, `Park`, `Parked`,
    `RetryParked`, `Backlog`, `Prune`. `Claim` returns at most one event per
    aggregate and none while an earlier event of that aggregate is unpublished
    (parked ones included). Events without an `AggregateID` are independent.
    `Reschedule` and `Park` count a failed try; `RetryParked` resets the count.
  - `Writer`: `Append` in the caller's transaction. Appending an id that already
    exists is a no-op, so a retried transaction cannot announce twice.
  - `Sink`: `Publish` one event; it must tolerate a repeat, and consumers dedupe
    on `Event.ID`.
  - `Transactor`: the driver-free `WithinTx` port of ADR 0006; `pgkit.Transactor`
    satisfies it.
- `Relay`, `NewRelay`, `RelayConfig`, `RelayPass`:
  - `Pass` claims one batch and publishes it in order. A transient sink failure
    stops the batch: the failed event is rescheduled with backoff and the rest
    keep their lease, uncharged. A failure wrapping `Permanent` is retried at the
    normal backoff until `ParkAfter` tries, then parked; the batch carries on,
    because it holds one event per aggregate. A publish that succeeds but cannot
    be marked stops the batch (the sink dedupes on the id after the lease).
    On shutdown mid-pass nothing is rescheduled; the lease expires.
  - `Run` is two `tick.Every` jobs, one for passes (every `Interval`, immediate
    first run) and one for pruning published events older than `Retention`. It
    returns nil when the context ends and an error at once for an invalid
    interval.
  - `RelayConfig` (zero value usable): `Logger`, `Now`, `Rand`, `OnPass`,
    `Interval` (1 s), `Batch` (100), `Lease` (1 min), `Retention` (7 days),
    `PruneEvery` (1 h), `ParkAfter` (3), `BackoffBase` (1 s), `BackoffMax`
    (1 min), `MaxReason` (1024 bytes).
  - The reason stored when parking is the sink's error text made valid UTF-8,
    stripped of NUL bytes (Postgres `text` rejects them) and cut to `MaxReason`.
  - Logs carry event ids and types, never the payload.
- `Backoff(attempts, base, limit, rand)`: exponential delay (base, 2x, 4x, ...)
  capped at `limit`, with equal jitter (the lower half fixed, a random share of
  the upper half), so the result never exceeds `limit`. `rand` is clamped to
  [0, 1]; attempts below 1 count as the first. One copy of what the notifier worker,
  its event relay and both `auditbus` copies each wrote.
- `Permanent(err)` and `IsPermanent(err)`: mark a failure no retry can fix.
  `IsPermanent` also recognises any error in the chain with an `IsPermanent() bool`
  method, the convention the `email` and `webpush` libraries use. `Permanent(nil)`
  is nil.
- `ErrNotInTx` (an `Append` with no transaction in the context) and `ErrNotFound`
  (settling an unknown id).

#### Postgres adapter (`outbox/postgres`)

- `Store` (implements `outbox.Store` and `outbox.Writer`) over `pgkit.DBTX`;
  `Append` joins the transaction carried by the context (`pgkit.WithTx`) and
  inserts a whole call in one statement, in order.
- Embedded goose migration `00001_create_outbox_events.sql` (`Migrations`,
  `MigrationsDir`, `SchemaVersionTable` = `outbox_schema_version`, so the kit's
  history stays apart from the consumer's). Table `outbox_events`, with a partial
  index on unpublished events per aggregate and one on published events for prune.
- `Claim` selects the first unpublished event of each aggregate, keeps those that
  are due and not parked, locks them with `FOR UPDATE SKIP LOCKED`, rechecks the
  conditions on the locked row and pushes `next_attempt_at` out by the lease, in
  a single statement. Several relays are safe; a test with six concurrent claimers
  asserts no event is leased twice.
- Events of one aggregate are ordered by insert `seq`. Callers that can append for
  the same aggregate from concurrent transactions must serialize them.

#### In-memory adapter (`outbox/memory`)

- `Store` implements `Store`, `Writer` and `Transactor` for tests and
  single-process use. Unlike a bare pass-through it is transactional: `WithinTx`
  stages appends and commits them only when the callback returns nil, so rollback
  and `ErrNotInTx` hold in a consumer's tests too. Nested calls join the outer
  transaction. State is lost when the process ends.

#### Conformance suite (`outbox/storetest`)

- `Run(t, newFixture)` asserts for any adapter: append round-trip, `ErrNotInTx`,
  rollback, append idempotency, claim limit and order, leases (including that an
  expired lease is not a failed try), one-at-a-time order per aggregate,
  independence of events without an aggregate, `Reschedule` counting tries, a
  parked event blocking its aggregate until `RetryParked`, backlog counts, prune
  limits and age, and `ErrNotFound` on unknown ids. A consumer with its own table
  implements `Store` and `Writer` and runs it.

#### Tooling

- Taskfile, mise pins, golangci-lint (with a doc-comment check), betteralign,
  Trivy, GitHub Actions workflow and `act` profile, copied from `tick`.
- rsk manifest with `rsk-guide`, `repo-tooling-architect` and `go-architect`
  pinned, and `event-driven-architect`, `sql-architect`, `hexagonal-arch` and
  `tdd` installed.

### Notes

- Deliberately not shipped: the Queue (claim/lease/finish for work to be done),
  the NATS dispatcher, a configurable table name, and an `outboxtest` helper
  package (the `memory` adapter serves consumers' tests).
- The root package imports the standard library and `go.ralva.dev/tick` only.
  The `postgres` package pulls in `pgx` and `go.ralva.dev/pgkit`.

[Unreleased]: https://github.com/ralvarez-go/outbox/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/ralvarez-go/outbox/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/ralvarez-go/outbox/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/ralvarez-go/outbox/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/ralvarez-go/outbox/releases/tag/v0.1.0
