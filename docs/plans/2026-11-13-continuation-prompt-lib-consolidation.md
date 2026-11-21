---
status: active
project: lib
date: 2026-11-21
related:
  - designs/2026-11-13-library-consolidation.md
  - designs/2026-11-21-term-format-split.md
  - adr/0001-one-library-repository.md
  - adr/0002-vendor-adapters-in-capability-modules.md
  - backlog/project.md
---

# Continuation prompt — `go.ralva.dev/lib` and the estate surfaces

## You are here

`lib` = `~/Dev/active/libraries/ralvarez-go/lib`. Branch `main`, pushed.

- **27 modules** in `go.work`, **68 published tags**. Backlog: **0 active, 2 pending, 33 done,
  2 archive**. `rdk check` ok (the CLI; the MCP server is no longer registered). The last 200 commits
  are GPG-verified (`git log --format='%G?' | sort | uniq -c`).
- **Gates green**: `task check` (fmt, lint, `stdlib:check`, `paths:check`, `sqlc:check`,
  `release:check`, `licenses:check`, scan) and `task test:short`. `task check` now needs
  **sqlc 1.31.1** from `mise install`, and `scripts/verify-release.py` still warns about the 4 tags
  that predate the 2026-11-20 freeze: expected, not a failure.
- **`lib` holds no `.proto` sources and no contract-generated Go.** `contracts` is the only proto home.

## What closed since the previous prompt (2026-11-21, 01:52)

| item | outcome |
|---|---|
| `gj2p0h` | **`term` stays one module.** No repository imports `term/format` or `term/result`; the two that come close still need `term/chart`/`term/output`. Measured: a format-only consumer resolves 75 modules against 33 with the package as a module. The design records the render-vs-interactive seam and a reopen trigger; the item is archived (`dbed5ad`) |
| — (naming review) | `mcpserver/http` → `mcpserver/mcphttp`, `mcpserver/config` → `mcpserver/clientconfig`, `email/logger` → `email/logmailer`. `mcpserver/v0.14.0`, `email/v0.9.0`; six consumers committed and pushed. The 2026-11-13 audit carries a `Superseded 2026-11-21` note (`620e3a0`) |
| — | `term/v0.70.1` (settings/prefs docs) and `term/v0.70.2`: `session` and `form` split across files on their seams, `New` 98 → 37 lines, `go doc -all` byte-identical before and after (`a870418`) |
| — | `webpush/sqlc.yaml` restored — the README cited a config that did not exist, so `postgres/db/` could not be regenerated. sqlc v1.31.1 pinned in `mise.toml`, `task sqlc:generate`/`sqlc:check`, and a CI step. `sqlc:check` snapshots porcelain so it is safe in a dirty tree (`c25bc19`, `9a9f2e2`) |
| — | **Release window** for the parallel session's dependency update: 8 patch tags — `config/viper v0.1.2`, `db/postgres v0.16.2`, `db/postgres/pgtest v0.1.1`, `db/sqlite v0.4.2`, `http/gin v0.20.2`, `obs v0.1.1`, `ratelimit/valkeytest v0.1.1`, `webpush v0.9.2` — and five consumers bumped, committed, pushed (`273d6dc`) |
| — | `ADR-0002`: a vendor adapter is its own module only under a group; a capability module keeps its adapters as packages, with the measured graph cost (`211b39c`) |
| — | `auth` (`go.ralva.dev/lib/auth`, `auth/v0.1.0`) added by a parallel session: local access-token verification; README's Status list now counts it |

## Read first

1. `docs/designs/2026-11-21-term-format-split.md` — accepted; the module boundary is decided, the
   render-vs-interactive cut is the seam if a consumer ever asks.
2. `docs/designs/2026-11-13-library-consolidation.md` — the naming audit and the three reversals.
3. `docs/adr/0001-one-library-repository.md` and `0002-vendor-adapters-in-capability-modules.md`.
4. `README.md`, `AGENTS.md`, `Taskfile.yml`, `.golangci.yml`, `scripts/`, `rdk list`.

## Open work — two items

### `w8h3kq` (p2) — split `term/session` and `term/form`, slice 2

Slice 1 is done: files split on their seams, `New` 37 lines, `go doc -all` unchanged. What is left:

- one file per screen for `session/update.go` (398 lines) and `session/session.go` (378) — picker,
  form, result, theme, help;
- the same treatment for `term/result.go` (687 lines at the root) and `term/huh/huhform.go`, and
  `term/output/output.go` (381) is the last non-TUI file over 300.

Proof for each: `go doc -all` byte-identical (compare against a worktree at `HEAD`) and the tests
unchanged. No API change, no module boundary — that gate is separate and closed.

### `r4t8vn` (p2) — make an untagged module change visible

`verify-release.py` compares the first **numbered** CHANGELOG heading to the latest tag, so an
`[Unreleased]` block is invisible. On 2026-11-21 seven `chore(deps)` commits changed 23 modules'
`go.mod`/`go.sum` with no entries and the gate stayed green; the gap was found by hand.

