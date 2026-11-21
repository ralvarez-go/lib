---
adr: 2
status: accepted
date: 2026-11-21
project: lib
---

# ADR-0002: A vendor adapter is its own module only under a group

**Status**: Accepted
**Date**: 2026-11-21
**Deciders**: ralvarezdev

## Context

[ADR-0001](0001-one-library-repository.md) rule 5 says a module boundary is a dependency set, and the
house rules add "one module per vendor inside a group". The tree applies that to `http/`, `db/` and
`rpc/` — `http/{gin,nethttp,rest}`, `db/{postgres,sqlite}`, `rpc/{connectrpc,grpc}` are separate
modules — and does not apply it to `email/`, `outbox/`, `secrets/` and `ratelimit/`, where `smtp`,
`memory`, `postgres`, `openbao` and `valkey` are packages of the capability module.

A naming review on 2026-11-21 read that as an inconsistency. It is a decision that had no record, so
the next reader would either "fix" it or re-argue it from scratch. The measured cost is below; the
reason is what the adapter imports.

## Decision

A vendor adapter becomes its own module only when its parent is a **group**: a directory that holds
nothing but adapters and has no package of its own. A **capability module** — a module at the root of
its own directory that declares the port (`outbox.Queue`, `email.Mailer`, `ratelimit.Limiter`,
`secrets.Store`) — keeps its adapters as subpackages.

The distinction is the import edge. Under a group, `http/gin` and `http/rest` share no package, so
each leaf is a complete module with its own graph. Under a capability, every adapter imports the
parent's types; keeping them together is one tag and one release note per change instead of one per
vendor, and a consumer of the capability almost always wants exactly one adapter.

Test helpers follow the same test one level down: a helper that another module imports, or that pulls
a test container the runtime module must not carry, is its own module (`db/postgres/pgtest`,
`ratelimit/valkeytest`); a helper used only by its own module's tests stays a package
(`outbox/storetest`, `secrets/storetest`).

## Consequences

- The graph cost is real, and it is why this needed a decision rather than a sentence. Build list
  with `GOWORK=off`: `outbox` 152 modules (pgx), `ratelimit` 87 (valkey-go), `email` 16 (go-mail),
  `secrets` 1. A consumer that uses `outbox/memory` still resolves pgx in its build list and
  `go.sum`; its binary does not, because `go list -deps ./memory` names no pgx package.
- The trigger to move one adapter out is a consumer that imports the capability and no adapter
  pulling the driver — the same consumer-driven gate as the `term` boundary
  ([design](../designs/2026-11-21-term-format-split.md)). Not a diff size, not a version.
- `secrets` is the cheap case and shows the rule is about the adapter, not the capability: its only
  adapter is HTTP from the standard library, so the module graph is one module.
- A capability that gains a second vendor adapter gains one package, not one module, unless the
  vendor dependency is one the capability's other consumers must not resolve.

## Links

- [ADR-0001: one repository, many modules](0001-one-library-repository.md), rules 3–5
- [Design: splitting `term`](../designs/2026-11-21-term-format-split.md) — the consumer-driven gate
  for a new module boundary
- [Design: library consolidation](../designs/2026-11-13-library-consolidation.md) — the naming audit
  this clarifies
