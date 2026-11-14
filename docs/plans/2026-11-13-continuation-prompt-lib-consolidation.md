---
status: active
project: lib
date: 2026-11-13
related:
  - designs/2026-11-13-library-consolidation.md
  - adr/0001-one-library-repository.md
  - backlog/project.md
---

# Continuation prompt — `go.ralva.dev/lib`

## You are here

- `lib` = `~/Dev/active/libraries/ralvarez-go/lib`, branch `main`, tree clean, **4 commits ahead of
  origin** (`9c0e5ff` vs `1b53f27`); the 22 tags point at `1b53f27`.
- **22 modules published and tagged** on `go.ralva.dev/lib`, repository
  `github.com/ralvarez-go/lib` (private), topics set. **580/580 commits signed**, dates
  byte-identical to the sources (`task history:check`).
- Gates: `task build` 22/22 · `task test:short` 69 packages · `task lint` 0 · `task stdlib:check` ·
  `task paths:check` · `task history:check`.
- **Six consumers adopted, committed and green**: `autobacklog` (4 pkgs), `autoreports` (16),
  `ralvaskills` (16), `ralvadocket` (8), `ralvasend` (15), `repuestos-edge-insiders` (18) — each with
  its own `build: adopt go.ralva.dev/lib` commit, local, not pushed. `ralvafi/shell` builds but waits
  inside the `ralvafi` repository.
- **The 20 source repositories are archived**; zips in `~/Dev/active/libraries/ralvarez-go-archived/`.
- rsk bootstrapped: 36 skills, 5 pinned.
- Backlog (`rdk list`): **1 active (blocked), 9 pending, 7 done**.

## Read first

1. `docs/adr/0001-one-library-repository.md` — the decision, in nine points.
2. `docs/designs/2026-11-13-library-consolidation.md` — the old-to-new map and the naming rules.
3. `README.md`, `Taskfile.yml`, `.golangci.yml`, `AGENTS.md`, `scripts/`, `rdk list`.

## Decisions, settled — do not re-litigate

- One repository, one module per library, `go.ralva.dev/lib/<module>`, independent tags
  `<dir>/vX.Y.Z`; archived sources, never deleted.
- No `kit` suffix, no `go` segment; a group is a capability, a leaf is a vendor, and a group exists
  only with a second real child.
- The module is named for its subject: a vendor type as an operand does not rename it, a vendor type
  in the API surface does (`nats`, `wails`, `config/viper`); `svckit` is `lifecycle`.
- A module boundary is a dependency set: `idempotency` stays three packages, `http/gin` is not part
  of `http/rest`, `identity/{client,gin,otel}` are three modules.
- The stdlib rule covers `errkind`, `lifecycle`, `tick`, `resilience`; `conv` is exempt.
- Out of `lib`: `identity` (a domain library; `ralvapass` is the deployable), its
  `client`/`gin`/`otel`, `notifier` + `client`, `contracts`. `stylecheck`/`governance` deferred.
- **pgx is held at 5.11.0** until `identity/v3` implements `BatchResults.Tx` (`4tw613`).

## Workstream A — the blocker (`4yha4d`, p1)

The published `identitygin` v0.10.0, `identityclient` v0.18.0 and `notifierclient` still import
`go.ralva.dev/restkit`, `go.ralva.dev/email` and the other retired paths. A consumer that touches
those types gets two of them:

```
cannot use serviceError (func(error) (lib/http/rest/problem.Problem, bool))
    as func(error) (go.ralva.dev/restkit/problem.Problem, bool)     // identitygin
cannot use from (lib/email.Address) as go.ralva.dev/email.Address    // notifierclient
```

It is per-consumer, not blanket: `repuestos-edge-insiders` carries both modules and never touches
the clashing types, so it builds. `ralvafi`, `ralvagym` and `ralvapass` do touch them.

In order:

1. `identityclient` → `identity/client`, `identitygin` → `identity/gin`, `identityotel` →
   `identity/otel` (three modules, own `go.mod` each), and `notifierclient` → `notifier/client`.
2. Rewrite them onto `go.ralva.dev/lib` — `scripts/adopt-lib.sh` works on libraries too.
3. Fix `identitygin`'s `flows` test: it imports `identityclient/rest`, removed in v0.20 (`khj1qz`).
4. Release the four modules.

## Workstream B — the last three consumers (`qt73nq`, p1, blocked by A)

`ralvafi` (with its `shell`), `ralvagym`, `ralvapass`. One command each once A lands:

```sh
GOTOOLCHAIN=go1.27.3 scripts/adopt-lib.sh <repo>
go test ./...
```

`ralvafi` and `ralvagym` also need the pgx hold. Then commit each — only `*.go`, `go.mod` and
`go.sum`; the repositories carry other sessions' work.

## Workstream C — decisions

`02jb3d` `stylecheck`/`governance` in or out · `vq3bdd` `protobuf` next to `contracts` · `h2007j`
`ports` · `ry1w3j` can `identity/client` stand alone (needs `auth/jwt` extracted) · `vabpfq` the tag
dates · `fsyvyf` the stale rsk binaries · `4tw613` the pgx hold and its two follow-ups.

## Gotchas

- **The retired-path trap.** A module importing `go.ralva.dev/<kit>` compiles from the module cache
  and links a second copy. `task paths:check` is the guard.
- **A tag that moves breaks checksums.** The 22 tags were re-pointed once (they predated the go.mod
  version rewrite) and that forced cache purges in every consumer. Never move a published tag again —
  bump the version.
- **`rm -rf` on the module cache fails silently** because the files are read-only: `chmod -R u+w`
  first, or the stale zip survives and the old go.mod keeps coming back.
- **`--follow` stops at a graft merge.** Use `git log --full-history -- <path>`.
- **The graft copies `*.go`, `go.mod`, `README.md`, `CHANGELOG.md` and named subdirectories — not
  other assets.** Embedded files are copied by hand or the build fails on an embed pattern.
- **`.golangci.yml` exclusions match paths relative to the module root** (`relative-path-mode: gomod`).
- **A consumer may pin an older Go**: `GOTOOLCHAIN=go1.27.3` when its `mise.toml` says 1.27.1/1.27.2.
- **`task tag` pushes.** Commits are GPG-signed; a signature is part of the commit object, so
  re-signing rewrites the hash but not the dates.

## Verification

```sh
task modules && task build && task test:short
task lint && task stdlib:check && task paths:check && task history:check

GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0
curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import

# a consumer
GOTOOLCHAIN=go1.27.3 go build ./... && go test ./...
```

## Open questions

1. `protobuf` (buf scaffolding, nothing imports it) — here, or next to `contracts`?
2. `ports` — `go.ralva.dev/lib/ports`, standalone, or retired?
3. `stylecheck` / `governance` — do repository tools belong in this workspace?
4. The tag dates: today, or the source release date?
