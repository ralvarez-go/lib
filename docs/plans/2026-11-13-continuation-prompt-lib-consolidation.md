---
status: active
project: lib
date: 2026-11-21
related:
  - designs/2026-11-13-library-consolidation.md
  - designs/2026-11-21-term-format-split.md
  - adr/0001-one-library-repository.md
  - plans/2026-11-13-estate-surfaces-plan.md
  - backlog/project.md
---

# Continuation prompt — `go.ralva.dev/lib` and the estate surfaces

## You are here

`lib` = `~/Dev/active/libraries/ralvarez-go/lib`. Branch `main`, pushed.

- **26 modules** in `go.work`, **54 published tags**. Backlog: **0 active, 1 pending, 33 done**.
  `rdk check` ok. The last 200 commits are GPG-verified (`git log --format='%G?'`).
- **Gates green**: `task check` (fmt, lint, `stdlib:check`, `paths:check`, `release:check`,
  `licenses:check`, scan) and `task test:short`. `scripts/verify-release.py` still warns about the 7
  tags that predate the 2026-11-20 freeze; that is expected, not a failure.
- **`lib` holds no `.proto` sources and no contract-generated Go.** `contracts` is the only proto home.

## What closed since the previous prompt (2026-11-13)

| item | outcome |
|---|---|
| `s8h2sw` | protobuf regenerated with a committed buf config and a round-trip test (`protobuf/v0.3.1`) |
| `vq3bdd` | `protobuf` retired: the four schemas are byte-identical to `contracts`', nothing required it (`16433aa`) |
| `vq291p` | **`ralvasend` adopts `go.ralva.dev/notifier` v0.3.0**; 13k lines deleted, deployment keeps the adapters (`ralvasend` `24a611e`) |
| `m3rd86` | `config/viper` split finished; all four importers moved (`ralvafi` `e2397640`, `ralvagym` `fb3b3b8`, `repuestos-edge-insiders` `6cac9db`, `uns-platform` `5bbf48f`) |
| `c8k2ft` | `config/viper/v0.1.1`: the module declared no requires; now it does, plus `go.sum` |
| `zxj096` | `GOPRIVATE` recorded in `README.md#setup`, not just `go env` |
| `gj2p0h` | slices 1–3 landed: `term/format` (`term/v0.69.0`), subpackages off the root (`v0.69.1`), `term/result` (`v0.70.0`) |

## Read first

1. `docs/plans/2026-11-13-estate-surfaces-plan.md` — the whole plan, workstreams A–E.
2. `docs/designs/2026-11-21-term-format-split.md` — the term split and its remaining slices.
3. `docs/adr/0001-one-library-repository.md` — the decision.
4. `README.md`, `AGENTS.md`, `Taskfile.yml`, `.golangci.yml`, `scripts/`, `rdk list`.

## Open work — one item

### `gj2p0h` (p3) — decide the `term` boundary

`term/format` (stdlib, lipgloss, `x/{ansi,term}`, go-pretty) and `term/result` (stdlib) compile alone;
what is left of the root is cobra + bubbletea + the result view. Two ways to close:

- **Split** `term/format` and `term/result` into nested modules if a consumer wants formatting without
  the TUI. New nested module keeps its import path. Order: module + `CHANGELOG` 0.1.0 + LICENSE +
  `go work use` → commit → tag+push → parent `go get` + `go mod tidy` → commit → tag parent.
- **Don't split** — record why in the item and close it. The root aliases are then permanent API, not a
  transition, and the item's original gate (`term/table` + `term/output` as separate modules) is
  superseded by the design.

## Decisions, settled — do not re-litigate

- One repository, one module per library, `go.ralva.dev/lib/<module>`.
- **A module lives with the thing it is a surface of.** The framework owns what works without a
  deployment; the deployment owns what only exists because it runs. `ralvasend` now proves it: the
  domain is the module, the transports are the deployment.
- **`contracts` is the published language**, and now the only home for `.proto` sources.
- **A module boundary is a dependency set.** `config/viper` is its own module for that reason.
- The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`; `conv` is exempt.
- **A module tag is the directory**, not the module path: `config/viper/v0.1.1`, `term/v0.70.0`.
- Additive changes only between tags; a published tag is never moved.

## Mechanics that cost time to learn

- **Cut a tag after the commit.** `task tag MODULE=m VERSION=x.y.z` refuses if HEAD does not touch the
  module or if the `CHANGELOG` entry is uncommitted. Promote `## [x.y.z] - date` first, commit, then
  tag. Lightweight tags only: `git -c tag.gpgSign=false`; `tag.gpgSign = true` hangs on pinentry.
- **A nested module's `go.mod` is its own.** `GOWORK=off go mod tidy` inside it; `go work sync` at the
  root rewrites **every** module's `go.mod` and is how `config/viper` shipped with no requires.
- **A `go.work` masks a missing dependency.** Verify a module with `GOWORK=off` before believing it.
- **Moving code inside a module needs no consumer bump** if the root keeps type aliases and forwarding
  vars (`term/format`, `term/result`). Moving it **to a new module** changes every consumer's require
  in one window.
- **Fresh version not in cache:** `GOPRIVATE='go.ralva.dev/*' GOFLAGS=-mod=mod go get ...` (or the
  setting in `README.md#setup`). `GOFLAGS=-mod=mod` still needed for a tidy inside a dirty tree.
- **`grep` returns 1 on no match**; inside `set -e` that kills the task. `grep -L` does it too even
  when it lists files. Use `[ -n "$x" ]` guards, never `cmd && { ... }` in a Taskfile.
- **`git status --porcelain | grep -v` in an `&&` chain** silently skips the commit for the same
  reason. It happened twice on 2026-11-21.
- **Consumer repos are not on `main` by default**: `ralvafi` is on `master`. Check before pushing.
- **A consumer with a large dirty tree** (`uns-platform`: 229 files) takes a scoped `git add` of
  `go.mod`/`go.sum` only; never stage the rest.
- **`GOMODCACHE=/mnt/secondary/dev-cache/go-mod` lies** for some modules; re-test with
  `GOMODCACHE=$(mktemp -d)` before believing an error.

## Known red, accepted

- `task align:check` in `notifier` reports 8 field-alignment hits (advisory, not in `task check`).
- `ralvafi`'s `internal/composeparity` fails at HEAD: it wants derived secret paths, the compose files
  still carry the literal ones. Unrelated to any library version.
- `uns-platform/cmd/kvbridge` keeps `go.ralva.dev/lib/config v0.6.0` **indirect** through sibling
  pseudo-versions; it imports nothing from it.

## Do not commit

`docs/plans/2026-11-13-estate-surfaces-plan.md` and `scripts/verify-history.py` are the user's
uncommitted work. `ralvasend` has two dirty compose files; `ralvagym` has dirty docs/mockups.

## Verification

```sh
task check && task test:short && rdk check

# every module standalone, which is what a consumer sees
for d in $(find . -name go.mod -not -path './.git/*' -printf '%h\n'); do
  (cd $d && GOWORK=off go build ./... || echo "FAIL $d")
done

# a published tag, from a cache that is not yours
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/term@v0.70.0
```
