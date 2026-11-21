---
status: draft
project: lib
date: 2026-11-13
related: []
---

# One library repo — `go.ralva.dev/lib`

The house libraries are 29 single-module repositories under
`~/Dev/active/libraries/ralvarez-go/`. This design consolidates them into one repository holding
one module per library, served as `go.ralva.dev/lib/<module>`, and drops the `kit` suffix in favour
of `<capability>/<vendor>` paths.

Supersedes nothing: the module APIs, wire compatibility and release notes in ralvafi's
`docs/designs/2026-09-29-house-kits-design.md` still hold, and the 2026-11-13 style-gates
continuation prompt (`docs/plans/2026-11-13-continuation-prompt-stylekit-repokit.md`) still owns
`stylecheck` and `repokit`. Only the repository topology and the module names change.

## Why

- **`corekit` is the hub.** `ginkit`, `restkit`, `grpckit`, `mcpkit`, `pgkit` and `connectrpckit`
  all require it. One change there is six module bumps plus a `go.mod` edit in every consumer, done
  by hand.
- **The versions are already released in lockstep.** Every kit in ralvafi sits on exactly
  `corekit v0.6.0` / `ratelimit v0.8.0`. That coordination is manual today; one repository makes it
  a commit instead of six pull requests.
- **Drift starts as soon as nobody babysits.** `restkit@v0.20.0` exists while ralvafi pins
  `v0.19.0`.
- **The scale is small.** 13.7k LOC across the nine main kit root packages; the whole library set
  is comfortable for one repository.
- **Cross-library work is currently N pull requests.** The `corekit` split below, or any
  `corekit` → adapter refactor, is one commit when the modules are siblings.

## The constraint that shapes the migration

A `go-import` meta tag has no subdirectory field: the module path is the repository's vanity
prefix plus the directory, so the repository root is 1:1 with a prefix. `go.ralva.dev/corekit` can
therefore only live at the root of repository `corekit`. Consolidation forces a path change —
`go.ralva.dev/lib/<module>` — which is a MAJOR for all 22 modules and a one-time rewrite in the 12
consuming repositories.

Accepted: the rename is mechanical (`gofmt`-safe import rewrite), and this is the only window in
which it is cheap.

Host: modules declare `go.ralva.dev`, the default for new tags under go-vanity ADR 0002
(`serve-every-module-on-every-host`, in `ralvarez-infra/go-vanity`). `go.ralvarez.dev` keeps
serving old tags and resolves the new modules too, but a module's declared path is what every
consumer types forever, so it is decided once, here.

## Repository

`github.com/ralvarez-go/lib`, served as `go.ralva.dev/lib`.

The host already says "go", so the path segment must not repeat it — no `go/`, no `golibs/`.
Considered:

| Segment | Verdict |
|---|---|
| `lib` | chosen: no stutter, singular reads better in a path, no connotation |
| `libs` | equivalent; plural is more common, singular is more Go-ish |
| `x` | rejected: Go gives `x/` a lenient compatibility promise, and `x/exp` set the connotation. These are production libs for 12 repositories |
| `go`, `golibs` | rejected: the host already says `go` |

The repo name is not bound to the prefix — the vanity server can map a prefix to a differently
named repository (Google serves `cloud.google.com/go` from `google-cloud-go`). Keep them equal
(`lib`) unless a separate GitHub name is worth the special case in `modules.js`.

Layout: `go.work` at the root with `use ./...`, one directory per module, a single
`.golangci.yml`, `mise.toml`, `Taskfile.yml` and CI that runs lint/test/archtest across the matrix
of modules.

## Module map

One module per library. `was` is the current repository name.

