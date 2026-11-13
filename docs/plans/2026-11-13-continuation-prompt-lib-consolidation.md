---
status: active
project: lib
date: 2026-11-13
related:
  - designs/2026-11-13-library-consolidation.md
---

# Continuation prompt — the `lib` consolidation

## You are here

- `lib` = `~/Dev/active/libraries/ralvarez-go/lib`. Branch `main`, **three commits**, four modules
  grafted with their history: `errkind` + `conv` (from `corekit`), `tick`, `lifecycle` (from
  `svckit`, package renamed). `task build`, `task test`, `task lint` and `task stdlib:check` are green
  across all four; none is tagged yet.
  Scaffolding only: `go.work` (no `use` directives), `Taskfile.yml`, `README.md`, `AGENTS.md`,
  `CLAUDE.md`, `CHANGELOG.md`, `.golangci.yml`, `mise.toml`, `.github/workflows/ci.yml`, and the
  design at `docs/designs/2026-11-13-library-consolidation.md`. `task modules` prints
  "no modules yet"; `task build`, `task test`, `task stdlib:check` no-op cleanly.
- The 29 source repositories are **untouched** under `~/Dev/active/libraries/ralvarez-go/`. Nothing
  has been grafted, no tag has moved, no consumer has been rewritten.
- `ralvafi` HEAD = `1186c94e`, tree dirty from other sessions (`CHANGELOG.md`, `docs/README.md`,
  a backlog item move, `recompute_differential_test.go`). Leave those alone.
- The design doc was **moved** out of ralvafi into this repository; do not re-create it there.

## Read first

1. `docs/designs/2026-11-13-library-consolidation.md` — the old-to-new map, the naming rules, the
   stdlib rule, the migration order, the risks. Everything below assumes it.
2. `README.md` (naming + alias convention + commands), `Taskfile.yml` (the module loop and
   `stdlib:check`), `AGENTS.md` (house rules).
3. `~/Dev/active/projects/ralvarez-apps/ralvafi/docs/designs/2026-09-29-house-kits-design.md` — the
   module APIs and the "stdlib-only core, one adapter per framework" principle.
4. `~/Dev/active/projects/ralvarez-apps/ralvafi/docs/plans/2026-11-13-continuation-prompt-stylekit-repokit.md`
   — the batch that owns `stylecheck` and `repokit`; do not collide with it.
5. `~/Dev/active/projects/ralvarez-infra/go-vanity/src/modules.js` and its ADR 0002.

## Decisions, settled — do not re-litigate

- **One repository, many modules.** Not one module (independent versioning must survive: `term` is at
  v0.67 and moves fastest) and not 29 repositories (the `corekit` hub made every change six bumps).
- **Repo `lib`, prefix `go.ralva.dev/lib`, host `go.ralva.dev`.** The host already says "go", so no
  `go/` or `golibs/` segment; `x/` was rejected for its lenient-compatibility connotation.
- **No `kit` suffix.** A group directory is a capability, a leaf is a vendor (`http/gin`,
  `rpc/grpc`, `db/postgres`). A group exists only when it has a second real child: `http/` earns it
  (`nethttp` next); `config`, `messaging`, `desktop`, `mcpserver` stay flat with the vendor hidden.
- **One module per vendor inside a group** — a single `http` module would put gin in every nethttp
  consumer's module graph.
- **Import aliases**: `ginlib`, `grpclib`, `sqlitelib` when a file imports both the vendor and our
  leaf. Written once in the README, not negotiated per package.
