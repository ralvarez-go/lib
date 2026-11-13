---
status: active
project: lib
date: 2026-11-13
related:
  - designs/2026-11-13-library-consolidation.md
  - backlog/project.md
---

# Continuation prompt — `go.ralva.dev/lib`

## You are here

- `lib` = `~/Dev/active/libraries/ralvarez-go/lib`, branch `main`, tree clean. The graft merges put
  the commit count in the hundreds; read the top of `git log` for the hand-made commits.
- **22 modules are grafted with their history** and every gate is green:
  `task build` 23/23, `task test:short` 68 packages, `task lint` 0 issues in every module,
  `task stdlib:check` clean for `errkind`, `lifecycle`, `tick`, `resilience`.
- **Nothing is tagged and nothing is pushed.** No consumer has been touched.
- The backlog is `docs/backlog/` (`rdk list`, `rdk check`): 10 open items, one closed. The three
  that gate the rest are `hc259t` (publish + tag), `qt73nq` (consumers), `00a7qt` (the CI guard).
- `ralvafi` HEAD moved on since the design was written; leave its dirty files alone.

The tree:

```
errkind conv tick lifecycle resilience            vocabulary
http/rest  http/nethttp  http/gin                 transports
rpc/grpc (+retry)  rpc/connectrpc                 RPC
db/postgres (+metrics, pgtest, migrate, idempotency)  db/sqlite
mcpserver (+http, ui, config, httpguard)          MCP
config (+viper)  nats  wails (+window)  term (+10 subpackages)  protobuf
email (+smtp, logger, memory)  webpush (+vapid, migrate, postgres)  outbox  ratelimit
```

## Read first

1. `docs/designs/2026-11-13-library-consolidation.md` — the old-to-new map, the naming rules, the
   stdlib rule, the consumer table, the archive list, the migration order.
2. `README.md` (naming + alias convention + commands), `Taskfile.yml`, `.golangci.yml`, `AGENTS.md`.
3. `docs/backlog/project.md` and `rdk list` — the queue you are picking from.
4. `~/Dev/active/projects/ralvarez-apps/ralvafi/docs/designs/2026-09-29-house-kits-design.md` — the
   module APIs and the "stdlib-only core, one adapter per framework" principle.

## Decisions, settled — do not re-litigate

- **One repository, many modules**, served as `go.ralva.dev/lib/<module>`; host `go.ralva.dev`
  (go-vanity ADR 0002). Independent per-module tags `<dir>/vX.Y.Z`.
- **No `kit` suffix, no `go` segment.** A group directory is a capability, a leaf is a vendor
  (`http/gin`, `rpc/grpc`, `db/postgres`); a group exists only when it has a second real child.
- **The module is named for its subject.** A vendor type as an operand does not change the subject
  (`conv.DecimalPtr`); a vendor type in the API surface does (`Client.Conn() *nats.Conn`,
  `Options() application.WebviewWindowOptions`). That is why `nats`, `wails` and `config/viper`
  exist and why `mcpserver` and `term` stayed.
- **`svckit` is `lifecycle`**: `service` named a category, `lifecycle` names the job.
- **`resilience` survives as a module** — `backoff`, `retry` and `supervise` are one family sharing
  `backoff`, not a bucket. `supervise` is **not** a duplicate of `lifecycle.Group`: the group stops
  siblings on the first failure, `supervise` restarts one function with a backoff and a budget.
