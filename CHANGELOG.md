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

### Notes

- `errkind` and `conv` are the first two modules. The rest, the old-to-new map and the migration
  order are in `docs/designs/2026-11-13-library-consolidation.md`.
