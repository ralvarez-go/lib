---
adr: 1
status: accepted
date: 2026-11-13
project: lib
---

# ADR-0001: One library repository, many modules, named for their subject

**Status**: Accepted
**Date**: 2026-11-13
**Deciders**: ralvarezdev

## Context

The house Go libraries were 29 single-module repositories under `~/Dev/active/libraries/ralvarez-go/`.
`corekit` was the hub: six modules required it, so one change there was six tags plus a `go.mod` edit
in every consumer, done by hand. The versions were released in lockstep by hand too (every kit on
`corekit v0.6.0`), and drift started as soon as nobody babysat (`restkit@v0.20.0` published while
`ralvafi` pinned `v0.19.0`). A cross-library refactor was N pull requests.

The consolidation is a path rename: a `go-import` meta tag has no subdirectory field, so a module's
path is the repository's vanity prefix plus its directory. One repository forces
`go.ralva.dev/<module>` to become `go.ralva.dev/lib/<module>`, which is a MAJOR for every module and a
rewrite in every consumer. That is why it needed a decision record and not only a design.

## Decision

1. **One repository, one module per library**, served as `go.ralva.dev/lib/<module>`, independently
   tagged `<dir>/vX.Y.Z`. Not one module: independent versioning has to survive (`term` moves
   fastest and must not drag the rest), and not 29 repositories: the hub made every change six
   bumps.
2. **No `kit` suffix, and no `go` segment.** The host already says `go`; the leaf names the thing.
3. **A group directory is a capability, a leaf is a vendor**, and a group exists only when it has a
   second real child (`http/gin`, `http/nethttp`, `http/rest`; `rpc/grpc`; `db/postgres`).
4. **The module is named for its subject.** A vendor type as an *operand* does not change the subject
   (`conv.DecimalPtr` takes a `decimal.Decimal`); a vendor type in the *API surface* does
   (`Client.Conn() *nats.Conn`, `Options() application.WebviewWindowOptions`) — the module is then
   that vendor's adapter and takes its name. `service` failed differently: it named a category of
   thing, not a job, so `svckit` became `lifecycle`.
5. **A module boundary is a dependency set.** Merge when two things pull the same dependencies, keep
   them apart when one pulls a framework the other must not carry. That is why `idempotency` stays
   three packages and `http/gin` is not part of `http/rest`.
6. **The vocabulary modules import only the standard library** (and other modules of this workspace):
   `errkind`, `lifecycle`, `tick`, `resilience`. `conv` is exempt — `shopspring/decimal`. `task
   stdlib:check` enforces it.
7. **Out of this workspace**: `identity` (a domain library) and its `client`/`gin`/`otel` surfaces,
   `notifier` + `client`, and `contracts` — they share a domain or a release train with a deployable,
   not with plumbing. `stylecheck` and `governance` are deferred: repository tooling may not belong
   here at all.
8. **Retired paths fail the build.** `task paths:check` rejects any `go.ralva.dev/` import that is
   not `go.ralva.dev/lib/...` or one of the three that stay out; a retired path otherwise resolves
   from the module cache and links a second copy of the code.
9. **The source repositories are archived, never deleted**, so released tags keep resolving.

## Consequences

- Every consumer's import paths change once. The old tags keep resolving on both vanity hosts, and
  the archived repositories keep their history and tags.
- The identity library (`go.ralva.dev/identity/v3`) stays a framework-free domain; `ralvapass` is the
  deployable that wraps it, and `identity/{client,gin,otel}` share its release train.
- `go.work` carries `replace … v0.0.0 => ./<module>` until the modules are published: a require on an
  unpublished private module cannot be resolved by the module graph, only by the workspace.
- The directory-name rule of ralvafi's ADR-0007 applies here unchanged: a directory is named after
  its package.
- A stale import path is now a failing check rather than a silent second copy — the one failure mode
  this migration actually produced.

## Links

- Design and the old-to-new map: [`../designs/2026-11-13-library-consolidation.md`](../designs/2026-11-13-library-consolidation.md)
- Queue: [`../backlog/project.md`](../backlog/project.md)