| Module path (`go.ralva.dev/lib/…`) | Was | Notes |
|---|---|---|
| `http/rest` | `restkit` | stdlib only. `problem`, `etag`, `client`, `httpcache`, `httpx`, `idempotency` stay as subpackages |
| `http/gin` | `ginkit` | the gin adapter. `cors`, `etag`, `gzip`, `idempotency`, `ratelimit`, `secureheaders`, `testkit` stay as subpackages |
| `http/nethttp` | — | future stdlib adapter; the reason `http/` is a group |
| `rpc/grpc` | `grpckit` | `grpcretry` subpackage |
| `rpc/connectrpc` | `connectrpckit` | leaf stays `connectrpc`: the SDK's package is `connect` |
| `db/postgres` | `pgkit` | `pgerr`, `idempotency`, `pgtest`, `migrate` |
| `db/sqlite` | `sqlitekit` | `migrate` |
| `mcpserver` | `mcpkit` | `mcphttp`, `mcpapp`, `httpguard`, `mcpserver` |
| `config` + `config/viper` | `viperkit` | root: env decoding and `*_FILE` secrets, vendor-free; `viper`: the binding whose API takes `*viper.Viper` |
| `nats` | `natskit` | `Client.Conn` returns `*nats.Conn`, so the module is named for the client (alias `natslib`) |
| `wails` | `wailskit` | `window.Options` returns `application.WebviewWindowOptions`, so the module is named for the toolkit (alias `wailslib`) |
| `term` | `termkit` | `output`, `chart`, `cli`, `form`, `history`, `markdown`, `session`, `prefs`, `config`, `dates`, `huhform` |
| `errkind` | `corekit` (error, issue, kind, classifier) | the classified-error taxonomy: `Error`, `Issue`, `Severity`, `Kind`, `Class`, `Classifier` |
| `conv` | `corekit/xconv` + `saturate.go` | pointers, `MapSlice`, parse/format, saturating ints |
| `lifecycle` | `svckit` | serving and shutdown: `Group`, `Serve`, `NotifyContext`, `ExitCode`, `Probe` |
| `tick` | `tick` | clocks, tickers, runner |
| `resilience` | `resilience` | `backoff`, `retry`, `supervise` — one family sharing `backoff`, not a bucket; absorbs `outbox`'s duplicate `Delay`/`Jitter` |
| `outbox` | `outbox` | the pattern, minus the backoff helpers |
| `ratelimit` | `ratelimit` | shared by `http/gin` and `mcpserver` |
| `email` | `email` | unchanged |
| `webpush` | `webpush` | unchanged |
| `protobuf` | `protokit` | buf scaffolding, `proto/` + `gen/`; no Go package at the root |
| `governance` | `repokit` | repository artifacts, `cmd/diagrams`; `repokit` keeps the suffix this design drops |
| `stylecheck` | `stylekit` | Go source rules, `cmd` gate |

Not in `lib`:

| Module | Where | Why |
|---|---|---|
| `go.ralva.dev/identity` | identity repo | the identity **domain library** — users, tokens, 2FA, stores, the JWT verifier. A domain, not plumbing; `ralvapass` is the deployable that wraps it |
| `go.ralva.dev/identity/client`, `/gin`, `/otel` | identity repo | the product's Go surfaces. They import the library's types and its `auth/jwt` verifier, so they share its release train — and they never import `ralvapass`, so the service is free to move |
| `go.ralva.dev/notifier`, `/client` | notifier repo | deployable service and its client |
| `go.ralva.dev/contracts` | `ralvarez-apis` | generated API contracts, other organisation |

Three tiers, and the boundary between them is what makes a module generic:

1. **`lib`** — plumbing with no domain (`errkind`, `conv`, `http/rest`, `db/postgres`, `term`, …).
2. **`identity`** — a domain library. Product-specific but framework-free; any deployment of it, this
   one included, wraps it.
3. **`identityclient` / `identitygin`** — the identity product's client surfaces. Useless to anyone
   not running the identity service, so they belong to the identity repository, not to `lib`.

They stay three sibling modules, not subpackages of one: the boundary is the dependency set.
`identityclient` must stay framework-free (a CLI, a job or a gRPC service uses it without gin),
`identitygin` adds gin, `ginkit` and `restkit`, and `identityotel` does not depend on the client at
all — it adapts the library's `Observer` port to the OpenTelemetry API. Folding either into
`identityclient` would put a framework, or a tracing SDK, in every client consumer's graph.

