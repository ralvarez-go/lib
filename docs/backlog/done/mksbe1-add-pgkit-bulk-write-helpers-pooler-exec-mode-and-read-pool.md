---
title: Add pgkit bulk-write helpers, pooler exec mode and read-pool constructor
priority: p2
section: libs
topics:
    - postgres
    - pgkit
    - scaling
---
The PostgreSQL scaling guidance now lives in the catalogue (`skills/databases/postgres-scaling-architect`): Tier 1 bulk writes and PgBouncer transaction mode, Tier 2 read-replica routing. `go.ralva.dev/lib/db/postgres` should own those patterns instead of every consumer hand-rolling them.

Current state: `pool.go:30` `OpenPool` bounds `MaxConns`, `MinConns` and lifetimes, but exposes no `DefaultQueryExecMode` / statement-cache option for transaction-mode PgBouncer. `ctxtx.go` has `ContextDB` and `SendBatch` for RLS settings but no bulk write helper. There is no read-pool/replica wrapper. Consumers (`ralvafi`, `ralvacommerce`, `ralvapass`, etc.) repeat `pgxpool.ParseConfig` boilerplate.

Add, with tests and README/AGENTS updates: (1) a `CopyFrom` or batch-write helper for append-only tables with an explicit batch cap and documented trade-offs (`ON CONFLICT`/`RETURNING` limits); (2) a `PoolConfig` option for pgx query exec mode or statement cache so transaction-mode PgBouncer is configuration, not per-app code; (3) an explicit read-pool constructor or wrapper taking a separate replica DSN with a lag-fallback hook, without changing `OpenPool` defaults.

Coordinate with pending pgx-related items (see `4tw613`) before changing dependency versions.

Done when the helpers have unit/integration tests, README documents when to use each, and at least one consumer can replace hand-rolled pool config with pgkit.

## Resolution (2026-12-31)

- Added `PoolConfig.QueryExecMode` and `PoolConfig.StatementCacheCapacity` (`db/postgres/pool.go`), zero values keep pgx defaults; documented `pgx.QueryExecModeExec` for transaction-mode PgBouncer.
- Added `OpenReadPool`/`ReadPool`/`ReadPoolConfig`/`LagFunc`/`ReplicaLag`/`ErrReplicaLagUnknown` (`db/postgres/readpool.go`): optional replica pool, explicit `Primary()`/`Read(ctx)` routing with lag-budget fallback, `Close` only closes the replica pool; `OpenPool` defaults unchanged.
- Added `CopyRows`/`Copier`/`DefaultCopyBatchSize` (`db/postgres/copy.go`): chunked `pgx.CopyFrom` with explicit batch cap and documented COPY limits.
- Container-backed tests in `db/postgres/tests/postgres/scaling_test.go` (29 root + 21 container tests pass), golangci-lint clean, README and `CHANGELOG.md` updated. Consumer migration to the new options remains follow-up work.
