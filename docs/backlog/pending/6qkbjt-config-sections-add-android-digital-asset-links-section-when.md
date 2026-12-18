---
title: 'config/sections: add Android Digital Asset Links section when a second app adopts it'
priority: p3
section: libs
topics:
    - config
    - android
related:
    - lib#2eb122
    - identity#6f3xbd
    - ralvafi#mdg5r9
    - ralvasend#pj0ack
---
Gated until a second app (for example `ralvasend#pj0ack` or `ralvagym`) serves
`/.well-known/assetlinks.json`.

Work:
1. Move `AndroidConfig`, typed `AssetLinkRelation` constants
   (`delegate_permission/common.handle_all_urls`, `delegate_permission/common.get_login_creds`),
   `AssetLinkStatement`/`AssetLinkTarget`, and 32-byte colon-separated SHA-256 fingerprint
   validation/normalization from `ralvafi/internal/config/android.go` into `config/sections`.
2. Pair with the Gin handler in `identity/gin` (`identity#6f3xbd`), then delete `ralvafi`'s local
   copy.

## Progress (2026-12-18)

Implemented (uncommitted, not tagged/published):
- Added `config/sections/android.go` (`AssetLinkRelation` typed enum, `AssetLinksNamespace`,
  `AndroidAssetLinks`, `AssetLinkStatement`, `AssetLinkTarget`, `WithDefaults`, `Validate`,
  `AssetLinkStatements`) and `config/sections/android_test.go`. Zero external deps.
- Verified: `golangci-lint run ./...` clean in `lib/config`; `go test -v ./sections/...` passed.
- Remaining: commit/tag/publish `lib/config`, then alias from `ralvafi/internal/config/android.go`.
