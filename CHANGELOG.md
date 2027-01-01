# Changelog

All notable changes to this workspace are documented here. Each module also keeps its own
`CHANGELOG.md`, which is the one that matters for its consumers; this file records the repository
itself (scaffolding, workspace tooling, naming rules).

## Unreleased

### Added

- `errkind` and `conv`, grafted from `corekit` v0.6.0 with their history: the `corekit` root became
  `errkind`, `corekit/xconv` plus `saturate.go` became `conv`.
- `tick` (from `tick`) and `lifecycle` (from `svckit`) with their history.

- Repository scaffold: `go.work`, the module-matrix `Taskfile.yml`, `.golangci.yml`, `mise.toml`,
  CI and the pre-commit config.
- `task stdlib:check`: `errkind`, `lifecycle`, `tick` and `resilience` may import only the standard
  library and other modules of this workspace (`conv` is exempt: `shopspring/decimal`).
- Naming rules and the import-alias convention in the README.

- `term` (from `termkit`, with `huhform`/`dates`/`config` as `huh`/`datepicker`/`settings`) and
  `protobuf` (from `protokit`).
- `config/viper.Load[T]`: one loader with flag > environment > TOML > default, explicit key→env
  bindings, unknown file keys rejected and an optional validator (backlog `tcmxyt`).
- `config/koanf`: the koanf twin of `config/viper.Load[T]` (same precedence, bindings, strict decode
  and validator) on `github.com/knadh/koanf/v2`; `config/viper` retired after all consumers migrated
  (backlog `hrmhxv`).
- `nats.NewKV`: a bucket wrapper that retries the transient NATS sentinels with bounded backoff and
  structured logs (backlog `v4jswk`).
- `obs`: `NewLogger` (JSON `slog` with sensitive-key redaction), `ParseLevel` and `InitTracer` (OTLP
  HTTP, W3C propagator, no package-level tracer) (backlog `eeevvr`).

### Changed

- The README and `AGENTS.md` record the finished estate: where a module lives when it is not here
  (the framework owns what works without a deployment, the deployment owns its client), the eleven
  consumers, the tag discipline (cut after the commit, never move a published one, `v0.0.0` forces a
  fetch) and how to verify a published tag from a throwaway cache.

- The lint gate is the workspace's, not each source repository's. Where the stricter rules found
  real issues they were fixed (named constants, `maps.Clone`, `bytes.Equal`, `0o750` config dirs,
  wrapped errors); where they were about the shape of test fixtures or thin wrappers, the config
  carries a scoped exclusion.

### Notes

- 22 modules are grafted. `stylecheck` and `governance` are deliberately not: see the design's
  migration step 7. The old-to-new map is in `docs/designs/2026-11-13-library-consolidation.md`.
