---
title: Add go.ralva.dev to GOPRIVATE on this machine
priority: p2
section: tooling
---
A fresh module version cannot be resolved on this machine: `go get` and `go mod tidy` for a
`go.ralva.dev/lib/...` version not already in the module cache fail with
`could not read Username for 'https://github.com': terminal prompts disabled`.

`go env GOPRIVATE` is `github.com/ralvarezdev/*` — the retired host — so `go.ralva.dev` goes through
proxy.golang.org and the checksum database, and the direct fallback uses HTTPS instead of the
`url.git@github.com:.insteadof https://github.com/` rewrite.

Worked around twice tonight by prefixing the command:
`GOPRIVATE='go.ralva.dev/*' GOFLAGS=-mod=mod go get go.ralva.dev/lib/db/postgres/pgtest@v0.1.0`.

### Gate
- `go env GOPRIVATE` and `GONOSUMDB`/`GONOSUMCHECK` include `go.ralva.dev/*`.
- `go get go.ralva.dev/lib/<any>@<fresh tag>` works in a scratch module with no env prefix.
- Recorded where a new machine is provisioned (mise.toml or the setup notes), not only in a shell.

Found while splitting `db/postgres/pgtest` (item `m3rd86`).

### Done 2026-11-20
- `go env -w GOPRIVATE='github.com/ralvarezdev/*,go.ralva.dev/*'`.
- Verified by fetching a tag that was minutes old with no env prefix
  (`go list -m go.ralva.dev/lib/protobuf@v0.3.1`).
- Not recorded anywhere a new machine would inherit it; the line belongs in the setup notes.

### Recorded 2026-11-21
The missing half of the gate: `README.md` now has a Setup section with
`go env -w GOPRIVATE='github.com/ralvarezdev/*,go.ralva.dev/*'` and why it is required, so a new
machine inherits it from the repository and not from this shell history. Not `mise.toml`: it is a
`go env -w` setting, not a tool pin, and mise only exports `[env]` where `mise activate` runs.
