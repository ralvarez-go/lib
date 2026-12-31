# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- `PoolConfig.QueryExecMode` and `PoolConfig.StatementCacheCapacity` so callers can configure pgx for transaction-mode poolers (for example `pgx.QueryExecModeExec` behind PgBouncer) without hand-rolling `pgxpool.ParseConfig`. Zero values keep pgx's defaults.
- `ReadPool`, `ReadPoolConfig`, `LagFunc`, `ReplicaLag`, `ErrReplicaLagUnknown` and `OpenReadPool`: explicit read routing to an optional replica pool with a lag-budget fallback hook to the primary. `Close` releases only the replica pool; the caller owns the primary. No change to `OpenPool` defaults.
- `CopyRows`, `Copier` and `DefaultCopyBatchSize`: chunked `pgx.CopyFrom` bulk appends with an explicit batch cap; each batch is a separate COPY and commits independently unless the caller wraps it in a transaction.

## [0.16.3] - 2026-11-22
### Changed
- The container-backed tests moved out to `db/postgres/tests/{postgres,idempotency,migrate,metrics}`, so
  `go.mod` no longer requires `db/postgres/pgtest` and a consumer's module graph no longer reaches
  testcontainers or the Docker client. No API change.

## [0.16.2] - 2026-11-21
### Changed
- goose v3.30.1 (was v3.29.0) and `http/rest` v0.21.2, with puddle v2.2.4 and interpolate v0.2.0 in
  the transitive graph. No API change.

## [0.16.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`postgres: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.16.0] - 2026-11-20
### Changed
- **Breaking:** `pgtest` is its own module, `go.ralva.dev/lib/db/postgres/pgtest` v0.1.0. The import
  path is unchanged, but a module that uses the container fixture must require it. This module no
  longer needs a container runtime to build its packages.


## [0.15.0] - 2026-11-20

### Changed
- `pgx` moves to 5.13.0. The hold at 5.11 existed because `identity/v3` v3.4.0 did not implement
  `pgx.BatchResults.Tx`; v3.5.1 does, and `outbox` and `webpush` were already on 5.13, so the estate
  is one pgx version again (backlog `4tw613`).

## [0.14.1] - 2026-11-13

### Changed
- `pgx` is held at 5.11.0: pgx 5.12 added `Tx()` to `pgx.BatchResults`, and the
  published `identity/v3` v3.4.0 does not implement it (backlog `4tw613`).

## [0.14.0] - 2026-11-13

### Changed
- **Breaking:** the module path is `go.ralva.dev/lib/db/postgres` (was `go.ralva.dev/pgkit`);
  every import changes.

## [0.13.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/pgkit` (was `go.ralvarez.dev/pgkit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.12.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/pgkit` (was `github.com/ralvarezdev/pgkit`); every import changes. Minor bump.

## [0.11.0] - 2026-10-28

### Added

- `Setting`, `BatchSender` and `ErrNoBatchSender`: transaction-local database settings for a context. `NewContextDB(db, settings...)`
  runs a call made outside a transaction in an implicit one that first applies each setting with
  `set_config(name, value, true)`, in the same round trip (the settings and the statement go in one batch, so `db` must
  be a `BatchSender`, as `*pgxpool.Pool` is). `NewTransactor(b, settings...)` applies them right after `Begin`.
  Together they let row-level security read `current_setting('app.pool_id', true)` on every statement with nothing
  carried over to the next use of a pooled connection. A setting that returns `ok=false` is skipped, so a policy on
  an unset parameter sees no rows.

### Notes

- Additive: without settings, `NewContextDB(db)` and `NewTransactor(b)` behave as in 0.10.0.
- With settings, `ContextDB`'s `db` must implement `BatchSender` (`*pgxpool.Pool` and `*pgx.Conn` do); otherwise a call
  outside a transaction returns `ErrNoBatchSender`. Inside a transaction opened by `Transactor.WithinTx` the settings
  were applied when it began.
- Settings are transaction-local (`set_config(..., true)`), so they work behind a transaction-pooling proxy and never
  outlive the call on a pooled connection.

## [0.10.0] - 2026-10-28

### Added

- `WithTx`, `TxFromContext`, `DBTX`, `ContextDB` and `Transactor`: a transaction carried by the context. `ContextDB`
  sends each query to the transaction in the context, or to the pool when there is none, so a sqlc `Queries` built
  over it joins a `Transactor.WithinTx` with no per-method change. `WithinTx` joins a transaction already in the
  context (no savepoint), commits at the outermost call and rolls back on an error or a panic. Mechanism of
  identity's ADR 0006.
- `DBTX`, the query surface a sqlc-generated `Queries` needs (`Exec`, `Query`, `QueryRow`), satisfied by
  `*pgxpool.Pool`, `*pgx.Conn`, `pgx.Tx` and `ContextDB`.

### Notes

- Additive: no existing API changed. A store built over the raw pool keeps working; it only cannot join a
  `WithinTx`.
- The transaction in the context is bound to one connection: hand the context given to the `WithinTx` closure only to
  code that runs inside it, never to a goroutine that outlives it.
