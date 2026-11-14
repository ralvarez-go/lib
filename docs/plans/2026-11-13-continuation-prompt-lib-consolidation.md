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
  gates green, 580/580 commits signed.
- **The estate is consolidated. All eleven consumers are on `lib` and building**, verified tonight with
  `go build ./...`: `autobacklog`, `autoreports`, `ralvaskills`, `ralvadocket`, `ralvasend`,
  `repuestos-edge-insiders`, `identity`, `notifier`, `ralvagym`, `ralvapass`, `ralvafi`.
- **Every published module a consumer depends on is resolvable** from a clean `GOMODCACHE`, including
  the seven tags cut tonight (see the workstream below).
- **No `replace` anywhere. One `go.work` — this repository's own, `use` only.**
- Backlog: **0 active, 8 pending, 14 done**. What is left is one refactor, one dependency bump, one
  tooling fix and four decisions.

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
- **Module tags for a subdirectory are the directory**, not the module path: `gin/v0.11.1`, not
  `identity/gin/v0.11.1`.
- `identityauth` is the alias for `go.ralva.dev/identity/v3/auth` everywhere; `libauth` is retired.
- `pgx`: `identity/v3` v3.5.1 implements `BatchResults.Tx`, so the 5.11 hold can be lifted.

## Done tonight — the two workstreams that were blocking everything

**`qt73nq` — every consumer on `lib`.** `ralvapass` needed the alias renamed in 26 files, six retired
`// indirect` requires dropped, `identity/v3` at v3.5.1, and two name collisions resolved (`lib/nats`
vs `nats.go`, `lib/lifecycle` vs a local type). `ralvafi` needed `lib/config` to actually serve its
`viper` subpackage, plus two imports whose aliases had been rewritten away from the name the file
used. `repuestos-edge-insiders` needed two retired indirects and `identity/v3` v3.5.0.

**`q5kvnj` — seven tags.** `config/v0.5.1`, `http/rest/v0.21.1`, `http/nethttp/v0.1.1`,
`db/postgres/v0.14.1` in `lib`; `gin/v0.11.1`, `otel/v0.3.1` in `identity`; `client/v0.21.1` in
`ralvapass`. Three of them (`config`, `http/rest`, `db/postgres`, `http/nethttp`) had been published
with a defect: a missing dependency, or a tag moved after publication so the recorded sums no longer
matched. All verified from a clean `GOMODCACHE`.

## What is left

### `vq291p` (p1) — the notifier duplication

`notifierclient` is moved, but **`ralvasend` still does not import `go.ralva.dev/notifier`**. The
delivery logic — idempotent enqueue, the backoff worker, permanent-failure classification, rate limits,
attempt history, dead letters, outbox events — lives twice. Largest remaining duplication in the
estate, and a real refactor of a running service: land it behind the library's tests and diff the
outbox events before and after.

### `4tw613` (p1) — the pgx hold

`identity/v3` v3.5.1 has `BatchResults.Tx`. Bump `outbox` and `webpush` off pgx 5.11, cut
`outbox/v0.6.1` and `webpush/v0.9.1`, and let the consumers follow.

### `pnjacz` (p2) — `GOMODCACHE` lies

`/mnt/secondary/dev-cache/go-mod` answers *"module … does not contain package"* for a module whose
zip, extracted dir and tag all contain it; the same module resolves from a cache under `/tmp`. Move
the cache to a Linux-native path, and add a check that resolves every published module from a
throwaway `GOMODCACHE` — that is how this would have been caught on day one.

### Decisions (yours)

`02jb3d` (p2) do `stylecheck`/`governance` belong in `lib`? · `vq3bdd` (p3) `protobuf` → `contracts` ·
`h2007j` (p3) `ports`: in, standalone, or retired? · `vabpfq` (p3) the tag dates · `fsyvyf` (p3) the
stale rsk binaries.

### Outside the queue

Every consumer's adoption commit is still **local** — `ralvafi` and `ralvapass` have large working
trees of unrelated work, so they need a scoped `git add`. `ralvarez-go/notifier` is **unarchived**
(it had to be, to push `v0.2.0`).

## Gotchas

- **`GOMODCACHE=/mnt/secondary/dev-cache/go-mod` lies.** If a module error makes no sense, re-test
  with `GOMODCACHE=$(mktemp -d)` before believing it. This cost hours of wrong hypotheses.
- **A `go.work` masks a missing dependency.** A module that imports a third-party package without
  requiring it builds in the workspace and nowhere else — that is how `lib/config` shipped unable to
  serve `config/viper`. Verify every module with `GOWORK=off`.
- **A tag must be cut after the commit it releases**, and **never moved**: `http/rest/v0.21.0`,
  `http/nethttp/v0.1.0` and `db/postgres/v0.14.0` were, and every module that recorded the old sum
  failed to verify. Cut a new version instead.
- **A published module's `go.mod` can carry retired requires** even when its imports are clean — the
  rewrite fixed imports, not `require` lines. `identity/gin v0.11.0` and `ralvapass/client v0.21.0`
  did, and every consumer tidy hit a 404.
- **`tag.gpgSign = true` in this environment hangs `git tag`** on a pinentry prompt. Existing tags are
  lightweight, so use `git -c tag.gpgSign=false tag <module>/v<X.Y.Z>`, then push the tag explicitly.
- **Subdirectory module tags are directory-based**: `gin/v0.11.1`, `otel/v0.3.1`, `client/v0.21.1`.
- **Forced aliases are load-bearing**: `ginlib` (SDK), `identitygin` (package is `gin`), `identityclient`
  and `notifierclient` (leaf is `client`), `natslib` where `nats.go` is also imported. But an alias
  applied where the file already used the plain name breaks the build — check both directions.
- **A local type can collide with an import**: `lifecycle` and `nats` both did in `ralvapass`.
- **A consumer may pin an older Go**: `GOTOOLCHAIN=auto` when its `go.mod` says 1.27.4.
- **`rm -rf` on the module cache fails silently** — `chmod -R u+w` first.

## Verification

```sh
task modules && task build && task test:short
task lint && task stdlib:check && task paths:check && task history:check

# every module standalone, which is what a consumer sees
for d in $(find . -name go.mod -not -path './.git/*' | sed 's|/go.mod||'); do
  (cd $d && GOWORK=off go build ./... || echo "FAIL $d")
done

# every published module from a clean cache
GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/config@v0.5.1
GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/identity/gin@v0.11.1
```

## Open questions

1. `protobuf` (buf scaffolding, nothing imports it) — here, or next to `contracts`?
2. `ports` — `go.ralva.dev/lib/ports`, standalone, or retired?
3. `stylecheck` / `governance` — do repository tools belong in `lib`?
4. The tag dates: today, or the source release date?
