---
status: active
project: lib
date: 2026-11-13
related:
  - designs/2026-11-13-library-consolidation.md
  - adr/0001-one-library-repository.md
  - plans/2026-11-13-estate-surfaces-plan.md
  - backlog/project.md
---

# Continuation prompt — `go.ralva.dev/lib` and the estate surfaces

## You are here

- `lib` = `~/Dev/active/libraries/ralvarez-go/lib`. **22 modules published** on `go.ralva.dev/lib`, all
  gates green, 580/580 commits signed. A handful of doc/script commits are ahead of origin.
- **Ten of eleven consumers are on `lib` and building.** `ralvapass` landed this evening;
  `ralvafi` is one published tag away.
- **Six published modules need re-cutting before the last consumer can tidy** — `q5kvnj`, p1. Every
  fix is already in a worktree and green; only the tags are missing.
- **No `replace` anywhere. One `go.work` — this repository's own, `use` only.**
- Backlog (`rdk list`): **1 active, 10 pending, 12 done**.

## Read first

1. `docs/plans/2026-11-13-estate-surfaces-plan.md` — the whole plan, workstreams A–E.
2. `docs/adr/0001-one-library-repository.md` — the decision.
3. `identity/docs/plans/2026-11-13-identity-surfaces-onto-lib.md` — the identity split in detail.
4. `README.md`, `Taskfile.yml`, `.golangci.yml`, `AGENTS.md`, `scripts/`, `rdk list`.

## Decisions, settled — do not re-litigate

- One repository, one module per library, `go.ralva.dev/lib/<module>`; sources archived, never deleted.
- **A module lives with the thing it is a surface of.** The framework owns what works without a
  deployment (`identity/v3`, `identity/otel`, `identity/gin` middleware, `notifier`); the deployment
  owns what only exists because it runs (`ralvapass/{client,flows}`, `ralvasend/client`, the services).
- **`contracts` is the published language**: the service and the client compile against it, neither
  owns it. `identity/v3` never imports it.
- A module boundary is a dependency set — `client`, `client/wire`, `client/<protocol>` are separate
  modules; `gin` and `otel` are siblings, not subpackages.
- The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`; `conv` is exempt.
- **Module tags for a subdirectory are the directory**, not the module path: `gin/v0.11.0`, not
  `identity/gin/v0.11.0`.
- `identityauth` is the alias for `go.ralva.dev/identity/v3/auth` everywhere; `libauth` is retired.
- `pgx`: `identity/v3` v3.5.1 implements `BatchResults.Tx`, so the 5.11 hold can be lifted.

## Workstream A — the last consumer (`qt73nq`, p1, active)

**`ralvapass` is done.** Build and tests are clean: alias renamed in 26 files, six retired
`// indirect` requires dropped, `identity/v3` bumped to v3.5.1, two name collisions fixed
(`lib/nats` vs `nats.go`, `lib/lifecycle` vs the local type), two one-line functions in
`flows/rest.go` made multi-line.

**`ralvafi`** is blocked on `q5kvnj` alone. Its code is clean; its `go.sum` was never populated
because `lib/config` could not serve the `viper` subpackage (see below).

```sh
GOTOOLCHAIN=auto scripts/adopt-lib.sh <repo>
go test ./... && git add -- '*.go' go.mod go.sum && git commit
```

## Workstream B — cut the six tags (`q5kvnj`, p1) — **do this first**

| Module | Current | Why |
|---|---|---|
| `lib/config` | `config/v0.5.0` | `go.mod` never required `github.com/spf13/viper`; `config/viper` could not build for any consumer |
| `identity/gin` | `gin/v0.11.0` | the tag still requires `corekit`, `email`, `outbox`, `pgkit`, `tick` |
| `ralvapass/client` | `client/v0.21.0` | the tag still requires `go.ralva.dev/email` |
| `identity/otel` | `otel/v0.3.0` | phantom `lib/email v0.7.0`, `lib/ratelimit v0.8.0` |
| `lib/http/rest` | `http/rest/v0.21.0` | tag moved after publication — no longer matches the sum recorded in `db/postgres`, `http/gin`, `http/nethttp` |
| `lib/db/postgres` | `db/postgres/v0.14.0` | same, against `outbox` and `webpush` |