Wanted: an advisory `task status:untagged` that lists each module whose own files changed since its
latest tag, excluding nested module directories (`config` must not inherit `config/viper`'s changes),
with the tag chosen by exact prefix `"<dir>/v[0-9]*"` and a numeric sort. Not in `task check`.

## Decisions, settled — do not re-litigate

- One repository, one module per library, `go.ralva.dev/lib/<module>`.
- **A module lives with the thing it is a surface of.** The framework owns what works without a
  deployment; the deployment owns what only exists because it runs.
- **`contracts` is the published language**, and the only home for `.proto` sources.
- **A module boundary is a dependency set** — but the trigger is a consumer, not the diff size.
  `term` stays one module until a consumer imports `term/format` or `term/result` and neither the
  root, `term/chart` nor an interactive package. The aliases are API, not a transition to retire.
- **A vendor adapter is a module only under a group** (ADR-0002). `email`, `outbox`, `secrets` and
  `ratelimit` keep `smtp`/`postgres`/`openbao`/`valkey` as packages, and the ADR owns the numbers.
- The naming reversals stand: `mcphttp` (a package called `http` shadows the standard library, the
  same trade `http/nethttp` already makes), `clientconfig` (a sibling module is called `config`),
  `logmailer` (the sibling adapters name the transport, not the dependency).
- **A dependency bump is not shipped until it has a CHANGELOG entry and a tag.** The 2026-11-21 window
  is the pattern: one release commit, one patch tag per module, then the consumer window.
- The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`; `conv` is exempt.
- **A module tag is the directory**, not the module path: `config/viper/v0.1.2`, `term/v0.70.2`.
- Additive changes only between tags; a published tag is never moved.

## Mechanics that cost time to learn

- **Cut a tag after the commit.** `task tag MODULE=m VERSION=x.y.z` refuses if HEAD does not touch the
  module or the `CHANGELOG` entry is uncommitted. **One release commit that touches N modules lets all
  N tags be cut from it** — a tag per commit is not required. Lightweight tags only
  (`git -c tag.gpgSign=false`; `tag.gpgSign = true` hangs on pinentry).
- **`scripts/verify-release.py` ignores `[Unreleased]`.** That is why untagged code passes the gate —
  see `r4t8vn`.
- **A nested module's `go.mod` is its own.** `GOWORK=off go mod tidy` inside it; `go work sync` at the
  root rewrites **every** module's `go.mod`.
- **A `go.work` masks a missing dependency.** Verify every module with `GOWORK=off` before believing it.
- **Moving code inside a module needs no consumer bump** when the root keeps aliases; the proof for a
  pure move is `go doc -all` byte-identical (against a `git worktree add` at `HEAD`) and tests
  unchanged. A move to a **new module** changes every consumer's require.
- **A parallel session can sweep your unstaged edit into its commit** (it happened twice today:
  `ralvadocket` `a266195`). Stage or commit as soon as the edit is done.
- **golangci-lint's lock is machine-wide.** Another session's run fails `task check` with "parallel
  golangci-lint is running"; retry, or give the run its own `GOLANGCI_LINT_CACHE` — do not debug it.
- **`go install` run from the workspace root appends to `go.work.sum`.** Revert it when it is not yours.
- **Restoring a missing `sqlc.yaml`:** reconstruct from the generated code, then `sqlc generate` must
  leave `git status` clean; the one non-default option here is the `uuid` → `string` override.
- **Fresh version not in cache:** `GOPRIVATE='go.ralva.dev/*' GOFLAGS=-mod=mod go get ...`
  (or the setting in `README.md#setup`). `GOFLAGS=-mod=mod` is still needed for a tidy in a dirty tree.
- **`grep` returns 1 on no match**; inside `set -e` that kills the task, and `grep -L` does it even when
  it lists files. Use `[ -n "$x" ]` guards, never `cmd && { ... }` in a Taskfile.
- **Consumer repos are not on `main` by default**: `ralvafi` is on `master`, `ralvadocket` and
  `autoreports` were on docs branches today. Check before pushing.
- **Scoped `git add` only** in a consumer: stage `go.mod`/`go.sum` and the files you edited, never the
  tree (`ralvafi` currently carries ~150 files from a parallel refactor).
- **`GOMODCACHE=/mnt/secondary/dev-cache/go-mod` lies** for some modules; re-test with
  `GOMODCACHE=$(mktemp -d)` before believing an error.

## Known red, accepted

- `task align:check` in `notifier` reports 8 field-alignment hits (advisory, not in `task check`).
- `release:check` warns about 4 tags older than the freeze (`conv`, `errkind`, `resilience`, `tick`);
  their commits do not touch the module they name. Grandfathered, not fixable without moving a tag.
- `ralvafi`'s `internal/composeparity` passed again on 2026-11-21 after its `internal/postgres`
  refactor; re-check before repeating the old "known red".

## Do not commit

- `scripts/verify-history.py` — the user's uncommitted work.
- `go.work.sum` may carry a hash from another session; leave whatever is not yours.
- The consumer repos have large dirty trees from parallel work (`ralvafi` ~150 files, `ralvapass` and
  `autoreports` ~50, `ralvagym` and `ralvadocket` a handful): scoped adds only.

## Verification

```sh
task check && task test:short && rdk check

# every module standalone, which is what a consumer sees
for d in $(find . -name go.mod -not -path './.git/*' -printf '%h\n'); do
  (cd $d && GOWORK=off go build ./... || echo "FAIL $d")
done

# a published tag, from a cache that is not yours
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/term@v0.70.2
```