- **The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`** — standard library plus
  other `go.ralva.dev/lib` modules. `conv` is exempt (`shopspring/decimal`).
- **Import aliases**: `ginlib`, `grpclib`, `sqlitelib`, `natslib`, `wailslib` where a file imports
  both the vendor and our leaf.
- **`stylecheck` and `governance` are still out**, by design (migration step 7): decide then whether
  repository tooling belongs here at all.
- **Out of `lib`**: `identity` + `identity/{client,gin,otel}`, `notifier` + `notifier/client`,
  `contracts`.
- **Archive the source repositories, never delete them.**

## What is done

Grafted: `errkind` + `conv` (the `corekit` split), `tick`, `lifecycle` (was `svckit`), `resilience`,
`http/rest`, `http/nethttp` (was `restkit/httpx`), `http/gin` (was `ginkit`, `testkit` →
`gintest`), `rpc/grpc` (was `grpckit`, `grpcretry` → `retry`), `rpc/connectrpc`, `db/postgres` (was
`pgkit`, `pgerr` folded, `pgmetrics` → `metrics`), `db/sqlite`, `mcpserver` (was `mcpkit`, the
`mcpserver` package folded, `mcphttp`/`mcpapp`/`mcpconfig` → `http`/`ui`/`config`), `config` (was
`viperkit`, `viperconfig` → `viper`, `envconfig` folded), `nats`, `wails`, `term` (was `termkit`,
`huhform`/`dates`/`config` → `huh`/`datepicker`/`settings`), `email`, `webpush`, `outbox`,
`ratelimit`, `protobuf` (was `protokit`).

The review pass also: repointed the eight late-grafted modules from the published `<kit>` paths (they
were linking two copies of `restkit`/`corekit`), dropped the deprecated `QueryPage*` wrappers, and
made `task fmt` run golines.

## Workstream A — publish and tag (`hc259t`, p0)

The gate for everything else.

1. `go-vanity/src/modules.js`: replace the 20 library entries with `lib`, keep `OWNER_OVERRIDES`.
   Deploy the Worker; `curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import`.
2. Tag each module at its carried-forward version: `task tag MODULE=<dir> VERSION=<x.y.z>`. **`task
   tag` pushes** — the owner runs it.
3. Drop the `replace … v0.0.0 => ./<module>` lines from `go.work` and give the internal requires
   real versions; `go mod tidy` per module.

## Workstream B — the consumers (`qt73nq`, p1)

Twelve repositories; the per-project lists, the `corekit` split order and the worktrees to skip are
in the design's "Consumers to rewrite". One window, then `task lint test` in each.

## Workstream C — the CI guard (`00a7qt`, p1)

`task paths:check`: fail on any `go.ralva.dev/` import that is neither `go.ralva.dev/lib/...` nor one
of `identity`, `notifier`, `contracts`. The two-copies bug was silent because the retired modules were
in the module cache; this is the check that makes it loud.

## Workstream D — the lib decisions

`02jb3d` stylecheck/governance in or out · `vp1vr9` ADR 0001 (written) · `m000jy` the deadcode hits (each is a
decision, not a deletion) · `gsrejh` read through the lint exclusions · `vq3bdd` `protobuf`'s home ·
`h2007j` `ports`' home · `m93ccx` document the two date grammars.

## Ordering

1. A (publish + tag) — nothing can be fetched until the vanity entry is live.
2. B and C together: the guard lands before the rewrite so the rewrite cannot reintroduce a retired
   path.
3. D as it comes. The ADR is written (`docs/adr/0001-one-library-repository.md`): read it before
   any further naming change.

## Gotchas

- **The retired-path trap.** A module that imports `go.ralva.dev/<kit>` compiles from the module
  cache and silently links the old copy. After every graft, grep the tree for the old paths and
  rebuild; the CI guard is what makes this permanent.
- **`go.work` carries a `replace … v0.0.0 => ./<module>` per module.** A require on an unpublished
  private module cannot be resolved by the module graph, only by the workspace. Removing the replaces
  before the tags exist breaks every build.
- **The graft copies `*.go`, `go.mod`, `README.md`, `CHANGELOG.md` and named subdirectories — not
  other assets.** Embedded files (`fetchshim.js`, `controls.css`, `migrations/*.sql`) have to be
  copied by hand or the build fails on a missing embed pattern.
- **`task fmt` runs goimports, gofmt and `golangci-lint fmt`.** A long line that survives `gofmt` is
  caught by golines only through the last step.
- **`.golangci.yml` carries scoped exclusions** from the source repos (fixture packages, `migrate/`,
  `examples/`, `_test.go`). That is the one place where "0 issues" can hide something — `gsrejh`.
- **`task tag` pushes.** Never tag or push unless the owner asks; commits are GPG-signed.
- **Do not re-create the design in ralvafi.** It lives here, and the backlog lives here too.

## Verification

```sh
task modules                       # 22 modules
task build && task test:short      # 23/23, 68 packages
task lint                          # 0 issues in every module
task stdlib:check                  # errkind, lifecycle, tick, resilience

# after Workstream A
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0
curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import

# in a migrated consumer
task lint test
```

## Open questions

1. `protobuf` (buf scaffolding, no Go package) — here, or next to `contracts`?
2. `ports` — `go.ralva.dev/lib/ports`, standalone, or retired? Its command stutters (`cmd/ports`).
3. `stylecheck` / `governance` — do repository tools belong in this workspace?
