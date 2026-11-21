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

- **27 modules** in `go.work`, **82 published tags**. Backlog: **0 active, 6 pending, 36 done,
  2 archive**. `rdk check` ok (the CLI; the MCP server is no longer registered). The last 200 commits
  are GPG-verified (`git log --format='%G?' | sort | uniq -c`); `commit.gpgSign` and `tag.gpgSign` are
  both true, and agent commits use the cached key.
- **Gates green**: `task check` (fmt, lint, `stdlib:check`, `paths:check`, `sqlc:check`,
  `release:check`, `licenses:check`, scan) and `task test:short`. `task check` needs **sqlc 1.31.1**
  from `mise install`. `release:check` now reports **0 grandfathered tags**, and
  `task status:untagged` prints nothing.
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
| `w8h3kq` | **`term` slice 2.** `session/update.go` (398) became one file per screen (`key`, `picker`, `form`, `result`, `confirm`, `run`, `help`); `session.go` 378 → 282. `result.go` 661 → 273 (+ `result_keys/filter/sort/view.go`), `huh/huhform.go` 532 → 211 (+ `build.go`, `argv.go`), `output/output.go` 381 → 75 (+ `formatter.go`, `write.go`). No file in the touched packages is over 300 lines, `go doc -all` is byte-identical for `term`, `term/session`, `term/huh` and `term/output`, and the tests are unchanged (`fa00ab4`, `term/v0.70.3`) |
| `r4t8vn` | **`task status:untagged`** (`scripts/list-untagged.py`) lists each module whose own files moved since its latest tag. Nested modules are excluded, the tag is the exact `<dir>/v<digits>` prefix compared numerically, and it exits 0 unless `--strict`. Advisory, not in `task check` (`62aa304`) |
| `xkb70y` | **14 patch tags from one release commit** (`0daa43a`): `conv v0.7.1`, `email v0.9.1`, `errkind v0.7.1`, `http/nethttp v0.2.1`, `mcpserver v0.14.1`, `nats v0.7.2`, `outbox v0.6.2`, `resilience v0.5.1`, `rpc/connectrpc v0.5.2`, `rpc/grpc v0.11.2`, `secrets v0.1.1`, `term v0.70.3`, `tick v0.4.1`, `wails v0.4.2`. The 13 modules had inherited LICENSE/Example and dependency changes with no release; `release:check` is now clean (`d98d542`) |
| — | **Consumers were not bumped.** The 14 patches change no API (LICENSE, runnable Examples, test-only fixes, dependency refresh), so MVS already gives a consumer the new version; bump a consumer only when it wants the tag pinned in its own `go.sum`. |

## Read first

1. `docs/designs/2026-11-21-term-format-split.md` — accepted; the module boundary is decided, the
   render-vs-interactive cut is the seam if a consumer ever asks.
2. `docs/designs/2026-11-13-library-consolidation.md` — the naming audit and the three reversals.
3. `docs/adr/0001-one-library-repository.md` and `0002-vendor-adapters-in-capability-modules.md`.
4. `README.md`, `AGENTS.md`, `Taskfile.yml`, `.golangci.yml`, `scripts/`, `rdk list`.

## Open work — six items

### `r9wzxz` (p1, libs) — move the CLI root scaffold into `term/cli`

`term/cli` carries only the output `Printer` and the `-o` flag; every binary rebuilds the root
command and the exit codes disagree: `ralvafi/internal/clisetup` (232 lines, `errkind` 0..6),
`autobacklog/cmd/rdk` (0..6), `ralvadocket/internal/rdk` (739 lines, none), `ralvaskills/cmd/rsk`
(1 and 130), `ralvagym/cmd/gym` (1 and 2), `autoreports/internal/devtrack/command` (4,018 lines).

Move `cli.Root(Config{Name, Version, ConfigSpec})` (persistent `--config`, `--verbose`, `--quiet`,
`--no-color`), `cli.ExitCode(err)` over one `errkind.Kind` table, `cli.Version()` from
`debug.ReadBuildInfo`, and the `mcp` subcommand wiring. Gate: `rdk`, `rsk`, `gym` and `ralvafi` run
on it; one exit-code table; the local scaffolds are deleted.

