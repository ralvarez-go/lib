---
title: Review the deadcode hits per module
priority: p2
section: libs
---
`deadcode -test ./...` reports exported functions with no in-repository caller. For a library that is
expected -- the caller is a consumer -- so each hit needs a decision, not a deletion:

- `wails/window.Options`, `lifecycle.Group.Context`, `webpush/migrate.NewProvider`: public API with
  no in-repo test. Either add a test or confirm a consumer uses it.
- `term/output.RenderOne`, `RenderRows`: check whether `Render` supersedes them.
- `term/confirm.StdioIsTerminal` + `isCharDevice`: reached only through other package functions.

Gate: every hit is either tested, documented as consumer-only, or removed.

### Decisions, 2026-11-13

`task deadcode` is now the repeatable command, and it is advisory: for a library it measures test
coverage of the exported API, not dead code, because nothing in a module is reachable from a `main`.
Every hit was also checked against the eleven consumer repositories (`rg --fixed-strings` over
`projects/…`, `identity`, `notifier`): none of them calls any of these symbols either.

| Hit | Decision |
|---|---|
| `lifecycle.Group.Context` | **tested** — `TestGroupContextIsCancelledWithTheFirstFailure` proves the accessor returns the group's context and carries the first failure as its cause |
| `rpc/grpc.StatusError`, `rpc/connectrpc.ConnectError` | keep — the client-side companion of the server's `ErrorMapper`; a client adapter surfaces the code and message the server sent |
| `rpc/{grpc,connectrpc}.HealthHandle.Shutdown` | keep — the graceful-stop half of the health server a service's `main` wires |
| `rpc/connectrpc.Reflector` | keep — gRPC reflection registration, a `main` concern |
| `term.StdioIsTerminal` | keep — documented as what callers pass to `Confirm` |
| `term/output.RenderOne`, `RenderRows` | keep — `Render` for a single item, and rows that are already built; both are the API of a CLI command |
| `wails/window.Options` | keep — converts the module's `Config` into the toolkit's window options, called when a shell creates a window |
| `webpush/migrate.NewProvider` | keep — the migration entry point a deployment calls |

No deletion: each is either tested now or is the consumer-facing half of a pair whose other half is
used in this workspace.
