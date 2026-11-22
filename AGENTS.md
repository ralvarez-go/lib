# lib — agent guide

The house Go libraries as one repository: one module per library, served as
`go.ralva.dev/lib/<module>`. Previously one repository per module; the consolidation design is
[`docs/designs/2026-11-13-library-consolidation.md`](docs/designs/2026-11-13-library-consolidation.md).

## Commands

- `task modules` — list the workspace modules
- `task check` — the pre-commit gate: fmt, lint, `stdlib:check`, trivy
- `task status:untagged` — advisory: modules whose own files changed since their latest tag; a
  release window ends when it prints nothing (`-- --strict` to fail)
- `task test` (`-race`), `task test:short`, `task ci:local` (check + test)
- `task tag MODULE=http/rest VERSION=0.21.1`

Every task loops over the modules it finds; a task taking `MODULE` runs on one.

## Where a module lives

**A module lives with the thing it is a surface of.** The framework owns what works without a
deployment (`identity/v3`, `identity/gin`, `identity/otel`, `notifier`); the deployment owns what only
exists because it runs (`ralvapass/{client,flows}`, `ralvasend/client`, the services). Those live in
their own repositories, not here. `contracts` is the published language: the service and its client
both compile against it, neither owns it. The table is in
[`README.md#what-is-not-here`](README.md#what-is-not-here).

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
- **Tag after the commit, never before.** A tag names a commit; cutting it on the previous one ships
  the old code. **Never move a published tag** — it breaks every consumer's checksum; bump instead.
- **A `require` at `v0.0.0` forces a fetch even for a workspace module.** While unpublished,
  `go work use ./<path>` and require nothing; after publishing, pin the real version, no `replace`.
- **Tags are the directory**, not the module path: `http/rest/v0.21.1`. `tag.gpgSign = true` hangs
  without a pinentry, and the existing tags are lightweight: `git -c tag.gpgSign=false tag …`.
- **Verify a published tag from a throwaway cache**, not yours:
  `GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0`.
- **A container-backed test lives in `<module>/tests/<package>`**, its own module requiring the parent
  and the test helper (`pgtest`, `valkeytest`), so the parent's `go.mod` never lists testcontainers.
  One directory per package. These modules are never tagged; the release scripts skip them.
- Extend a module only when a second consumer imports it.
- **`task deadcode` is advisory.** For a library it reports exported API that no test calls, which is
  normal for consumer-facing helpers — the caller lives in another module. A hit is a prompt to add a
  test or confirm a consumer uses it, never a reason to delete on sight.

## Skills

`go-architect` for Go, `sql-architect` for `db/*`, `gin-architect` / `grpc-architect` /
`mcp-architect` / `rest-api-architect` for the transport modules, `docker-architect` and
`secrets-architect` where they apply.
