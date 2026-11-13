---
status: active
project: lib
date: 2026-11-13
related:
  - designs/2026-11-13-library-consolidation.md
  - adr/0001-one-library-repository.md
  - backlog/project.md
---

# Continuation prompt — `go.ralva.dev/lib`

## You are here

- `lib` = `~/Dev/active/libraries/ralvarez-go/lib`, branch `main`, tree clean.
- **22 modules grafted with their history**, every gate green: `task build` 22/22,
  `task test:short` 68 packages, `task lint` 0 issues per module, `task stdlib:check` clean for
  `errkind`, `lifecycle`, `tick`, `resilience`, `task paths:check` clean.
- **Nothing is tagged and nothing is pushed.** No consumer has been touched.
- The backlog is `docs/backlog/` (`rdk list`): **9 open, 4 closed**. The gate is `hc259t`.
- The decision record is `docs/adr/0001-one-library-repository.md`.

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

1. `docs/adr/0001-one-library-repository.md` — the decision, in nine points.
2. `docs/designs/2026-11-13-library-consolidation.md` — the old-to-new map, the naming rules, the
   consumer table, the archive list, the migration order.
3. `README.md` (naming + aliases + commands), `Taskfile.yml`, `.golangci.yml`, `AGENTS.md`.
4. `rdk list` — the queue you are picking from.

## Decisions, settled — do not re-litigate

- One repository, one module per library, `go.ralva.dev/lib/<module>`, host `go.ralva.dev`,
  independent tags `<dir>/vX.Y.Z`.
- No `kit` suffix, no `go` segment; a group is a capability, a leaf is a vendor, and a group exists
  only with a second real child.
- The module is named for its subject: a vendor type as an operand does not rename it (`conv`), a
  vendor type in the API surface does (`nats`, `wails`, `config/viper`). `service` named a category,
  so `svckit` is `lifecycle`.
- A module boundary is a dependency set — that is why `idempotency` stays three packages, `http/gin`
  is not part of `http/rest`, and `identity/{client,gin,otel}` are three modules, not one.
- The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`; `conv` is exempt
  (`shopspring/decimal`).
- Out of `lib`: `identity` (a domain library — `ralvapass` is the deployable that wraps it), its
  `client`/`gin`/`otel`, `notifier` + `client`, `contracts`. `stylecheck` and `governance` are
  deferred.
- Source repositories are archived, never deleted.

## What is done

Grafted: `errkind` + `conv` (the `corekit` split), `tick`, `lifecycle` (was `svckit`), `resilience`,
`http/rest` + `http/nethttp` (was `restkit`), `http/gin` (was `ginkit`), `rpc/grpc` +
`rpc/grpc/retry`, `rpc/connectrpc`, `db/postgres` (was `pgkit`), `db/sqlite`, `mcpserver` (was
`mcpkit`), `config` (was `viperkit`), `nats`, `wails`, `term` (was `termkit`), `email`, `webpush`,
`outbox`, `ratelimit`, `protobuf` (was `protokit`).

Built after the graft: the retired-path fix (eight modules were linking two copies), the deprecated
`QueryPage*` wrappers removed, doc comments and READMEs repointed, `task fmt` runs golines,
`task paths:check`, ADR-0001, `scripts/rewrite-consumers.sh`, and the two date grammars documented.

## Workstream A — publish and tag (`hc259t`, p0, the owner)

1. `go-vanity/src/modules.js`: replace the 20 library entries with `lib` (22 if `stylecheck` and
   `governance` move too), keep `OWNER_OVERRIDES`.
2. `wrangler deploy`, then `curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import`.
3. Tag each module at its carried-forward version: `task tag MODULE=<dir> VERSION=<x.y.z>`. **`task
   tag` pushes** — the owner runs it.
4. Drop the `replace … v0.0.0 => ./<module>` lines from `go.work`, give the internal requires real
   versions, `go mod tidy` per module.

## Workstream B — the consumers (`qt73nq`, p1, after A)

```sh
scripts/rewrite-consumers.sh <repo>          # dry run
scripts/rewrite-consumers.sh --apply <repo>  # write
go get <printed paths>@latest && go mod tidy && task lint test
```

Twelve consumers: `ralvafi` (23 modules, the widest), `ralvafi/shell`, `ralvagym` (20), `ralvapass`
(17), `ralvasend` (13), `repuestos-edge-insiders` (13), `ralvadocket` (8), `autoreports` (5),
`autobacklog` (5), `ralvaskills` (3), `identity` (7), `notifier` (7). Skip `ralvapass.rename`,
`ralvasend.rename` and the `ralvadocket.wt/*` worktrees. A dry run over all twelve reports 462 files
in the apps plus 75 in identity and notifier.

## Workstream C — what is left in the workspace

`m000jy` the deadcode hits (each is a decision: test it, document it as consumer-only, or delete) ·
`gsrejh` read the lint exclusions and delete the ones whose reason has gone · `khj1qz` identitygin's
`flows` test, in the change that moves `identity/{client,gin,otel}`.

## Workstream D — the four decisions

`02jb3d` `stylecheck`/`governance` in or out · `vq3bdd` `protobuf` next to `contracts` (evidence is
in the item: nothing here imports it) · `h2007j` `ports` · `ry1w3j` can `identity/client` ever stand
alone (it would need `auth/jwt` extracted first).

## Ordering

1. A — nothing can be fetched until the vanity entry is live.
2. B, with `paths:check` already guarding the rewrite.
3. C and D as they come.

## Gotchas

- **The retired-path trap.** A module importing `go.ralva.dev/<kit>` compiles from the module cache
  and links a second copy of the code. `task paths:check` is the guard; run it after any graft or
  hand edit.
- **`go.work` carries a `replace … v0.0.0 => ./<module>` per module.** Removing them before the tags
  exist breaks every build: a require on an unpublished private module cannot be resolved by the
  module graph.
- **The graft copies `*.go`, `go.mod`, `README.md`, `CHANGELOG.md` and named subdirectories — not
  other assets.** Embedded files (`fetchshim.js`, `controls.css`, `migrations/*.sql`) are copied by
  hand or the build fails on a missing embed pattern.
- **`task fmt` runs goimports, gofmt and `golangci-lint fmt`** — golines only applies through the
  last step.
- **`.golangci.yml` carries scoped exclusions** from the source repos (fixture packages, `migrate/`,
  `examples/`, `_test.go`, `forcetypeassert` in tests). That is where "0 issues" can hide something
  — `gsrejh`.
- **`task tag` pushes.** Never tag or push unless the owner asks; commits are GPG-signed.
- **The design, the ADR and the backlog live here**, not in ralvafi.

## Verification

```sh
task modules                       # 22 modules
task build && task test:short      # 22/22, 68 packages
task lint && task stdlib:check && task paths:check

# after A
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0
curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import

# in a migrated consumer
task lint test
```

## Open questions

1. `protobuf` (buf scaffolding, no Go package, nothing imports it) — here, or next to `contracts`?
2. `ports` — `go.ralva.dev/lib/ports`, standalone, or retired? Its command stutters (`cmd/ports`).
3. `stylecheck` / `governance` — do repository tools belong in this workspace?