### `jj11dg` (p2, consumers) — run the retired-path gate in every consumer

`lib` has `task paths:check` and `ralvafi` copied it; no other consumer has it. Worktrees still pin
`restkit`, `ginkit`, `mcpkit` and `termkit` and the module cache resolves them silently, so two
copies of a type can link. Extract the check to `repokit paths` first — the item names it as a
prerequisite but nothing tracks that extraction yet — then wire it into `task check` of `ralvafi`,
`ralvagym`, `ralvapass`, `ralvasend`, `autobacklog`, `autoreports`, `ralvadocket`, `ralvaskills`,
`repuestos-edge-insiders` and `uns-platform`, with no local allow-list.

### `jsa0p0` (p2, libs) — `http/rest/staticui` for the embedded SPA

`ralvagym/internal/webui` (282 lines, gin), `ralvadocket/internal/webui` (499) and
`repuestos-edge-insiders` (364) repeat the same rules: `index.html` fallback, `immutable` asset
caching, a `self`-only CSP (plus inline styles), and `Cloudflare-CDN-Cache-Control` so the edge does
not cache the shell. Add `Handler(fsys fs.FS, Options) http.Handler` with
`Options{Index, CSP, Immutable, EdgeCacheHeader}` and no framework dependency. Gate: the three
copies deleted, one CSP and one cache policy in the estate.

### `nbj8g6` (p2, libs) — `config/viper` owns the XDG search

Seven `internal/config` packages (378–1,871 lines) repeat the `$XDG_CONFIG_HOME/<service>` search,
`CONFIG_FILE_<service>` and `~` expansion (erroring when `HOME` is unset, never an empty path).
`config/viper.Options` already takes `Service` and `Dirs`: add `DefaultDirs(service)`,
`ExpandHome(path)` and a non-empty-path validation helper; the config struct, defaults and
`Validate` stay in the app. Gate: `autobacklog`, `ralvadocket`, `ralvaskills` and `ralvafi` drop
their copies.

### `wd86zz` (p2, libs) — stop pulling test modules into every consumer

`db/postgres/go.mod` requires `db/postgres/pgtest`, and `ratelimit/go.mod` requires
`ratelimit/valkeytest`, though both are imported only from `_test.go` files. Every consumer
therefore downloads testcontainers and the Docker client. Preferred option: move the
container-backed tests to `db/postgres/tests` and `ratelimit/tests` modules that require the parent.
Gate: `go mod graph` no longer reaches testcontainers; the container tests still run under
`task test` and are skipped by `task test:short`.

### `z80fas` (p2, libs) — `lifecycle` absorbs the bootstrap closers

`ralvapass/internal/bootstrap/closers.go` and `ralvasend/.../closers.go` are byte-identical, as are
their `protocols.go` and tests: they collect `io.Closer`s and stop the gRPC/REST listeners in order.
Move the shape into `lib/lifecycle` (`lifecycle.Closers`, or a `Group` option taking closers); each
app keeps only its service list. Gate: both copies deleted.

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
- **A dependency bump is not shipped until it has a CHANGELOG entry and a tag.** The 2026-11-21
  windows are the pattern: one release commit, one patch tag per module, then the consumer window.
  Fourteen tags were cut from one commit on 2026-11-21; a tag per commit is not required.
- **Untagged is normal between releases; invisible is not.** `task status:untagged` is the advisory
  release-window gate and prints nothing when the window is closed. It is not in `task check`.
- **A release with no API change does not force a consumer bump.** The 14 patches only add
  LICENSE/Examples, fix tests and refresh dependencies; MVS resolves the new version when a consumer
  needs it.