All six are fixed in their worktrees. Gate:

```sh
for d in $(find . -name go.mod -not -path './.git/*' | sed 's|/go.mod||'); do
  (cd $d && GOWORK=off go build ./... || echo "FAIL $d")
done
```

`GOWORK=off` is the point: the workspace in `lib` masks a module that forgot a dependency, which is
exactly how `config` shipped broken.

## Workstream C — the notifier duplication (`vq291p`, p1)

`notifierclient` is moved, but **`ralvasend` still does not import `go.ralva.dev/notifier`**. The
delivery logic — idempotent enqueue, the backoff worker, permanent-failure classification, rate limits,
attempt history, dead letters, outbox events — lives twice. Largest remaining duplication in the
estate; a real refactor of a running service.

## Workstream D — pgx (`4tw613`, p1)

`identity/v3` v3.5.1 has the `Tx()` method. Left: bump `outbox` and `webpush` off the 5.11 hold. They
also need their `db/postgres` sums fixed, so land this after `q5kvnj`.

## Workstream E — housekeeping

`pnjacz` (p2) move `GOMODCACHE` off `/mnt/secondary` · `fsyvyf` (p3) stale rsk binaries ·
`02jb3d` `stylecheck`/`governance` in `lib` · `vq3bdd` `protobuf` into `contracts` · `h2007j` `ports` ·
`vabpfq` tag dates.

## Gotchas

- **`GOMODCACHE=/mnt/secondary/dev-cache/go-mod` lies.** It answers *"module … does not contain
  package"* for a module whose zip, extracted dir and tag all contain it. The same module resolves
  correctly from a cache under `/tmp`. If a module error makes no sense, re-test with
  `GOMODCACHE=$(mktemp -d)` before believing it. This cost hours of wrong hypotheses.
- **A `go.work` masks a missing dependency.** A module that imports a third-party package without
  requiring it builds in the workspace and nowhere else. Always verify a module with `GOWORK=off`.
- **A tag must be cut after the commit it releases**, and **never moved** — `http/rest/v0.21.0` and
  `db/postgres/v0.14.0` were, and every consumer that recorded the old sum now fails to verify. Cut a
  new version instead.
- **A published module's `go.mod` can carry retired requires** even when its imports are clean: the
  rewrite fixed imports, not `require` lines. `identity/gin v0.11.0` did, and every consumer tidy hit
  a 404 on `go.ralva.dev/pgkit`.
- **Subdirectory module tags are directory-based**: `gin/v0.11.0`, `otel/v0.3.0`, `client/v0.21.0`.
- **The rewrite carries the old version onto the new path** (`identitygin v0.10.0` →
  `identity/gin v0.10.0`). Some of those versions were never tagged in `lib`; `scripts/adopt-lib.sh`
  now pins the real ones.
- **Forced aliases are load-bearing**: `ginlib` (SDK), `identitygin` (package is `gin`), `identityclient`
  and `notifierclient` (leaf is `client`), `natslib` where `nats.go` is also imported.
- **A local type can collide with an import**: `lifecycle` and `nats` both did in `ralvapass`.
- **A consumer may pin an older Go**: `GOTOOLCHAIN=auto` when its `go.mod` says 1.27.4.
- **`rm -rf` on the module cache fails silently** — `chmod -R u+w` first.
- **`task tag` pushes.** Commits are GPG-signed; re-signing rewrites the hash but not the dates.

## Verification

```sh
task modules && task build && task test:short
task lint && task stdlib:check && task paths:check && task history:check

GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/identity/gin@v0.11.1
```

## Open questions

1. `protobuf` (buf scaffolding, nothing imports it) — here, or next to `contracts`?
2. `ports` — `go.ralva.dev/lib/ports`, standalone, or retired?
3. `stylecheck` / `governance` — do repository tools belong in `lib`?
4. The tag dates: today, or the source release date?
