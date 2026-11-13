---
title: Hold pgx at 5.11 until identity implements BatchResults.Tx
priority: p1
section: libs
---
pgx v5.12 added `Tx()` to `pgx.BatchResults`. The published `identity/v3` v3.4.0 implements the
interface without it, so any graph that resolves 5.12 or newer fails inside identity's Postgres
store:

    cannot use errorBatchResults{…} as pgx.BatchResults value: missing method Tx

The source repository had an unreleased bump to 5.13, so the graft carried it. Nothing in the
workspace uses the newer API: `db/postgres` is held at v5.11.0 (tag `db/postgres/v0.14.1`).

Still to do, in this order:

1. `outbox` and `webpush` require the published `db/postgres v0.14.0` (pgx 5.13). Once v0.14.1 is on
   the remote, bump them to it and hold their pgx at 5.11.0; tag `outbox/v0.6.1`, `webpush/v0.9.1`.
2. Fix `identity/v3` — `func (r errorBatchResults) Tx() …` — and release it, then the workspace and
   the apps can move to pgx 5.12+.

Gate: a consumer that requires identity v3.4.0 and `go.ralva.dev/lib/db/postgres` builds.