- **`corekit` dissolves** into `errkind` (taxonomy) and `conv` (conversions, including `saturate`).
- **The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`** — standard library plus other
  `go.ralva.dev/lib` modules. **`conv` is exempt**: `corekit/xconv` imports `shopspring/decimal`.
  Either keep the exemption or split `conv/decimal`; do not silently drop the check.
- **`stylecheck` and `repokit` stay two modules** (the style-gates prompt settles it); only
  `stylekit`'s name changes, and that prompt's text needs updating in the same change.
- **Out of `lib`**: `identity` + `identity/{client,gin,otel}` (identity repo), `notifier` +
  `notifier/client` (notifier repo), `contracts` (`ralvarez-apis`).
- **Tags are per module**, `<dir>/vX.Y.Z`, carrying the source repo's last version forward.
- **Archive the old repositories, never delete them** — released tags must keep resolving.

## Workstream A — make the repository real

1. **Initial commit** in `lib` (the owner commits; ask, do not assume). Subject:
   `chore: scaffold the lib workspace`. Nothing is staged yet.
2. **Create `github.com/ralvarez-go/lib`**, push `main`.
3. **Vanity**: replace the 23 library entries in `go-vanity/src/modules.js` with `lib`, keep
   `OWNER_OVERRIDES` (`contracts`, the apps), deploy the Worker, then prove it:
   `GOPROXY=direct go list -m go.ralva.dev/lib@latest` must fail with "no module" rather than 404 on
   the host, and a real module must resolve once Workstream B lands. No change to `src/index.js` is
   needed: it keys on the first path segment.
4. Optional, cheap: `rsk` in `lib` so `opencode.json`'s `.rsk/SKILLS.md` reference resolves.

## Workstream B — graft the vocabulary first

Order matters: the vocabulary has no dependents, so it proves the mechanism cheaply.

1. `errkind` ← `corekit` root (`error.go`, `issue.go`, `kind.go`, `classifier.go`, `doc.go`) and
   `conv` ← `corekit/xconv` + `saturate.go`. Both land in one pass; `conv` keeps `decimal`.
2. `resilience` ← `resilience` (`backoff`, `retry`, `supervise` all stay: it is one family
   sharing `backoff`, not a bucket). `errkind`, `conv`, `tick` and `lifecycle` are done.
3. **Deduplicate backoff while moving**: `resilience` owns `Delay`/`Jitter`/`Backoff`; `outbox`
   imports them instead of carrying its own copy.
4. After the first module: `go work use ./...`, `task tidy`, `task stdlib:check`, `task check`,
   `task test`. Then tag: `task tag MODULE=errkind VERSION=0.7.0` (the owner runs it — `task tag`
   **pushes**).

Grafting recipe per source repository:

```sh
cd <source-repo>            # e.g. ~/Dev/active/libraries/ralvarez-go/corekit
git filter-repo --to-subdirectory-filter <dir> --tag-rename '':'<dir>/'
```

then fetch into `lib` and merge with `--allow-unrelated-histories`, or add `lib` as a remote and
`git merge --allow-unrelated-histories <remote>/main` after fetching the filtered history. Verify
with `git log --oneline <dir>/` and `git tag -l '<dir>/*'` before trusting it.

## Workstream C — the adapters

Order: `http/rest`, then `http/gin` (depends on rest), `rpc/grpc`, `rpc/connectrpc`, `db/postgres`,
`db/sqlite`, `mcpserver`, `config`, `messaging`, `desktop`, `term`, `email`, `webpush`, `protobuf`,
`outbox`. **`stylecheck` and `governance` are not in this workstream** — see step 7 of the design's
migration order: they move last, or not at all, because they are repository tooling rather than
library code.

- `term` is the big one (34 files, 4.5k LOC) — graft it whole, subpackages included; do not split.
- `protokit` has no Go package at the root (buf scaffolding + generated trees). Decide open question 2
  before moving it.
- Nothing else: `stylekit` → `stylecheck` and `repokit` → `governance` wait for their own decision
  (design, migration step 7).

## Workstream D — the consumers, then the archive

1. Rewrite the 12 consuming repositories: `go.ralva.dev/<old>` → `go.ralva.dev/lib/<new>` (sed is
   safe: every old path is a literal import), `go mod tidy`, `task lint test` in each. Do it in one
   window; a half-migrated graph is worse than either state. **The per-project module lists, the
   `corekit` split's sed order and the worktrees to skip are in the design's "Consumers to
   rewrite" section** — read it before starting, do not re-derive the list.
2. Archive the source repositories once every consumer is on `go.ralva.dev/lib`; the design's
   "Repositories to archive" section lists all 27 and their destinations.

## Ordering

1. A1–A3 (commit, repo, vanity) — nothing else can be fetched until the vanity entry is live.
2. B1 (`errkind` + `conv`) — proves graft, workspace, tag scheme, `stdlib:check`.
3. B2–B3 (the rest of the vocabulary), then C in dependency order.
4. D (consumers) as one window, then the archive.
5. ADR 0008 in `lib/docs/adr/` once the first modules land — the path rename is hard to reverse and
   deserves a decision record, not only a design.
6. `stylecheck` and `governance` **last**, as their own decision: evaluate then whether repository
   tooling belongs in `lib` at all.

## Gotchas

- **Module path = prefix + directory.** The repository root *is* `go.ralva.dev/lib`; a module in
  `http/rest/` is `go.ralva.dev/lib/http/rest` and nothing else. The prefix and the GitHub repo name
  can differ, but the prefix and the repo *root* cannot.
- **`task stdlib:check` uses `go list -deps` and `.Standard`.** Do not "simplify" it to a grep for a
  dot in the import path: `crypto/internal/entropy/v1.0.0` is standard library and would report as
  third-party.
- **`go build ./...` from the repository root fails while `go.work` has no `use` directives.** Use
  `task build`, which loops, or land the first module.
- **`ci.yml` pins `go-version: "1.27.3"` by hand** because `go-version-file` cannot name a workspace.
  Keep it in step with `mise.toml`.
- **`task tag` pushes.** Never tag or push unless the owner asks. Commits are the owner's call too.
- **A module's `CHANGELOG.md` is the one consumers read**; the root one records the workspace only.
- **Do not re-create the design doc in ralvafi.** It lives here now.
- **`go.work` is committed**, unlike a typical local-only workspace file — CI and the task loop
  depend on it.

## Verification

```sh
# in lib
task modules                       # the grafted modules
go work sync
task check                         # fmt, lint, stdlib:check, scan
task test                          # -race, every module

# a module resolves from a cold cache
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0

# vanity serves the new prefix
curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import
# <meta name="go-import" content="go.ralva.dev/lib git https://github.com/ralvarez-go/lib">

# in a migrated consumer
task lint test
```

## Open questions

1. **`ports`** — a tool (`ports.toml`, `cmd/`), currently `github.com/ralvarezdev/ports` and not on
   the vanity host. Move it to `go.ralva.dev/lib/ports`, keep it standalone, or retire it?
2. **`protobuf`** (was `protokit`) has no Go package at the root. Does it belong in `lib`, or next to
   `contracts` where the protos live?
3. **`conv` and `decimal`** — keep the stdlib-rule exemption, or split `conv/decimal` and put `conv`
   back under the check?
4. **`stylecheck`** renames a module the style-gates prompt calls `stylekit`; that prompt and its
   consumers need the new name in the same change.
