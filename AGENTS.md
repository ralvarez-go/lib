# lib — agent guide

The house Go libraries as one repository: one module per library, served as
`go.ralva.dev/lib/<module>`. Previously one repository per module; the consolidation design is
[`docs/designs/2026-11-13-library-consolidation.md`](docs/designs/2026-11-13-library-consolidation.md).

## Commands

- `task modules` — list the workspace modules
- `task check` — the pre-commit gate: fmt, lint, `stdlib:check`, trivy
- `task test` (`-race`), `task test:short`, `task ci:local` (check + test)
- `task tag MODULE=http/rest VERSION=0.20.0`

Every task loops over the modules it finds; a task taking `MODULE` runs on one.

## House rules

- **One directory = one module = one package name** (ADR 0007 in ralvafi). Module path is
  `go.ralva.dev/lib/` + directory.
- **No `kit` suffix, no `go` segment.** A group directory names a capability, a leaf names a
  vendor (`http/gin`, `rpc/grpc`, `db/postgres`). A group exists only when it has a second real
  child.
- **One module per vendor inside a group.** Merging vendors into one module puts every vendor in
  every consumer's module graph.
- **The vocabulary modules stay stdlib-only**: `errkind`, `lifecycle`, `tick`, `resilience` import
  only the standard library and other modules of this workspace (`conv` is exempt: it carries
  `shopspring/decimal`). A dependency goes in the adapter that needs it. `task stdlib:check` is the
  gate.
- **No package-level mutable state, no `init()`, config structs over options, sentinels compared
  with `errors.Is`.** Same as the source repositories.
- **Additive changes only.** Run `git diff <prev-tag>` and check the public API before tagging; the
  identity v1.5.0 release shipped 17 unreleased commits under an "additive" label.
- **Each module keeps its own `CHANGELOG.md`** and its own tag line.
- Extend a module only when a second consumer imports it.
- **`task deadcode` is advisory.** For a library it reports exported API that no test calls, which is
  normal for consumer-facing helpers — the caller lives in another module. A hit is a prompt to add a
  test or confirm a consumer uses it, never a reason to delete on sight.

## Skills

`go-architect` for Go, `sql-architect` for `db/*`, `gin-architect` / `grpc-architect` /
`mcp-architect` / `rest-api-architect` for the transport modules, `docker-architect` and
`secrets-architect` where they apply.