`stylecheck` and `governance` stay two modules: the 2026-11-13 style-gates plan settles that they
are the two repo kits, one for source rules and one for repository artifacts. Both names change
(`stylekit` → `stylecheck`, `repokit` → `governance`), and that plan's text needs updating with them.

## Full tree (modules and nested packages)

`←` marks a package that moves or is renamed in this consolidation.

```
lib/
├── errkind/                     error taxonomy — flat (error, issue, kind, classifier)
├── conv/                        conversions, decimal helpers included
├── lifecycle/                   serving, shutdown, exit codes — flat
├── tick/                        clocks, tickers, runner — flat
├── resilience/
│   ├── backoff/
│   └── retry/
├── http/
│   ├── rest/                    problem+json, etag, httpcache, cursor, client
│   │   ├── problem/
│   │   ├── etag/
│   │   ├── httpcache/
│   │   ├── idempotency/         contract only, stdlib
│   │   └── client/
│   ├── nethttp/                 ← restkit/httpx
│   └── gin/                     cors, etag, gzip, idempotency, ratelimit, secureheaders
│       ├── cors/
│       ├── etag/
│       ├── gzip/
│       ├── idempotency/
│       ├── ratelimit/
│       ├── secureheaders/
│       └── gintest/             ← testkit
├── rpc/
│   ├── grpc/
│   │   └── retry/               ← grpcretry
│   └── connectrpc/
├── db/
│   ├── postgres/                root absorbs pgerr
│   │   ├── idempotency/         store + migrations/
│   │   ├── migrate/
│   │   ├── metrics/             ← pgmetrics
│   │   └── pgtest/
│   └── sqlite/
│       └── migrate/
├── mcpserver/                   root absorbs the mcpserver package
│   ├── http/                    ← mcphttp
│   ├── ui/                      ← mcpapp
│   ├── httpguard/
│   └── config/                  ← mcpconfig
├── config/                      env decoding and *_FILE secrets — flat
│   └── viper/                   ← viperconfig
├── nats/                        the NATS client (alias natslib)
├── wails/
│   └── window/
├── term/                        flat root: components, keymap, theme
│   ├── output/
│   ├── cli/
│   ├── form/
│   ├── huh/                     ← huhform
│   ├── datepicker/              ← dates
│   ├── chart/
│   ├── markdown/
│   ├── session/
│   ├── settings/                ← config
│   ├── prefs/
│   └── history/
├── email/
│   ├── smtp/
│   ├── logger/
│   └── memory/
├── webpush/
│   ├── vapid/
│   ├── migrate/
│   ├── postgres/{db,queries}/
│   ├── internal/testcontainer/  ← internal/testhelper
│   └── cmd/vapidgen/
├── outbox/
│   ├── memory/
│   ├── postgres/{,migrations}/
│   └── storetest/
├── ratelimit/
│   ├── memory/
│   ├── valkey/
│   └── valkeytest/
├── stylecheck/                  flat; the gate lives in the root
├── governance/                  ← repokit: diagrams/ + cmd/diagrams/
├── protobuf/                    proto/ + gen/, no Go package at the root
└── ports/                       open question: cmd/ports → cmd/allocate
```

## Naming audit

Checked against `go-architect` §10 and the adapter rules in `LAYOUTS.md`: no stutter with the
parent, no bucket word (`util`, `common`, `helpers`, `shared`, `types`, `model`, `core`, `app`), no
`port/` or `adapter/` folder, adapters named for role and protocol, `<tech>test` for test helpers, a
helper used once stays unexported.