- The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`; `conv` is exempt.
- **A module tag is the directory**, not the module path: `config/viper/v0.1.2`, `term/v0.70.3`.
- Additive changes only between tags; a published tag is never moved.

## Mechanics that cost time to learn

- **Cut a tag after the commit.** `task tag MODULE=m VERSION=x.y.z` refuses if HEAD does not touch the
  module or the `CHANGELOG` entry is uncommitted. **One release commit that touches N modules lets all
  N tags be cut from it.** Lightweight tags only (`git -c tag.gpgSign=false`; `tag.gpgSign = true`
  hangs on pinentry). Commits are GPG-signed and the cached key works.
- **`scripts/verify-release.py` ignores `[Unreleased]`.** `task status:untagged` is the check for it.
  The status task diffs `<tag>..HEAD` only, so commit before trusting a clean report; it excludes
  nested modules by pathspec and matches the tag as `<dir>/v[0-9]*` with a numeric sort. Under Task,
  `-- --strict` exits 201 (Task's failure code), not the script's 1.
- **A nested module's `go.mod` is its own.** `GOWORK=off go mod tidy` inside it; `go work sync` at the
  root rewrites **every** module's `go.mod`.
- **A `go.work` masks a missing dependency.** Verify every module with `GOWORK=off` before believing it.
- **Moving code inside a module needs no consumer bump** when the root keeps aliases; the proof for a
  pure move is `go doc -all` byte-identical (against a `git worktree add` at `HEAD`) and tests
  unchanged. Slice 2 of the `term` split used the same proof across four packages.
- **A parallel session can sweep your unstaged edit into its commit** (it happened twice on
  2026-11-21: `ralvadocket` `a266195`). Stage or commit as soon as the edit is done. One such session
  also lands backlog items and docs commits on `main`; check `git log origin/main..main` before
  rewriting the queue.
- **golangci-lint's lock is machine-wide.** Another session's run fails `task check` with "parallel
  golangci-lint is running"; retry, or give the run its own `GOLANGCI_LINT_CACHE` — do not debug it.
- **`go install` run from the workspace root appends to `go.work.sum`.** Revert it when it is not yours.
- **Restoring a missing `sqlc.yaml`:** reconstruct from the generated code, then `sqlc generate` must
  leave `git status` clean; the one non-default option here is the `uuid` → `string` override.
- **Fresh version not in cache:** `GOPRIVATE='go.ralva.dev/*' GOFLAGS=-mod=mod go get ...`
  (or the setting in `README.md#setup`). `GOFLAGS=-mod=mod` is still needed for a tidy in a dirty tree.
- **`grep` returns 1 on no match**; inside `set -e` that kills the task, and `grep -L` does it even when
  it lists files. Use `[ -n "$x" ]` guards, never `cmd && { ... }` in a Taskfile.
- **zsh does not word-split**, so `set -- $pair` in a loop tag batch passes one word. Use
  `${pair% *}` / `${pair##* }` or an array.
- **Consumer repos are not on `main` by default**: `ralvafi` is on `master`, `ralvadocket` and
  `autoreports` were on docs branches on 2026-11-21. Check before pushing.
- **Scoped `git add` only** in a consumer: stage `go.mod`/`go.sum` and the files you edited, never the
  tree (`ralvafi` currently carries ~150 files from a parallel refactor).
- **`GOMODCACHE=/mnt/secondary/dev-cache/go-mod` lies** for some modules; re-test with
  `GOMODCACHE=$(mktemp -d)` before believing an error.

## Known red, accepted

- `task align:check` in `notifier` reports 8 field-alignment hits (advisory, not in `task check`).
- `release:check` reports 0 grandfathered tags since `term/v0.70.3`; if one reappears it is a real
  mis-tag, not history — the 2026-11-21 window replaced the four original ones.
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

# the release window is closed when this prints nothing
task status:untagged

# every module standalone, which is what a consumer sees
for d in $(find . -name go.mod -not -path './.git/*' -printf '%h\n'); do
  (cd $d && GOWORK=off go build ./... || echo "FAIL $d")
done

# a published tag, from a cache that is not yours
GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/term@v0.70.3
```
