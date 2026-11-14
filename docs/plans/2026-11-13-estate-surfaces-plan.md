---
status: draft
project: lib
date: 2026-11-13
related:
  - designs/2026-11-13-library-consolidation.md
  - adr/0001-one-library-repository.md
  - plans/2026-11-13-continuation-prompt-lib-consolidation.md
  - backlog/project.md
---

# Estate surfaces: finish the consolidation

The plumbing is done — 22 modules published on `go.ralva.dev/lib`, six consumers adopted, twenty
source repositories archived. What is left is the half that is not plumbing: the two products whose
clients are still their own repositories, and the three consumers that cannot move until those clients
move.

The rule that drives all of it:

> A module lives with the thing it is a surface *of*. The framework owns what works without a
> deployment; the deployment owns what only exists because it is running.

## Where we are

| | State |
|---|---|
| `lib` | 22 modules published, tagged, 580/580 commits signed, all gates green |
| Consumers | 6 adopted and committed: `autobacklog`, `autoreports`, `ralvaskills`, `ralvadocket`, `ralvasend`, `repuestos-edge-insiders`; `ralvafi/shell` builds |
| Blocked | `ralvafi`, `ralvagym`, `ralvapass` — the published `identitygin`/`identityclient`/`notifierclient` still import the retired paths |
| Sources | 20 archived; zips in `~/Dev/active/libraries/ralvarez-go/archived/zips/` |
| Pending | `identityclient`, `identitygin`, `identityotel`, `notifierclient` still in their own repositories |

## The target

```
identity/                    THE FRAMEWORK — generic, no wire, no client
  identity/v3                domain, verifier, Observer port, ops CLI        (does not move)
  identity/otel              adapts the Observer port to otel
  identity/gin               middleware only: RequireAuth, claims, cookies, CSRF, audit

ralvapass/                   THE DEPLOYMENT — implements identityv1
  identity/                  the service (handlers, pools, applications, REST admin)
  internal/conformance       one suite, every transport, against the real server
  client/                    the port
    wire/  connectrpc/  grpc/  rest/
  gin/                       the sign-in flows an app mounts

notifier/                    THE FRAMEWORK — delivery library, no cmd/
  channel/ health/ memory/ postgres/ notifiertest/

ralvasend/                   THE DEPLOYMENT — implements notifierv1 + notifieradminv1
  notifier/                  the service
  client/                    the port + the Connect transport

contracts (ralvarez-apis)    the published language, owned by neither side
```

Module dirs sit at the root of each repository — **no `pkg/`**: the module path becomes permanent at
every call site, and `internal/` already marks what is private.

## Workstreams

### A — the identity split (`4yha4d`, `khj1qz`)

The detailed plan is `identity/docs/plans/2026-11-13-identity-surfaces-onto-lib.md`. Summary:

1. `identitygin` splits: root → `identity/gin`, `flows/` → `ralvapass/gin`.
2. `identityotel` → `identity/otel`.
3. `identityclient` → `ralvapass/client` + `client/connectrpc`; the deprecated facade becomes the port.
4. All of them rewritten onto `go.ralva.dev/lib`; `flows/rest_test.go` fixed while it moves.
5. Tag: `identity/gin`, `identity/otel`, `ralvapass/client`, `ralvapass/client/connectrpc`,
   `ralvapass/gin`.
6. Archtest in `identity`: the framework modules import no `contracts`, `connect`, `grpc` or client.

Exit: the three blocked consumers build and test on `lib`; `identity/v3` still has no `contracts`.

### B — the notifier split

Shorter, because there is one transport and no flows.

1. `notifierclient` → `ralvasend/client` (single package: `client.go`, `pusher.go`, `prune.go`,
   `tokenfunc.go`), rewritten onto `lib/email`, `lib/webpush`, `lib/rpc/connectrpc`.
2. Tag `ralvasend/client/vX.Y.Z`.
3. **`ralvasend` adopts the `notifier` library.** Today the deployment does not import
   `go.ralva.dev/notifier` at all, so the delivery logic lives twice. This is the largest piece of
   duplication left in the estate and the reason the framework/deployment split is worth having.

Exit: `ralvasend` imports `notifier` for delivery and `ralvasend/client` is the only client of its
API.

### C — the last consumers (`qt73nq`)

After A and B: `ralvafi`, `ralvagym`, `ralvapass`, plus the two library repositories `identity` and
`notifier` themselves.

```sh
GOTOOLCHAIN=go1.27.3 scripts/adopt-lib.sh <repo>
go test ./...
```

Exit: `go.ralva.dev/<kit>` appears in no repository's graph; `task paths:check` clean in `lib`.

### D — pgx (`4tw613`)

`identity/v3` implements `BatchResults.Tx`, releases, then `outbox` and `webpush` leave the 5.11 hold.
Not on the critical path: the estate works at 5.11 today.

### E — the decisions

`02jb3d` `stylecheck`/`governance` in `lib` or not · `vq3bdd` `protobuf` into `contracts` · `h2007j`
`ports` · `ry1w3j` — answered by A: the port now lives in `ralvapass/client` · `vabpfq` tag dates ·
`fsyvyf` stale rsk binaries.

## Ordering

```
A1 identitygin split ─┬─▶ A5 tag ─┬─▶ C: ralvafi, ralvagym, ralvapass
A3 identityclient ────┘           │
B1 notifierclient ────┬─▶ B2 tag ─┘
                      └─▶ B3 ralvasend adopts notifier   (independent, can run in parallel)
D pgx ──────────────────────────────── after A, any time
E decisions ─────────────────────────── whenever
```

A and B are independent of each other and both unblock C. B3 is the only piece with no dependency on
the migration and the largest payoff.

## Done when

- `go.ralva.dev/lib` is the only plumbing namespace; no repository requires a `go.ralva.dev/<kit>`.
- Every product is a framework library plus a deployment that owns its client, its flows and its
  conformance suite.
- `contracts` is the only home of `.proto`; `lib` holds no proto sources and no generated wire code.
- Every repository's gates are green: `task lint test` (apps), `task build test lint` (libraries).

## Risks

- **A1 touches every caller of `identitygin` twice** (path + package split). Do both in one change per
  app.
- **`ralvapass` and `ralvasend` start releasing libraries as well as deployables.** Keep `vX.Y.Z` for
  the deployable and `<module>/vX.Y.Z` for the libraries.
- **Two transports can drift** — the conformance suite is the guard, not the conversion code.
- **B3 changes delivery behaviour in a running service.** Land it behind the library's existing tests
  and compare the outbox events before and after.
- **The tag trap**: never move a published tag; bump the version.

## Out of scope

- The domain models, the `v3` major, the schema in `contracts`.
- Any new product surface (a public REST API for identity, for instance).
- The archived repositories; they stay archived.
