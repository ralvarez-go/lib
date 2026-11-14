---
title: Rewrite the consumer repositories in one window
priority: p1
section: consumers
---
Twelve repositories require a house module; the per-project lists, the `corekit` split order and the
worktrees to skip are in the design's "Consumers to rewrite" section. Do it in one window: a
half-migrated graph is worse than either state.

- `ralvafi` (23 modules, the widest), `ralvafi/shell` (1), `ralvagym` (20), `ralvapass` (17),
  `ralvasend` (13), `repuestos-edge-insiders` (13), `ralvadocket` (8), `autoreports` (5),
  `autobacklog` (5), `ralvaskills` (3), `identity` (7), `notifier` (7).
- Longest path first: `go.ralva.dev/corekit/xconv` -> `go.ralva.dev/lib/conv` before
  `go.ralva.dev/corekit` -> `go.ralva.dev/lib/errkind`, or the root rule swallows the subpackage.
- Skip `ralvapass.rename`, `ralvasend.rename` and the `ralvadocket.wt/*` worktrees.

Gate: `task lint test` green in every rewritten repository.

### Ready to run

`scripts/rewrite-consumers.sh` does the mechanical part: dry run by default, `--apply` writes, and it
aliases ours as `<name>lib` when the new name is taken in a file (`ginlib`, `mcpserverlib`). A dry run
over the twelve consumers reports **462 files in 10 app repositories + 75 in identity and notifier**.

Run it **after** the modules are published (`hc259t`), then per repository:
`go get <printed paths>@latest && go mod tidy && task lint test`.

### Progress, 2026-11-13

**Six adopted, committed and green** (`build: adopt go.ralva.dev/lib` in each):

| Repository | Packages tested | Note |
|---|---|---|
| `autobacklog` | 4 | |
| `autoreports` | 16 | |
| `ralvaskills` | 16 | |
| `ralvadocket` | 8 | |
| `ralvasend` | 15 | ours aliased `natslib` where `nats.go` is also imported |
| `repuestos-edge-insiders` | 18 | 35 old imports; not blocked after all — it never touches the clashing types |

`ralvafi/shell` builds too, but it lives inside the `ralvafi` repository and waits for that commit.

**Three remain, all blocked by `4yha4d`**: `ralvafi`, `ralvagym`, `ralvapass` — the published
`identitygin`/`identityclient`/`notifierclient` give them a second `problem.Problem` and
`email.Address`. `ralvafi` and `ralvagym` also need the pgx 5.11 hold (`4tw613`).

**Untouched on purpose**: `ralvapass.rename`, `ralvasend.rename`, `ralvadocket.wt/*`.

Nothing is pushed; each repository's commit is local and only `*.go`, `go.mod` and `go.sum` were
staged, so every other session's work is still uncommitted.

### Progress, 2026-11-13 (later)

Nine of eleven are on `lib` and building: the six from before, plus `identity`, `notifier`, `ralvagym`
and `repuestos-edge-insiders` (the last re-run after the four client mappings existed — it had been
adopted while still requiring `identityclient v0.18.0` and `identitygin v0.10.0`).

Two remain, both tidy-level:

- **`ralvafi`** — its code is clean; one missing `go.sum` entry, so `go mod tidy` never finished.
- **`ralvapass`** — six `// indirect` requires still name retired modules (`corekit`, `email`, `outbox`,
  `pgkit`), and a graph edge still imports `go.ralva.dev/email`, which is what produces the
  `lib/email.Address` clash. Dropping the indirects and re-tidying is the first thing to try.

No `replace` and no `go.work` in any consumer: the workspace in `lib` is the only one, `use` only.

### Progress, 2026-11-13 (evening)

**`ralvapass` is done**: 10 of 11. `libauth` → `identityauth` (26 files), six retired `// indirect`
requires dropped, `identity/v3` bumped to v3.5.1 (the `email.Address` clash was v3.5.0, not its own
code), two name collisions fixed (`lib/nats` vs `nats.go` in `audit/bus/recorder.go`, `lib/lifecycle`
vs the local `lifecycle` type in `internal/bootstrap`), and the two one-line functions in `flows/rest.go`
that its stylecheck test rejects. `go build ./...` and `go test ./...` are clean.

**`ralvafi` is one published tag away.** Two real causes, neither in its own code:

1. `lib/config`'s `go.mod` never required `github.com/spf13/viper`, so the `config/viper` subpackage
   could not build for *any* consumer — the workspace in `lib` masked it. Fixed in the tree
   (`config/go.mod` + `go.sum`); it builds and tests standalone with `GOWORK=off`.
2. The `GOMODCACHE` on `/mnt/secondary/dev-cache/go-mod` answers "module … does not contain package"
   for a module whose zip, extracted dir and tag all contain it. The same module resolves correctly
   from a cache in `/tmp`. The cache, not the code.

Also found: the published `identity/gin v0.11.0` and `ralvapass/client v0.21.0` still required the
retired modules, so every consumer tidy hit a 404. Both tidied and building in their worktrees.

### Done, 2026-11-13 (night)

**All eleven consumers are on `lib` and building.** The last two were blocked on published modules, not
on their own code: `q5kvnj` cut the seven tags they needed (`config/v0.5.1`, `http/rest/v0.21.1`,
`http/nethttp/v0.1.1`, `db/postgres/v0.14.1`, `identity/gin v0.11.1`, `identity/otel v0.3.1`,
`ralvapass/client v0.21.1`). `ralvafi` needed two unaliased imports corrected (`lib/mcpserver/config`
and `lib/term/settings` were aliased away from the name the file used) and `repuestos-edge-insiders`
two retired indirects and `identity/v3` v3.5.0.
