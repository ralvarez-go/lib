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