| Today | Target | Kind | Why |
|---|---|---|---|
| `ginkit/testkit` | `http/gin/gintest` | banned word | `kit` is the suffix being dropped; `<tech>test` is the `net/http/httptest`, `pgxtest`, `sqlxtest` convention |
| `restkit/httpx` | `http/nethttp` (module) | clarity | `x` suffix, and it *is* the stdlib adapter this design reserves; `http/rest` stays framework-free |
| `mcpkit/mcpserver` | `mcpserver` root | stutter | `mcpserver/mcpserver` |
| `mcpkit/mcphttp` | `mcpserver/http` | stutter | the parent already says MCP |
| `mcpkit/mcpapp` | `mcpserver/ui` | banned word | `app` names a layer; the package provides UI extensions (`AddUIExtension`, `ResourceUIOf`) |
| `mcpkit/mcpconfig` | `mcpserver/config` | stutter | parent disambiguates; the doc comment says it is the *client* config |
| `grpckit/grpcretry` | `rpc/grpc/retry` | stutter | `grpc/grpcretry` |
| `natskit` | `nats` | subject | `Client.Conn` returns `*nats.Conn`: a capability name would hide a vendor the API does not (alias `natslib`) |
| `wailskit` | `wails` | subject | `window.Options` returns `application.WebviewWindowOptions` (alias `wailslib`) |
| `pgkit/pgerr` | `db/postgres` root | stutter | five helpers; a package named `errors` would shadow the stdlib at the call site |
| `pgkit/pgmetrics` | `db/postgres/metrics` | stutter | the parent already says Postgres |
| `viperkit/viperconfig` | `config/viper` | stutter | `config/viperconfig` names the vendor twice; the leaky `*viper.Viper` API belongs in a leaf that says so |
| `viperkit/envconfig` | `config` root | clarity | env decoding is the module's own job; only the viper binding needs a leaf |
| `termkit/huhform` | `term/huh` | clarity | two words mashed together, next to an unrelated `form`; a vendor-named child is the sanctioned shape (`http/gin`) |
| `termkit/dates` | `term/datepicker` | clarity | a noun with no job, and `Parse`/`Format` duplicate `conv` |
| `termkit/config` | `term/settings` | clarity | two `config` packages in one tree; the package loads `Settings` |
| `webpush/internal/testhelper` | `internal/testcontainer` | banned word | `helper`; it starts a container |
| `resilience/supervise` | `resilience/supervise` | keep | **corrected**: not a duplicate of `lifecycle.Group`. `lifecycle` runs siblings and stops them on the first failure; `supervise` restarts one function with `backoff` and a restart budget. Different job, and it depends on `backoff` |
| `repokit` | `governance` (or `repo`) | banned word | keeps the `kit` suffix; the style-gates plan must follow the new name |
| `ports/cmd/ports` | `ports/cmd/allocate` | stutter | `cmd/<verb>`, and the module name repeats |

Kept as they are, deliberately:

- `rest/{problem,etag,httpcache,client,idempotency}` — each names its job; `client` is the role the
  parent's protocol completes (`rest/client`).
- `gin/{cors,etag,gzip,ratelimit,secureheaders,idempotency}` and `db/postgres/{migrate,pgtest}`.
- `email/{smtp,logger,memory}`, `ratelimit/{memory,valkey,valkeytest}`,
  `outbox/{memory,postgres,storetest}` — role or protocol, one per adapter, which is the rule.
- `term/{output,cli,form,chart,markdown,session,prefs,history}`, `wails/window`,
  `identity/gin/flows`, `identity/client/connectrpc`, `webpush/{vapid,migrate,postgres}`.

Two packages that look like duplicates and are not:

- **`idempotency` stays in three places** (`http/rest/idempotency` contract, `db/postgres/idempotency`
  store, `http/gin/idempotency` middleware). One `idempotency` module would pull pgx into every gin
  consumer — rule 4 of the naming rules wins over the appearance of duplication.
- **`term/prefs` and `term/settings`** are different jobs: `prefs` is a file-backed store of
  remembered values, `settings` decodes a viper instance into session options.

Two names carry a known collision, both acceptable:

- `stylecheck` is also the name of `honnef.co/go/tools/stylecheck`. Importing both needs an alias;
  the name is still the most informative one.
- `http/gin/gintest` repeats "gin" the way `net/http/httptest` repeats "http" — stdlib precedent.

