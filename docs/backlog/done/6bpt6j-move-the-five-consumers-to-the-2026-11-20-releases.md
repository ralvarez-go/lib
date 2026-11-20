---
title: Move the five consumers to the 2026-11-20 releases
priority: p1
section: consumers
---
The five consumer repositories (and the two submodules inside them) pinned the releases from before the
2026-11-20 work: db/postgres v0.14.1, outbox v0.6.0, ratelimit v0.9.0, webpush v0.9.0, config v0.5.1.
The pgx split existed in all of them until they bumped.

### Done 2026-11-20
| repo | commit | submodules |
|---|---|---|
| `repuestos-edge-insiders` | `af1be8b` | — |
| `ralvafi` | `f4118a5` | — |
| `ralvagym` | `a9e96ce` | — |
| `ralvasend` | `bf7189f`, `daabffa` | `client/` |
| `ralvapass` | `ffeaa31` | `client/`, `flows/` |

### Verification
- Every direct `go.ralva.dev/lib` pin matches the latest tag (checked against `git tag --list`, not a
  hand-written table): 0 behind.
- `go list -m all`: one selected version per module path; 0 duplicates.
- 0 `replace` directives, no `vendor/` tree, no retired `*kit` import path.
- `go build ./...` green in all five.
- Split modules adopted where imported: `config/viper` (ralvafi, ralvagym, repuestos-edge),
  `db/postgres/pgtest` (ralvafi, ralvapass, ralvasend), `ratelimit/valkeytest` transitively.

### Known, deliberate
`ralvasend` selects `lib/ratelimit` v0.9.0 through `identity/v3 v3.6.0`. It does not import the
package, so a direct require would be unused; it upgrades when identity bumps. Not duplication: one
copy, one version.

### Not touched
Unrelated working trees stayed untouched: only `go.mod`/`go.sum` were staged in each repository.
