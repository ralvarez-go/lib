---
title: db/postgres and ratelimit pull their test modules into every consumer
priority: p2
section: libs
---
`db/postgres/go.mod` requires `go.ralva.dev/lib/db/postgres/pgtest` directly, and `ratelimit/go.mod`
requires `ratelimit/valkeytest`. Both are imported only from `_test.go` files (`sqltx_test.go`,
`tx_test.go`, `idempotency/*_test.go`, `migrate/*_test.go`, `metrics/*_test.go`, and
`ratelimit/valkey/main_test.go`), but a direct require is in the module graph, so every consumer of
`db/postgres` or `ratelimit` downloads testcontainers and the Docker client even when it never runs
a container.

That contradicts the rule these modules exist to enforce: an adapter owns its dependency, and a
consumer that skips it does not link it.

Options:
1. Move the container-backed tests into a separate module under the same tree
   (`db/postgres/tests`, `ratelimit/tests`) that requires the parent, so the parent no longer
   requires the test helper.
2. Keep the tests and accept the graph weight, recording the reason in each module's README.
3. Inline the small part of `pgtest` the tests need and keep the public helper a separate module.

Option 1 keeps `pgtest` public and the parent clean.

Exit: `go mod graph` for `db/postgres` and `ratelimit` no longer reaches testcontainers; the
container tests still run under `task test` and are skipped by `task test:short`.

### Analysis 2026-11-21
The six postgres files that import `pgtest` are `sqltx_test.go`, `tx_test.go`,
`idempotency/{migrations,idempotency}_test.go`, `migrate/migrate_test.go` and
`metrics/pgmetrics_test.go`; the one in `ratelimit` is `valkey/main_test.go`. `pgtest` and
`valkeytest` are standalone modules (no require on their parents), so moving the tests out of the
parents removes the require with no module cycle.

The cost is structural: the moved files are external test packages of four different packages
(`postgres_test`, `idempotency_test`, `migrate_test`, `metrics_test`), and a single test module
holding them all needs one subdirectory per package to keep the package name matching its directory
(the archtest rule). That is a new module tree (`db/postgres/tests/<package>/`) plus the same for
`ratelimit`, not a file move.

Until then, the cost is module-graph weight, not linked code: a consumer downloads the testcontainers
dependencies and carries them in `go.sum`, but the binary links none of them.

### Closed 2026-11-22
Option 1, as analysed. `db/postgres` 0.16.3 and `ratelimit` 0.10.1 no longer require `pgtest` or
`valkeytest`; the tests moved to `db/postgres/tests/{postgres,idempotency,migrate,metrics}` and
`ratelimit/tests/valkey` (commit `30afe3d`). Checked from a throwaway cache with a consumer importing
`db/postgres` and `ratelimit/valkey`: `go mod graph` and `go.sum` hold no testcontainers or Docker
entry, and `go mod tidy` downloads neither. Container tests still run under `task test` (31 + 24 +
11 + 14 s for the postgres four, 16 tests for valkey) and skip under `-short`.

Two things the move cost: `valkey/result_test.go` is gone (it called the unexported `parseResult`
against a live server; the three-element and malformed-reset tolerance is untested, recorded in the
changelog), and the release scripts and the licence gate now skip any `<module>/tests/<name>` module.