### Superseded 2026-11-21: three renames

Reviewed again once the packages had consumers. Three rows above reversed, for a reason the first
audit could not see from the source alone:

- `mcpserver/http` → `mcpserver/mcphttp`. Avoiding parent stutter cost every importer an alias:
  `httplib "go.ralva.dev/lib/mcpserver/http"`. That is the same trade row 228 already settled the
  other way as `http/nethttp` — repeat the parent rather than shadow the standard library. The file
  was named `mcphttp.go` all along.
- `mcpserver/config` → `mcpserver/clientconfig`. "The parent disambiguates" is true inside the module
  and false against `go.ralva.dev/lib/config`: `ralvafi`'s `internal/cli` already writes `config.`
  for two different packages across files. The doc comment has always said it writes the *client's*
  config.
- `email/logger` → `email/logmailer`. Listed as "role or protocol, one per adapter"; it names
  neither. It names the dependency (`slog`), while `smtp` and `memory` name the transport.

`mcpserver/ui` and `term/settings` keep the reasoning above. Released as `mcpserver/v0.14.0` and
`email/v0.9.0`.

## Naming rules

1. **No `kit` suffix, and no `go` segment.** The host carries "go"; the leaf names the thing.
2. **A group directory is a capability; a leaf is a vendor or a concrete thing.** Same shape as the
   adapter rule in `go-architect` (`client/rest`, `client/grpc`) and the house-kits precedent
   (framework-free core, `*gin` sibling adapts it).
3. **Create a group only when a second child is real or committed.** `http/` qualifies (`nethttp`
   is next). One-child groups are noise, and a vendor gets a leaf only where its type leaks: `config/viper`
   exists because `BindEnv` takes a `*viper.Viper`; `mcpserver` stays flat because MCP is a protocol,
   not a vendor.
4. **One module per vendor inside a group.** A single `http` module containing gin *and* nethttp
   would put gin in every nethttp consumer's `go.sum` and module graph. Dependency isolation is why
   the modules were separate repositories, and it survives the merge.
5. **Directory name = package name** — ralvafi's ADR 0007 (`name-directories-after-their-packages`)
   applies to every module here.
6. **The module is named for its subject.** If the subject is a vendor library, name it after the
   vendor (`http/gin`, `rpc/grpc`, `nats`, `wails`); if it is a capability, name it for the
   capability (`errkind`, `conv`, `lifecycle`, `term`, `mcpserver`). A vendor type used as an
   *operand* does not change the subject (`conv.DecimalPtr` takes a `decimal.Decimal`); a vendor type
   in the *API surface* does (`Client.Conn() *nats.Conn`, `Options() application.WebviewWindowOptions`),
   because the module is then that vendor's adapter. `service` fails this rule differently: it names
   a category of thing, not a job — the job is `lifecycle`.

### Import aliases

Where the consumer imports both the vendor and our leaf, ours takes the `lib` suffix. This is the
whole cost of rule 1 and is written once in the repository README.

| Module | Package | Alias at the call site |
|---|---|---|
| `http/gin` | `gin` | `ginlib` (files also import `github.com/gin-gonic/gin`) |
| `rpc/grpc` | `grpc` | `grpclib` |
| `db/sqlite` | `sqlite` | `sqlitelib` (rare) |
| `nats` | `nats` | `natslib` |
| `wails` | `wails` | `wailslib` |
| `http/rest`, `rpc/connectrpc`, `db/postgres`, `mcpserver`, `config` | same | none — no collision |

## The stdlib-only rule

The house-kits principle is "stdlib-only core, one adapter module per framework or technology".
Enforce it instead of hoping for it. Measured with `go list -deps` and `.Standard`, these modules
import only the standard library and this workspace today:

