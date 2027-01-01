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
- [x] Migrate personal app consumers (`ralvacommerce`, `ralvadocket`, `ralvafi`, `ralvagym`, `uns-platform`, `repuestos-edge-insiders`, others using viper directly).
- [x] Remove viper dependency from `go.ralva.dev/lib/config/viper` after consumers move; update docs/README and CHANGELOG.

## Progress (2026-12-31)
- Added the module in commit `8849fc5` (9 files, v0.1.0): `RejectFileSecrets`, `BindEnv`, `Load[T]`, `Options[T]`; `go.work` has `./config/koanf`.
- Tests/lint green (`GOWORK=off go test -count=1 -race ./...`, `go vet`, `golangci-lint`). - Published: tag `config/koanf/v0.1.0` on `8849fc5`; main pushed at `2f474e9`.
- Migrated consumers: `ralvacommerce` (`8906c1b`), `autoreports` (`0afd357`), `m2p` (`587f420`), `ralvadocket` (`96d862f`). `ralvagym` (`edc7d65`) migrated direct to koanf v2 without this module; `mcp-solver` (`5664c83`) and `plclang` (`c3135b7`) likewise in Automation Labs. Remaining consumers: `ralvafi` (`fr9hy8` active), `repuestos-edge-insiders` (`18f2w0` active), `uns-platform` (`enhg0c`); inspect direct viper use in `go.ralva.dev/lib/term`.
- Remaining: retire `config/viper`, docs/CHANGELOG.
- Released: lightweight tag `config/koanf/v0.1.0` at `8849fc5` (the module-changing commit, per the `task tag` convention); `main` and the tag go to origin with this release.

## Progress later (2026-12-31)
- `uns-platform` migrated (`05c3c3d9`): `internal/configfile` and `workerruntime` now use `go.ralva.dev/lib/config/koanf` v0.1.0; `enhg0c` closed. Also closed docs-lint item `x6639c`.
- `ralvafi` migrated (`33e5ea6a`): `clisetup.Store`, `config/koanf v0.1.0`, `mcpconfig`, CLI/apiserver callers/tests; zero external callers of `config/viper` or `term/settings.Load` remain.
- Retired `config/viper` module (removed from `go.work` and working tree; historical `config/viper/v0.1.2` tag stays in git).
- `term/settings.Load` now accepts `settings.Unmarshaler` (`Unmarshal(key string, out any) error`, satisfied by `*koanf.Koanf`); `spf13/viper` dropped from `term/go.mod`.
- Updated `README.md`, `CHANGELOG.md`, `config/README.md`, `config/koanf/README.md`, `term/README.md`, `term/CHANGELOG.md`.
- Verified: `lib/term` `go test -count=1 -race ./settings/...` (4 passed) and `go vet ./...`; zero `spf13/viper` imports in `lib`.
