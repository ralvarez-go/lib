---
title: Say which config API a consumer should use
priority: p3
section: libs
---
`config` ships two public APIs with nothing saying which is supported:

- package-level readers that read the ambient environment: `config.Bool/Duration/Int/String/List`
- `Load`, four-level precedence, added in v0.6.0 and never released in the CHANGELOG

A new consumer cannot tell which is the supported path, and the package doc describes the file-secret
helpers only.

### Gate
- The package doc states which API a new call site uses and what the other is for.
- The ambient readers are marked as the low-precedence fallback (or deprecated, if `Load` is the
  answer) — decided, not implied.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F7.

### Done 2026-11-20
- `config/config.go` documents the choice: `viper.Load` assembles a service's struct with
  flag > environment > TOML > default; the package-level readers are the low-precedence fallback at
  the point of use; file-sourced secrets apply to both.
