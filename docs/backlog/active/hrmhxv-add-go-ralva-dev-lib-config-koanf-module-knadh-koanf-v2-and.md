---
title: Add go.ralva.dev/lib/config/koanf module (knadh/koanf/v2) and retire viper
priority: p2
section: libs
topics:
    - go-review-2026-12-31
    - koanf-v2
---
## Context
User confirmed the config stack is `github.com/knadh/koanf/v2` (latest v2.4.1), replacing `spf13/viper`. This repo owns `go.ralva.dev/lib/config/viper` (406L) and `go.ralva.dev/lib/config`; personal apps and `repuestos-edge-insiders` consume them.

## Tasks
- [x] Add `go.ralva.dev/lib/config/koanf` module with env/file/flag providers, typed unmarshal into config sections, precedence/validation matching the current API, and tests.
- [x] Add the new module to `go.work` with a relative path; keep `config/viper` as deprecated compatibility shim until all consumers migrate.
- [ ] Migrate personal app consumers (`ralvacommerce`, `ralvadocket`, `ralvafi`, `ralvagym`, `uns-platform`, `repuestos-edge-insiders`, others using viper directly).
- [ ] Remove viper dependency from `go.ralva.dev/lib/config/viper` after consumers move; update docs/README and CHANGELOG.