| Module | Was | Third-party imports |
|---|---|---|
| `errkind` | `corekit` root | none |
| `lifecycle` | `svckit` | none |
| `tick` | `tick` | none |
| `resilience` | `resilience` | `backoff`, `retry`, `supervise` — one family sharing `backoff`, not a bucket; absorbs `outbox`'s duplicate `Delay`/`Jitter` |
| `http/rest` | `restkit` | none (only the standard library's vendored `x/crypto`) |
| `governance` | `repokit` | none |

Do not check this with a grep for a dot in the import path: the standard library has versioned
paths (`crypto/internal/entropy/v1.0.0`), so that test reports stdlib packages as third-party.

`conv` is the exception. `corekit/xconv` imports `shopspring/decimal`, so `conv` cannot be in the
rule as it stands — either exempt it (the current choice: `decimal` is a pure-Go value type) or
split `conv/decimal` out and put `conv` back in.

The rule: **`errkind`, `lifecycle`, `tick` and `resilience` may import only the standard library and
other modules of this workspace**, checked in CI by `task stdlib:check`. `http/rest` and `repokit`
qualify today but are not required to stay that way.

Everything else pulls a vendor (`db/postgres` 72, `outbox` 65, `term` 59, `ratelimit` 53,
`http/gin` 35, `nats` 24, …). That is what the adapters are for.

This is the signal a `go/`-versus-`x/` prefix split would have carried, without the cost: a second
repository would put 6 modules behind a boundary that 18 others cross, re-creating the cross-repo
release ordering this design removes.

## Reorganisations inside the move

- **`corekit` dissolves.** It is the one catch-all name in the set: pointer helpers, date
  formatting, an error taxonomy, reflection classing and slice mapping under a name the style guide
  calls uninformative (`corekit.BoolPtr` reads like `util.BoolPtr`). It becomes `errkind` (the
  taxonomy, which is the majority of it) and `conv` (the conversions), with `saturate` going to
  `conv`.
- **`outbox` and `resilience` stop duplicating backoff.** `resilience` owns `Delay`, `Jitter`,
  `Backoff`; `outbox` imports them.
- **`resilience/supervise` stays in `resilience`.** Corrected after reading both: `lifecycle.Group`
  runs siblings and cancels them on the first failure (errgroup semantics); `supervise` restarts one
  function with `backoff`, a restart budget and panic recovery. They share a shape, not a job — and
  `supervise` imports `backoff`, so it belongs to the family that owns the policy.
- **`identityclient` / `identitygin` / `identityotel` collapse** into `identity/client`,
  `identity/gin`, `identity/otel`, which also removes the `identitygin` vs `ginkit` inconsistency
  (two spellings of "gin integration").
- **`notifierclient` becomes `notifier/client`.**
- **`ports` is an open question** (below): it is a tool, not vanity-hosted today.

## Tags and releases

- Tags are per module: `http/rest/v0.20.0`, `db/postgres/v0.14.0`. Independent versioning
  survives — `term` moves fastest and must not drag the rest.
- Each module keeps its own `CHANGELOG.md`.
- Tags carry forward the last version of the source repository (`restkit v0.19.0` →
  `http/rest/v0.20.0`), so consumers bump once and stay on the same line.
- Release: one task that tags the modules a commit touched.

## Migration order

1. Create `lib` with `go.work`, CI (including the stdlib-only check), lint config and the README
   naming rules. **Done** — scaffolding only, no modules yet.
2. Graft the vocabulary in dependency order — `errkind` + `conv` (done), `tick`, `lifecycle`,
   `resilience`. `git filter-repo --to-subdirectory-filter` per
   source repository, tags renamed to `<module>/<tag>`.
3. Graft the adapters: `http/rest`, `http/nethttp`, `http/gin`, `rpc/grpc`, `rpc/connectrpc`,
   `db/postgres`, `db/sqlite`, `mcpserver`, `config`, `nats`, `wails`, `term`, `email`,
   `webpush`, `outbox`, `ratelimit`, `protobuf`.
4. Vanity: replace the 20 library entries in `go-vanity/src/modules.js` with `lib` (22 if
   `stylecheck` and `governance` move too). The server
   already keys on the first path segment, so no code change; `OWNER_OVERRIDES` keeps `contracts`
   and the apps.
5. Rewrite the consumers in [Consumers to rewrite](#consumers-to-rewrite) — one window, then
   `task lint test` in each.
6. Archive the source repositories in [Repositories to archive](#repositories-to-archive) — archive,
   never delete, so old tags keep resolving.
7. **`stylecheck` and `governance` last, as their own decision.** They are repository tooling, not
   library code: `go.ralva.dev/repokit/cmd/diagrams` is consumed through a `tool` directive, and the
   style gate runs inside each repository's own test suite. By the time everything else has moved,
   ask whether either belongs in `lib` at all — a tool has no reason to share a workspace with
   `db/postgres`, and both may be better off staying standalone (or moving to their own tooling
   repository) than inheriting this tag scheme and release cadence. Migrate them only if the answer
   is yes, and only then update the style-gates plan's names.

## Consumers to rewrite

Every repository with a `go.mod` that requires a house module. Counts are the modules whose import
path changes; `contracts` and `identity/v3` keep their paths and are listed only where they appear
next to the others.

| Project | Path | Modules whose path changes |
|---|---|---|
| ralvafi | `ralvarez-apps/ralvafi` | 23 — the widest consumer: `connectrpckit`, `corekit`, `email`, `ginkit`, `grpckit`, `identityclient`, `identitygin`, `mcpkit` + `mcpconfig`, `natskit`, `notifierclient`, `outbox`, `pgkit`, `ratelimit`, `resilience`, `restkit`, `sqlitekit`, `stylekit`\*, `svckit`, `termkit`, `tick`, `viperkit`, `webpush` |
| ralvafi shell | `ralvarez-apps/ralvafi/shell` | 1 — `wailskit` |
| ralvagym | `ralvarez-apps/ralvagym` | 20 — ralvafi's set minus `notifierclient`, `sqlitekit`, `webpush` |
| ralvapass | `ralvarez-apps/ralvapass` | 17 — `connectrpckit`, `corekit`, `email`, `ginkit`, `grpckit`, `identityclient`, `natskit`, `notifierclient`, `outbox`, `pgkit`, `ratelimit`, `restkit`, `stylekit`\*, `svckit`, `tick`, `viperkit`, `webpush` |
| ralvasend | `ralvarez-apps/ralvasend` | 13 — `connectrpckit`, `corekit`, `email`, `grpckit`, `natskit`, `outbox`, `pgkit`, `restkit`, `stylekit`\*, `svckit`, `tick`, `viperkit`, `webpush` |
| repuestos-edge-insiders | `repuestos-edge/repuestos-edge-insiders` | 13 — `connectrpckit`, `corekit`, `email`, `ginkit`, `identityclient`, `identitygin`, `pgkit`, `ratelimit`, `restkit`, `stylekit`\*, `svckit`, `tick`, `viperkit` |
| ralvadocket | `ralvarez-apps/ralvadocket` | 8 — `corekit`, `ginkit`, `mcpkit` + `mcpconfig`, `resilience`, `restkit`, `sqlitekit`, `termkit` |
| autoreports | `ralvarez-apps/autoreports` | 5 — `mcpkit` + `mcpconfig`, `sqlitekit`, `svckit`, `termkit` |
| autobacklog | `ralvarez-apps/autobacklog` | 5 — `corekit`, `mcpkit` + `mcpconfig`, `resilience`, `termkit` |
| ralvaskills | `ralvarez-ai/ralvaskills` | 3 — `mcpkit`, `svckit`, `termkit` |
| identity | `libraries/ralvarez-go/identity` | 7 — `corekit`, `email`, `outbox`, `pgkit`, `ratelimit`, `tick`, `repokit` (a `tool` directive)\* |
| notifier | `libraries/ralvarez-go/notifier` | 7 — `corekit`, `email`, `outbox`, `pgkit`, `restkit`, `tick`, `webpush` |

\* `stylekit` and `repokit` move last, and may not move at all — see step 7.

Not rewritten: `ralvapass.rename`, `ralvasend.rename` and the `ralvadocket.wt/*` worktrees (scratch
copies, skip them), `contracts` (`ralvarez-apis`, unchanged), and the studio/edu repositories, which
require no house module.

Rewrite mechanics: apply the module map longest path first (`corekit/xconv` before `corekit`,
`mcpkit/mcpconfig` before `mcpkit`), then `go mod tidy`. `corekit` is the one split —
`go.ralva.dev/corekit/xconv` → `go.ralva.dev/lib/conv` and `go.ralva.dev/corekit` →
`go.ralva.dev/lib/errkind` — so the sed order is `xconv` first, or the root rule swallows it.

```sh
# in a consumer, after the modules are tagged
grep -rl 'go.ralva.dev/corekit/xconv' --include='*.go' . | xargs sed -i 's|go.ralva.dev/corekit/xconv|go.ralva.dev/lib/conv|g'
grep -rl 'go.ralva.dev/corekit' --include='*.go' --include='go.mod' . | xargs sed -i 's|go.ralva.dev/corekit|go.ralva.dev/lib/errkind|g'
go mod tidy && task lint test
```

## Repositories to archive

Archive on GitHub once every consumer is rewritten — never delete, so released tags keep resolving
and the vanity host keeps serving old versions.

**20 into `lib`** (`~/Dev/active/libraries/ralvarez-go/`):

| Destination | Repositories |
|---|---|
| vocabulary | `corekit`, `svckit`, `tick`, `resilience`, `email`, `webpush`, `outbox`, `ratelimit` |
| transport | `restkit`, `ginkit`, `grpckit`, `connectrpckit`, `mcpkit` |
| data | `pgkit`, `sqlitekit` |
| platform | `termkit`, `viperkit`, `natskit`, `wailskit` |
| other | `protokit`, `ports` (open question) |
| **last, maybe never** | `repokit`, `stylekit` |

**4 into their service repositories:**

| Repository | Becomes |
|---|---|
| `identityclient` | `go.ralva.dev/identity/client` |
| `identitygin` | `go.ralva.dev/identity/gin` |
| `identityotel` | `go.ralva.dev/identity/otel` |
| `notifierclient` | `go.ralva.dev/notifier/client` |

**Not archived:** `identity` and `notifier` (deployable services), `contracts` (`ralvarez-apis`),
`lib` (new).

`go-vanity/src/modules.js` loses those 27 entries and gains `lib`; `identity`, `notifier`,
`contracts` and the apps stay.

## Risks

- **The path rename breaks every consumer at once** — mitigated by scripting the rewrite, doing it
  in one window, and smoke-testing with a `go.work` that includes the consumers.
- **History grafting is the fiddly step** — fallback: start each module at `v0.1.0` and accept the
  loss, or graft only the modules with real history (`term`, `http/rest`, `http/gin`).
- **One repository, one CI run** — path filters plus a module matrix; the full run must stay
  affordable or the gate gets bypassed.
- **A broken `main` now affects every module** — consumers pin tags, so the blast radius is the
  next release, not their builds.

## Open questions

- **`ports`**: a tool (`ports.toml`, `cmd/`), currently `github.com/ralvarezdev/ports`, not on the
  vanity host. Move it to `go.ralva.dev/lib/ports`, keep it a standalone repository, or retire it?
- **`protobuf`** has no Go package at the root (buf config plus generated trees). Does it belong in
  `lib`, or next to `contracts` where the protos live?
- **`stylecheck`** renames a module the 2026-11-13 style-gates plan names as `stylekit`; that note
  and its consumers need the new name in the same change.
- **`repokit` → `governance`** (or `repo`, `repocheck`): the name keeps the suffix this design drops,
  but the style-gates plan owns it, so confirm the replacement before touching its consumers.
- **ADR**: recorded as [`docs/adr/0001-one-library-repository.md`](../adr/0001-one-library-repository.md).
  The numbering restarts in this repository (ralvafi's 0007 is the directory-naming decision this
  one leans on).
