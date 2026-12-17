# lib

The house Go libraries: one module per library, served as `go.ralva.dev/lib/<module>`.

Previously 29 single-module repositories under `~/Dev/active/libraries/ralvarez-go/`. They are
consolidated here so a change to the shared core is one commit instead of six tagged releases, while
each module keeps its own `go.mod`, tags and `CHANGELOG.md`.
[The consolidation design](docs/designs/2026-11-13-library-consolidation.md) has the reasoning and
the old-to-new map.

Eleven repositories build against these modules and no consumer carries a `replace`:
`ralvabacklog`, `autoreports`, `ralvaskills`, `ralvadocket`, `ralvasend`,
`repuestos-edge-insiders`, `identity`, `notifier`, `ralvagym`, `ralvapass` and `ralvafi`.

## Setup

```sh
mise install
go env -w GOPRIVATE='github.com/ralvarezdev/*,go.ralva.dev/*'
```

`GOPRIVATE` is not optional: the modules are published from a private remote, so without it `go get`
and `go mod tidy` for a version that is not already in the module cache go through `proxy.golang.org`
and fail with `could not read Username for 'https://github.com'`. It is a `go env -w` setting, not a
repository file, so a new machine gets it from here or from `task deps:check` failing.

## What is not here

A module lives with the thing it is a surface *of*: the framework owns what works without a
deployment, the deployment owns what only exists because it runs
([the estate plan](docs/plans/2026-11-13-estate-surfaces-plan.md)).

| Module | Lives in | Why it is not in `lib` |
|---|---|---|
| `identity/v3`, `identity/gin`, `identity/otel` | `ralvarez-go/identity` | the framework: domain, middleware, the otel adapter |
| `ralvapass/client`, `ralvapass/flows` | `ralvarez-apps/ralvapass` | the deployment's client and its sign-in flows |
| `ralvasend/client` | `ralvarez-apps/ralvasend` | same, for the delivery deployment |
| `notifier` | `ralvarez-go/notifier` | the delivery framework itself |
| `contracts` | `ralvarez-apis/contracts` | the published language the service and the client both compile against |
| `protobuf` (the common `.proto` sources) | `ralvarez-apis/contracts` | `.proto` sources and their generated Go belong with the schemas they publish, not in a Go plumbing repo |

Their tags follow the same directory rule as here: `gin/v0.11.1`, `otel/v0.3.1`,
`client/v0.21.1` — the directory, never the module path.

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
3. **A group exists only when it has a second real child.** `http/` earns it (`gin`, `nethttp`),
   and `config/` (`config/viper`). `nats`, `wails`, `term` and `mcpserver` stay flat: either the
   vendor is the whole capability, or the capability name hides it (`term` for bubbletea and friends).
4. **One module per vendor inside a group.** A single `http` module holding gin *and* nethttp would
   put gin in every nethttp consumer's `go.sum` and module graph.

### Import aliases

When a file imports both the vendor and our leaf, ours takes the `lib` suffix:

| Module | Package | Alias |
|---|---|---|
| `http/gin` | `gin` | `ginlib` |
| `rpc/grpc` | `grpc` | `grpclib` |
| `db/sqlite` | `sqlite` | `sqlitelib` |
| every other module | its directory name | none |

The alias is per file, not a global rule: a subpackage or a local package with the same leaf takes a
local disambiguator instead (`restlib`, `natslib`, `termlib`, `tkcli`, `termkitconfig`), and
`go.ralva.dev/identity/gin` is always `identitygin` because its package is `gin`.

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

Tags are per module and named after the directory: `http/rest/v0.21.1`, `db/postgres/v0.14.1`.
Independent versioning survives — `term` moves fastest and must not drag the rest.
`task tag MODULE=… VERSION=…` validates the semver, tags and pushes.

- **Cut the tag after the commit it releases.** `v3.5.0` in `identity` was tagged on the fix and
  shipped the old imports, which put all three consumers back on the wall.
- **Never move a published tag.** It breaks every consumer's checksum; bump the version instead.
- **A `require` at `v0.0.0` forces a fetch even for a workspace module.** While a module is
  unpublished, `go work use ./<path>` it and require nothing; after publishing, pin the real version
  and no `replace`.
- `tag.gpgSign = true` hangs without a pinentry. The existing tags are lightweight, so cut them with
  `git -c tag.gpgSign=false tag …` from an agent.
- Verify a published tag from a throwaway cache, not yours:

  ```sh
  GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0
  ```

## Status

27 modules are grafted with their history and published: the vocabulary (`errkind`, `conv`, `tick`,
`lifecycle`, `resilience`), the transports (`http/rest`, `http/nethttp`, `http/gin`, `rpc/grpc`,
`rpc/connectrpc`, `mcpserver`), the data layer (`db/postgres`, `db/postgres/pgtest`, `db/sqlite`,
`outbox`, `webpush`), the platform (`config`, `config/viper`, `nats`, `wails`, `term`, `obs`,
`secrets`, `ratelimit`, `email`, `auth`) and the test helper (`ratelimit/valkeytest`). Every
consumer in the list above compiles against these tags with no `replace`.

Not grafted, by decision: `stylecheck` (was `stylekit`) and `governance` (was `repokit`) — they are
repository tooling rather than library code, and move only after the rest is settled
([migration order, step 7](docs/designs/2026-11-13-library-consolidation.md#migration-order)).
