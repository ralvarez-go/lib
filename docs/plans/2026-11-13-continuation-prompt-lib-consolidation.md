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
  gates green, 580/580 commits signed. Run `git status` — a few doc/script commits are ahead of origin.
- **The estate is nearly consolidated.** Every product is a framework plus a deployment that owns its
  client:
  - `identity` — `identity/v3` (domain, unchanged), `identity/gin`, `identity/otel`; tagged `v3.5.1`,
    `gin/v0.11.0`, `otel/v0.3.0`.
  - `ralvapass` — the service, `client` (port + Connect), `flows`; tagged `client/v0.21.0`,
    `flows/v0.1.0`.
  - `ralvasend` — the service, `client`; tagged `client/v0.1.0`.
  - `notifier` — the delivery framework, tagged `v0.2.0`. **Its repository was unarchived to push.**
- **Nine of eleven consumers are on `lib` and building**: `autobacklog`, `autoreports`, `ralvaskills`,
  `ralvadocket`, `ralvasend`, `repuestos-edge-insiders`, `identity`, `notifier`, `ralvagym`.
- **Two remain, both tidy-level**: `ralvafi` (one missing `go.sum` entry) and `ralvapass` (six
  `// indirect` requires still name retired modules, and a graph edge still imports
  `go.ralva.dev/email`).
- **No `replace` anywhere. One `go.work` — this repository's own, `use` only.**
- Backlog (`rdk list`): **1 active, 9 pending, 11 done**.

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
- `pgx`: `identity/v3` v3.5.1 implements `BatchResults.Tx`, so the 5.11 hold can be lifted.

## Workstream A — finish the two consumers (`qt73nq`, p1, active)

```sh
GOTOOLCHAIN=auto scripts/adopt-lib.sh <repo>
go test ./... && git add -- '*.go' go.mod go.sum && git commit
```

- **`ralvafi`**: clean in code; `go mod tidy` never finished (missing `go.sum`). Run it, read the error.
- **`ralvapass`**: drop the six retired `// indirect` requires, then tidy; the `lib/email.Address` vs
  `go.ralva.dev/email.Address` clash means one graph edge still imports the retired module.

## Workstream B — the notifier duplication (`vq291p`, p1)

`notifierclient` is moved, but **`ralvasend` still does not import `go.ralva.dev/notifier`**. The
delivery logic — idempotent enqueue, the backoff worker, permanent-failure classification, rate limits,
attempt history, dead letters, outbox events — lives twice. Largest remaining duplication in the
estate; a real refactor of a running service.

## Workstream C — pgx (`4tw613`, p1)

`identity/v3` v3.5.1 has the `Tx()` method. Left: bump `outbox` and `webpush` off the 5.11 hold, retag
them, and let the consumers follow.

## Workstream D — housekeeping

`vex5dv` archive the four superseded client repositories (`identityclient`, `identitygin`,
`identityotel`, `notifierclient`) · `c1bcnq` unify `identityauth` vs `libauth` (53 / 52 files) ·
`02jb3d` `stylecheck`/`governance` in `lib` · `vq3bdd` `protobuf` into `contracts` · `h2007j` `ports` ·
`vabpfq` tag dates · `fsyvyf` stale rsk binaries.

## Gotchas

- **A tag must be cut after the commit it releases.** `v3.5.0` was tagged for the `Tx()` fix and
  shipped the old imports, which put all three consumers back on the wall.
- **Subdirectory module tags are directory-based**: `gin/v0.11.0`, `otel/v0.3.0`, `client/v0.21.0`.
- **A `require` at `v0.0.0` forces a fetch even for a workspace module.** While unpublished: `use` in
  `go.work`, no require. After publishing: real versions, no replace.
- **The rewrite carries the old version onto the new path** (`identitygin v0.10.0` →
  `identity/gin v0.10.0`). `scripts/adopt-lib.sh` now pins the six non-`lib` modules itself.
- **Forced aliases are load-bearing**: `ginlib` (SDK), `identitygin` (package is `gin`), `identityclient`
  and `notifierclient` (leaf is `client`, collides with locals), `natslib`.
- **A consumer may pin an older Go**: `GOTOOLCHAIN=auto` when its `go.mod` says 1.27.4.
- **`rm -rf` on the module cache fails silently** — `chmod -R u+w` first.
- **A moved tag breaks checksums**; never move a published one, bump the version.
- **`task tag` pushes.** Commits are GPG-signed; re-signing rewrites the hash but not the dates.

## Verification

```sh
task modules && task build && task test:short
task lint && task stdlib:check && task paths:check && task history:check

GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/identity/gin@v0.11.0

# the estate
rg 'go\.ralva\.dev/(corekit|restkit|ginkit|pgkit|mcpkit|termkit|svckit|viperkit|identityclient|identitygin|notifierclient)' \
   -g '*.go' -g 'go.mod' projects libraries | grep -v ralvarez-go/{corekit,restkit,ginkit,pgkit,mcpkit,termkit,svckit,viperkit,identityclient,identitygin,identityotel,notifierclient}
```

## Open questions

1. `protobuf` (buf scaffolding, nothing imports it) — here, or next to `contracts`?
2. `ports` — `go.ralva.dev/lib/ports`, standalone, or retired?
3. `stylecheck` / `governance` — do repository tools belong in `lib`?
4. The tag dates: today, or the source release date?