- `NewTransactor(b)` takes any `Beginner` (`*pgxpool.Pool` or `*pgx.Conn`). Pass the same pool to `NewContextDB` and
  `NewTransactor`, or the stores and the transaction will not share a connection.

## [0.9.0] - 2026-10-19

### Added

- `MapErr(err, op)` — maps `pgx.ErrNoRows` to a `corekit.KindNotFound` error and
  a unique violation (23505) to `corekit.KindConflict`, wrapping anything else
  with `op`.

### Deprecated

- `OptDate`, `DatePtr`, `DateVal`, `OptUUIDOf` and `UUIDPtr`: no caller in the
  workspace. Build or read the `pgtype.Date` / `pgtype.UUID` directly; removal in
  the next major.

## [0.8.0] - 2026-10-13

### Added

- Add `MapErr`, mapping driver errors to `corekit` kinds.

## [0.7.4] - 2026-10-13

### Changed

- Require restkit v0.13.3.

## [0.7.3] - 2026-10-13

### Changed

- Require restkit v0.13.2.

## [0.7.2] - 2026-10-13

### Fixed

- Restore `idempotency.Store.RunCleanup`, dropped by mistake when the
  `deadcode` gate removed API that no test exercised. A test now covers it, so
  the gate keeps it.

## [0.7.1] - 2026-10-13

### Changed

- `pgerr.HasCode` classifies a `*pgconn.PgError` with `errors.AsType` instead
  of `errors.As` over a pre-declared target.

## [0.7.0] - 2026-09-30

### Added

- `pgerr.IsRestrictViolation`, completing the predicates for the existing
  `pgerr.RestrictViolation` (23001) constant.
- `pgkit.Date`, `pgkit.OptDate`, `pgkit.DatePtr` and `pgkit.DateVal`:
  `pgtype.Date` conversion helpers.

### Changed

- Bump the `restkit` requirement to v0.10.0.

## [0.6.1] - 2026-09-30

### Changed

- Require Go 1.27.1 and golangci-lint 2.14.0.

## [0.6.0] - 2026-09-30

### Added

- `pgerr`: classify Postgres errors by SQLSTATE.
- `RunInSQLTx` for `database/sql`.
- Typed-UUID helpers `UUIDOf`, `OptUUIDOf` and `UUIDPtr`.

### Changed

- `pgtest` defaults `Image` to `postgres:18-alpine`.

## [0.5.0] - 2026-09-29

### Added

- `pgmetrics`: export pgx pool statistics as Prometheus metrics.
- `pgtest` `Extensions` and `NewDB`.

## [0.4.0] - 2026-09-29

### Added

- `idempotency` ships its schema as an embedded goose migration.

## [0.3.0] - 2026-09-29

### Added

- `migrate`, `pgtest.Start` and the nullable-value helpers.

## [0.2.1] - 2026-09-29

### Changed

- Bump moby/go-archive to v0.3.0.

## [0.2.0] - 2026-09-29

### Changed

- `idempotency` uses the shared restkit contract.

## [0.1.0] - 2026-09-29

### Added

- Conversion helpers, `pgtest` container helper, `RunInTx` and the
  idempotency store.

[Unreleased]: https://github.com/ralvarezdev/pgkit/compare/v0.9.0...HEAD
[0.1.0]: https://github.com/ralvarezdev/pgkit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/pgkit/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/ralvarezdev/pgkit/compare/v0.2.0...v0.2.1
[0.3.0]: https://github.com/ralvarezdev/pgkit/compare/v0.2.1...v0.3.0
[0.4.0]: https://github.com/ralvarezdev/pgkit/compare/v0.3.0...v0.4.0
[0.5.0]: https://github.com/ralvarezdev/pgkit/compare/v0.4.0...v0.5.0
[0.6.0]: https://github.com/ralvarezdev/pgkit/compare/v0.5.0...v0.6.0
[0.6.1]: https://github.com/ralvarezdev/pgkit/compare/v0.6.0...v0.6.1
[0.7.0]: https://github.com/ralvarezdev/pgkit/compare/v0.6.1...v0.7.0
[0.7.1]: https://github.com/ralvarezdev/pgkit/compare/v0.7.0...v0.7.1
[0.7.2]: https://github.com/ralvarezdev/pgkit/compare/v0.7.1...v0.7.2
[0.7.3]: https://github.com/ralvarezdev/pgkit/compare/v0.7.2...v0.7.3
[0.7.4]: https://github.com/ralvarezdev/pgkit/compare/v0.7.3...v0.7.4
[0.8.0]: https://github.com/ralvarezdev/pgkit/compare/v0.7.4...v0.8.0
[0.9.0]: https://github.com/ralvarezdev/pgkit/compare/v0.8.0...v0.9.0
[0.10.0]: https://github.com/ralvarezdev/pgkit/compare/v0.9.0...v0.10.0
[0.11.0]: https://github.com/ralvarezdev/pgkit/compare/v0.10.0...v0.11.0
