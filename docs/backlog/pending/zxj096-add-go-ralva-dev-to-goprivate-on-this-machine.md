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
