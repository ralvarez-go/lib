---
title: Split the test fixtures and config/viper out of the runtime modules
priority: p2
section: libs
---
"A module boundary is a dependency set" (`AGENTS.md`), but nine modules are bigger than the
package a consumer wants:

| module | consumer imports | module graph also gets |
|---|---|---|
| `db/postgres` | queries, tx helpers | `testcontainers-go` + `.../modules/postgres` (for `pgtest`) |
| `ratelimit` | `Limiter` | `testcontainers-go/modules/valkey` (for `valkeytest`) |
| `nats` | client wrapper | `nats-server/v2` |
| `config` | file-secret helpers (root is stdlib-only by design) | `viper`, `pflag`, `mapstructure` (for `viper/`) |
| `webpush` | `Notify` | `goose`, `pgx` (for `postgres/`, `migrate/`) |

It reaches consumers, not just this repo: `ralvasend/go.mod` lists
`github.com/testcontainers/testcontainers-go v0.45.0 // indirect` and
`.../modules/postgres`; six consumer repos list `nats-server`.

`term` is the same defect at a larger scale (15 direct deps), tracked separately.

### Gate
- `pgtest`, `valkeytest`, `storetest` (both copies) and `config/viper` are sibling modules.
- `ralvasend/go.mod` (and any consumer of `db/postgres` alone) no longer lists testcontainers;
  verify with `go mod graph` from a clean cache.
- No `replace`; tags cut per module.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F2.

### Landed 2026-11-20 (uncommitted note; committed as 97218e8 and 79de286)
- `db/postgres/pgtest` is `go.ralva.dev/lib/db/postgres/pgtest` v0.1.0 and
  `ratelimit/valkeytest` is `go.ralva.dev/lib/ratelimit/valkeytest` v0.1.0. Same import paths; each
  carries its own container runtime.
- The parents require them by version: `db/postgres` v0.16.0, `ratelimit` v0.10.0.
- Proof of the gate: a scratch module that imports `db/postgres` v0.16.0 and runs `go mod tidy` has
  **zero** testcontainers entries (it had two before), and builds.
- Still open: `config/viper`. Four consumer repositories import
  `go.ralva.dev/lib/config/viper` (ralvafi, ralvagym, repuestos-edge-insiders, uns-platform), so
  moving it to `go.ralva.dev/lib/config/viper` as its own module changes their import paths only in
  the require, not the code — but it needs one window across those four, and their `go.mod` pins must
  move at the same time. `outbox/storetest` and `secrets/storetest` carry no container runtime, so
  they stay where they are.

### Pushed 2026-11-20
Every commit and tag above is on the remote (`origin/main` and the six tags). What remains is
`config/viper` and it needs the four consumer repositories in one window; nothing else here is open.
