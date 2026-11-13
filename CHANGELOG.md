# Changelog

All notable changes to this workspace are documented here. Each module also keeps its own
`CHANGELOG.md`, which is the one that matters for its consumers; this file records the repository
itself (scaffolding, workspace tooling, naming rules).

## Unreleased

### Added

- Repository scaffold: `go.work`, the module-matrix `Taskfile.yml`, `.golangci.yml`, `mise.toml`,
  CI and the pre-commit config.
- `task stdlib:check`: `errkind`, `service`, `tick` and `resilience` may import only the standard
  library and other modules of this workspace (`conv` is exempt: `shopspring/decimal`).
- Naming rules and the import-alias convention in the README.

### Notes

- No module has been grafted yet. The old-to-new map and the migration order are in
  `docs/designs/2026-11-13-library-consolidation.md`.
