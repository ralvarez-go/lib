# lib

The house Go libraries: one module per library, served as `go.ralva.dev/lib/<module>`.

Previously 29 single-module repositories under `~/Dev/active/libraries/ralvarez-go/`. They are
consolidated here so a change to the shared core is one commit instead of six tagged releases, while
each module keeps its own `go.mod`, tags and `CHANGELOG.md`.
[The consolidation design](docs/designs/2026-11-13-library-consolidation.md) has the reasoning and
the old-to-new map.

## Layout

```
go.work              # use ./... — every module in the workspace
http/rest            # go.ralva.dev/lib/http/rest
http/gin             # go.ralva.dev/lib/http/gin
rpc/grpc             # go.ralva.dev/lib/rpc/grpc
db/postgres          # go.ralva.dev/lib/db/postgres
errkind              # go.ralva.dev/lib/errkind
...
```

A directory is a module when it holds a `go.mod`, and the directory name is the package name
(ADR 0007 in ralvafi). Module path = `go.ralva.dev/lib/` + directory.

## Naming

1. **No `kit` suffix and no `go` segment.** The host already says `go`; the leaf names the thing.
2. **A group directory is a capability; a leaf is a vendor.** `http/gin`, `rpc/grpc`, `db/postgres`.
   Same shape as the adapter rule in `go-architect` (`client/rest`, `client/grpc`).
3. **A group exists only when it has a second real child.** `http/` earns it (`nethttp` is next).
   `config`, `messaging`, `desktop` and `mcpserver` stay flat with the vendor hidden behind the
   capability name.
4. **One module per vendor inside a group.** A single `http` module holding gin *and* nethttp would
   put gin in every nethttp consumer's `go.sum` and module graph.

### Import aliases

When a file imports both the vendor and our leaf, ours takes the `lib` suffix:

| Module | Package | Alias |
|---|---|---|
| `http/gin` | `gin` | `ginlib` |
| `rpc/grpc` | `grpc` | `grpclib` |
| `db/sqlite` | `sqlite` | `sqlitelib` |
| `http/rest`, `rpc/connectrpc`, `db/postgres`, `mcpserver`, `config`, `messaging`, `desktop` | same | none |

## The stdlib-only rule

The vocabulary modules may import only the standard library and other modules of this workspace:
`errkind`, `lifecycle`, `tick`, `resilience`. `task stdlib:check` enforces it with `go list -deps`
and CI runs it.

Everything else is an adapter and pulls its vendor (`http/gin` gin, `db/postgres` pgx, `term`
bubbletea, …). A dependency belongs in the adapter, never in the vocabulary.

`conv` is the one exception — it carries `shopspring/decimal`, a pure-Go value type. Splitting
`conv/decimal` out would put it back in the rule.

## Commands

Every task runs over the whole workspace unless it takes `MODULE`.

```sh
task modules        # list the workspace modules
task build          # go build ./... per module
task test           # go test -race -count=1 ./... per module
task test:short     # -short, skips container-backed tests
task lint           # golangci-lint per module
task fmt            # goimports (-local go.ralva.dev/lib) + gofmt per module
task tidy           # go mod tidy per module, then go work sync
task stdlib:check   # the vocabulary modules stay dependency-free
task scan           # trivy: vulnerabilities + secrets
task check          # fmt + lint + stdlib:check + scan
task ci:local       # check + test
```

## Adding a module

1. `mkdir <path>`, add a `go.mod` declaring `module go.ralva.dev/lib/<path>` and `go 1.27.3`.
2. `go work use ./<path>` (or `go work use ./...`).
3. Add a `CHANGELOG.md`, a package comment and tests. `task check`.
4. `task tag MODULE=<path> VERSION=0.1.0`.

## Releases

Tags are per module: `http/rest/v0.20.0`, `db/postgres/v0.14.0`. Independent versioning survives —
`term` moves fastest and must not drag the rest. `task tag MODULE=… VERSION=…` validates the semver,
tags and pushes.

## Status

23 modules are grafted with their history: the vocabulary (`errkind`, `conv`, `tick`, `lifecycle`,
`resilience`), the transports (`http/rest`, `http/nethttp`, `http/gin`, `rpc/grpc`,
`rpc/connectrpc`, `mcpserver`), the data layer (`db/postgres`, `db/sqlite`, `outbox`), the
platform (`config`, `nats`, `wails`, `term`, `protobuf`) and the rest (`email`, `webpush`,
`ratelimit`).

Not grafted, by decision: `stylecheck` (was `stylekit`) and `governance` (was `repokit`) — they are
repository tooling rather than library code, and move only after the rest is settled
([migration order, step 7](docs/designs/2026-11-13-library-consolidation.md#migration-order)).
