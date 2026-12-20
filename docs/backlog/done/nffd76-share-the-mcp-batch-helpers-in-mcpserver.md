---
title: Share the MCP batch helpers in mcpserver
priority: p1
section: libs
topics:
    - mcp
---
Every personal MCP server reimplemented batch calls on its own: a generic middleware in `ralvafi` (`mcpbatch.Enable`), a `runBatch` + envelope helper in `ralvaskills` and `ralvadocket`, another pair in `autoreports`, a handler-level batch in `ralvabacklog`, and a hand-written loop in `unsmcp`. The envelopes differ (some carry `index`, some `status`, some sanitize errors differently), and each copy drifts.

Scope:
- Add a `batch` package to `go.ralva.dev/lib/mcpserver` with `ItemResult[T]` (`index`, `ok`, `value`, `error`) and `BatchResult[T]` (`results`, `succeeded`, `failed`).
- `RunBatch(items, fn)`: ordered, continues after a failed item, no logger.
- `CheckForms(hasSingle, len(items))`: exactly one form, with the two standard errors.
- `UnionInputSchema[In]()`: the single-fields-or-`items` input schema as `oneOf` (`jsonschema-go` is already a dependency).
- A progress helper (read the token from `_meta`, call `NotifyProgress`) and, optionally, the ralvafi-style `Enable(server, schemas)` middleware for schema-driven servers.
- Migrate at least one consumer (ralvafi or ralvaskills) and note the envelope change in its changelog.

Done when the package is tagged in the lib, one personal repo consumes it, and its tests pass.

Note: Automation Labs does not import `go.ralva.dev/lib`; the equivalent for its MCPs belongs to `planttalk/busbar/mcpserver` (busbar backlog), not here.

Status 2026-12-20: `mcpserver/batch.go` now provides `ItemResult[T]`, `BatchResult[T]`, `RunBatch`, `CheckForms`, `UnionInputSchema[In]` and `NotifyProgress`, with tests; the mcpserver package lint is clean (the only remaining issue is a pre-existing `mcphttp/edge.go` fieldalignment). Remains: tag a new mcpserver version and migrate one consumer.

Status 2026-12-20 (done): tagged `mcpserver/v0.19.0` and migrated ralvaskills (`bd2803d`) to the shared `RunBatch`/`CheckForms`/envelope types.
