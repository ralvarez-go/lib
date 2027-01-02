---
title: Document retirement of lib/config/viper (still pinned by 17 uns-platform modules)
priority: p2
section: libs
topics:
    - config
    - viper
    - koanf
---
Cross-repo audit 2027-01-01 found `go.ralva.dev/lib/config/viper` is no longer present in `ralvarez-go/lib`, while **17 `uns-platform` modules** still require `go.ralva.dev/lib/config/viper v0.1.2` (and `lib/config v0.8.1`).

Done when the retirement and `lib/config/koanf` migration path are documented (or a compatibility decision is recorded).

## Review & Progress (2027-01-01)
- Exact retirement commit: `02f8c2f` (`refactor(config): retire viper and update term`), following `8849fc5` (`tag: config/koanf/v0.1.0`, `feat(config): add koanf twin of the viper loader`).

## Resolution (2027-01-01)
- Updated `config/README.md` with exact retirement commit `02f8c2f`, `config/koanf/v0.1.0` (`8849fc5`), and note that `uns-platform` still pins `v0.1.2`.
