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

- `lib` = `~/Dev/active/libraries/ralvarez-go/lib`, branch `main`, tree clean, **two commits ahead of
  origin** (the rsk work). The 22 tags point at `8332495`, the signed release commit, not at the chore
  commits that followed.
- **22 modules, published and tagged.** `go.ralva.dev/lib` resolves on both vanity hosts; the
  repository is `github.com/ralvarez-go/lib` (private); `go.work` has no replaces — the internal
  requires name the published versions.
- **580/580 commits are GPG-signed.** The 523 grafted ones were re-signed with `commit-tree -S`,
  keeping every author and committer date byte-identical; `task history:check` proves it against the
  source repositories (21 grafts, 523 commits, 0 mismatches).
- Gates: `task build` 22/22 · `task test:short` 68 packages · `task lint` 0 issues ·
  `task stdlib:check` · `task paths:check`.
- **rsk is bootstrapped**: 36 project skills, 5 pinned (`rsk-guide`, `go-architect`,
  `repo-tooling-architect`, `docs-architect`, `commit-author`), `.rsk/{rsk.mod,rsk.lock,SKILLS.md,CLAUDE.md}`
  committed, `.claude/` and `.opencode/` ignored.
- Backlog (`rdk list`): **1 active, 7 pending, 7 done**. The active one is the consumer rewrite.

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
   consumer table, the archive list.
3. `README.md`, `Taskfile.yml`, `.golangci.yml`, `AGENTS.md`, `rdk list`.

## Decisions, settled — do not re-litigate

- One repository, one module per library, `go.ralva.dev/lib/<module>`, independent tags
  `<dir>/vX.Y.Z`; the source repositories get archived, never deleted.
- No `kit` suffix, no `go` segment; a group is a capability, a leaf is a vendor, and a group exists
  only with a second real child.
- The module is named for its subject: a vendor type as an operand does not rename it (`conv`), a
  vendor type in the API surface does (`nats`, `wails`, `config/viper`). `service` named a category,
  so `svckit` is `lifecycle`.
- A module boundary is a dependency set: `idempotency` stays three packages, `http/gin` is not part
  of `http/rest`, `identity/{client,gin,otel}` are three modules.
- The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`; `conv` is exempt.
- Out of `lib`: `identity` (a domain library — `ralvapass` is the deployable), its
  `client`/`gin`/`otel`, `notifier` + `client`, `contracts`. `stylecheck` and `governance` deferred.
- Grafted history is re-signed; a signature is part of the commit object, so re-signing changes the
  hash but not the dates. `task history:check` is the proof.

## Workstream A — the consumer rewrite (`qt73nq`, p1, **active**)

```sh
scripts/rewrite-consumers.sh <repo>          # dry run
scripts/rewrite-consumers.sh --apply <repo>  # write
go mod tidy && task lint test
```

Twelve consumers: `ralvafi` (23 modules, the widest), `ralvafi/shell`, `ralvagym` (20), `ralvapass`
(17), `ralvasend` (13), `repuestos-edge-insiders` (13), `ralvadocket` (8), `autoreports` (5),
`autobacklog` (5), `ralvaskills` (3), `identity` (7), `notifier` (7). Skip `ralvapass.rename`,
`ralvasend.rename` and the `ralvadocket.wt/*` worktrees.

**Two script bugs found on the first run, both fixed in the script:**

1. It matched only **exact module paths**, so a file importing only a subpackage
   (`termkit/form`, `ginkit/cors`, `pgkit/pgtest`, `restkit/problem`) was skipped. It now matches by
   prefix.
2. It added a second alias to imports that already had one (`webpushkit webpush "…"`). It now keeps
   the existing alias and changes only the path.

**`ralvafi` is half-rewritten and does not build** (199 changed files, `go mod tidy` never finished).
Start there: fix with the corrected script, then `go mod tidy` and `task lint test`. `--allow-dirty`
exists for a tree whose modified files cannot be touched by the rewrite (ralvafi's are another
session's docs and test files).

## Workstream B — what is left in the workspace

`khj1qz` `identitygin`'s `flows` test imports `identityclient/rest`, removed in v0.20; fix it in the
change that moves `identity/{client,gin,otel}` into the identity repository.

## Workstream C — decisions

`02jb3d` `stylecheck`/`governance` in or out · `vq3bdd` `protobuf` next to `contracts` (nothing here
imports it) · `h2007j` `ports` · `ry1w3j` can `identity/client` stand alone (needs `auth/jwt`
extracted) · `vabpfq` the tag dates (lightweight now; signed annotated tags need a force-push) ·
`fsyvyf` the stale rsk binaries (3.6.0 on PATH, 3.2.2 in `~/.local/bin`).

## Ordering

1. Finish `ralvafi`, then the other eleven — one window, `task lint test` in each.
2. Then archive the 20 source repositories (GitHub archive, tags keep resolving).
3. `khj1qz` with the identity move; the decisions whenever.

## Gotchas

- **The retired-path trap.** A module importing `go.ralva.dev/<kit>` compiles from the module cache
  and links a second copy. `task paths:check` is the guard; run it after any graft or hand edit.
- **`--follow` stops at a graft merge.** Use `git log --full-history -- <path>`; `task history:check`
  compares every graft against its source.
- **The graft copies `*.go`, `go.mod`, `README.md`, `CHANGELOG.md` and named subdirectories — not
  other assets.** Embedded files (`fetchshim.js`, `controls.css`, `migrations/*.sql`) are copied by
  hand or the build fails on a missing embed pattern.
- **`task fmt` runs goimports, gofmt and `golangci-lint fmt`** — golines only applies through the last
  step.
- **`.golangci.yml` exclusions match paths relative to the module root** (`relative-path-mode: gomod`),
  so `migrate/` covers all three migrate packages and `webpush/migrate/` matches nothing.
- **`task tag` pushes.** Never tag or push unless the owner asks; commits are GPG-signed.
- **rsk:** `mise exec -- rsk` resolves the pinned 3.9.1; a stale 3.6.0 sits at the front of some
  shells' PATH. Pinning is `rsk pin <name>`, unpinning is `rsk pin <name> --remove`.

## Verification

```sh
task modules                       # 22 modules
task build && task test:short      # 22/22, 68 packages
task lint && task stdlib:check && task paths:check
task history:check                 # 21 grafts, 523 commits, 0 mismatches

GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0
curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import

# in a migrated consumer
task lint test
```

## Open questions

1. `protobuf` (buf scaffolding, no Go package, nothing imports it) — here, or next to `contracts`?
2. `ports` — `go.ralva.dev/lib/ports`, standalone, or retired?
3. `stylecheck` / `governance` — do repository tools belong in this workspace?
4. The tag dates: today, or the source release date?
