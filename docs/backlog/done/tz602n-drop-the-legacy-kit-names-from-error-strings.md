---
title: Drop the legacy kit names from error strings
priority: p3
section: libs
---
Error strings still advertise the retired module names, and error text is read by operators and
asserted in consumer logs:

```
http/rest/cursor.go:16          errors.New("restkit: invalid cursor")
http/gin/bearer.go:24           errors.New("ginkit: bearer secret must not be empty")
http/gin/cors/cors.go:38        errors.New("ginkit: invalid CORS config")
db/postgres/tx.go:24            fmt.Errorf("pgkit: begin transaction: %w", err)
db/postgres/scoped.go:17        errors.New("pgkit: ContextDB settings need a DBTX that implements BatchSender")
nats/client.go:30               errors.New("natskit: the server URL is required")
```

`ContextDB` is also still documented in terms of a `pgkit` settings type (`db/postgres/ctxtx.go`).
Not semver-breaking (no identifier changes), but it is the same drift the import-path rename fixed.

### Gate
- The prefix is the module's own name (`rest:`, `gin:`, `postgres:`, `nats:`).
- No `*kit` string remains in non-test Go; check with `grep -rn 'errors.New("[a-z]*kit:' --include=*.go .`.
- One minor bump per touched module, notes in the CHANGELOG.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F8.

### Done 2026-11-20, released per module
- 52 error prefixes in 22 files now name the module: `restkit:` → `rest:`, `ginkit:` → `gin:`,
  `pgkit:` → `postgres:`, `natskit:` → `nats:`, `sqlitekit:` → `sqlite:`, `svckit:` → `lifecycle:`,
  `viperkit:` → `config:`, `wailskit:` → `wails:`, `grpckit:` → `grpc:`,
  `connectrpckit:` → `connectrpc:`. Sentinels untouched.
- One patch release per module, each tag on its own commit: config v0.6.1, db/postgres v0.16.1,
  db/sqlite v0.4.1, http/gin v0.20.1, http/rest v0.21.2, lifecycle v0.6.1, nats v0.7.1,
  rpc/connectrpc v0.5.1, rpc/grpc v0.11.1, wails v0.4.1.
