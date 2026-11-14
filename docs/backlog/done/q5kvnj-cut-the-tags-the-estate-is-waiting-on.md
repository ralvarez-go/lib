---
title: Cut the tags the estate is waiting on
priority: p1
section: libs
---
Six published modules have to be re-cut before `ralvafi` and the rest of the estate can tidy. Each
one is fixed in its worktree and green; only the tag is missing.

| Module | Current | Why |
|---|---|---|
| `lib/config` | `config/v0.5.0` | its `go.mod` never required `github.com/spf13/viper`, so `config/viper` could not build for any consumer |
| `identity/gin` | `gin/v0.11.0` | the tag still requires `corekit`, `email`, `outbox`, `pgkit`, `tick` — all retired, all 404 |
| `ralvapass/client` | `client/v0.21.0` | the tag still requires `go.ralva.dev/email` |
| `identity/otel` | `otel/v0.3.0` | carries phantom `lib/email v0.7.0` and `lib/ratelimit v0.8.0` |
| `lib/http/rest` | `http/rest/v0.21.0` | the tag no longer matches the sum in `db/postgres`, `http/gin`, `http/nethttp` — it was moved after publication |
| `lib/db/postgres` | `db/postgres/v0.14.0` | same, against `outbox` and `webpush` |

The last two are the ones that matter most: a moved tag breaks every consumer that recorded the old
hash, and `GOWORK=off go build ./...` in `lib` currently fails for `db/postgres`, `http/gin`,
`http/nethttp`, `outbox` and `webpush` because of it.

Gate: `for d in <module>; do GOWORK=off go build ./...; done` green for all 22, and a consumer
resolving each new version from a clean `GOMODCACHE`.
