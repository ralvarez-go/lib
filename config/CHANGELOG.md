# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.10.0] - 2026-12-18
### Added
- **`sections`**: `Secrets`, the credential-registry shape, and the config key
  names that carry credentials in the shared sections.
- **`sections`**: `AndroidAssetLinks`, `AssetLinkRelation` typed enum,
  `AssetLinksNamespace`, `AssetLinkStatement`, and `AssetLinkTarget` with
  `WithDefaults`, `Validate`, and `AssetLinkStatements` for
  `/.well-known/assetlinks.json`.

## [0.9.0] - 2026-12-17
### Added
- **`sections`**: the configuration sections the services share - `Identity`, `NATS`,
  `Notifier`, `SMTP`, `WebPush` and `Valkey` - with their constants, the
  application-independent defaults and the validation that couples one section to another.

## [0.8.1] - 2026-11-21
### Fixed
- The unset-variable error chain names the underlying cause (`%w`), so `errors.Is` reaches the
  `*os.PathError` as well as `ErrNoHome`.
## [0.8.0] - 2026-11-21
### Added
- **`AppConfigDir`/`AppConfigDirs`**: the per-user config directory under `$XDG_CONFIG_HOME` or
  `~/.config`, the base each CLI recomputed.
- **`Expand`**: expands `$VAR` and `${VAR}` and a leading `~`, and fails naming an unset variable, so a
  missing `HOME` or token cannot silently become an empty path.

## [0.7.0] - 2026-11-20

### Changed
- **Breaking:** `viper.Load` and its helpers are their own module,
  `go.ralva.dev/lib/config/viper` v0.1.0. A consumer that imports
  `go.ralva.dev/lib/config/viper` adds that require; the import path is unchanged.
- This module no longer requires `viper`, `pflag` or `mapstructure`: the root package is
  stdlib-only in the dependency graph, not just in its imports.

## [0.6.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`config: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.6.0] - 2026-11-14

### Added

- `viper.Load[T]`: one loader with `flag > environment > TOML > default`
  precedence, explicit per-key environment bindings, an optional TOML file
  (`CONFIG_FILE_<service>` overrides the path), rejection of file keys the
  struct does not consume, and an optional validator. Backlog `tcmxyt`.

## [0.5.1] - 2026-11-13

### Fixed
- The `viper` subpackage declares its `viper` requirement, so a module that imports
  only the root package resolves.

## [0.5.0] - 2026-11-13

### Changed
- **Breaking:** the module path is `go.ralva.dev/lib/config` (was `go.ralva.dev/viperkit`);
  every import changes.

## [0.4.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/viperkit` (was `go.ralvarez.dev/viperkit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.3.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/viperkit` (was `github.com/ralvarezdev/viperkit`); every import changes. Minor bump.

## [0.2.0] - 2026-10-18

### Added

- `viperkit.ReadFileSecret(variable)` — the contents of the file named by
  `<variable>_FILE` without touching the environment. Same fail-closed rule:
  set-but-unreadable is an error.
- `viperkit/envconfig` — the env readers both identity-service and
  notifier-service copied: `String`, `Int` (positive), `NonNegativeInt`,
  `Duration` (positive), `Bool`, `List`, and `Secret`, which reads `KEY` or the
  file named by `KEY_FILE` and, unlike the service copies, fails closed on an
  unreadable `KEY_FILE` instead of returning "". `envconfig.Secrets` collects the
  errors of many reads (`Get`, `Err`) for a `Load()` that returns a struct.
  Stdlib-only.

### Changed

- `ResolveFileSecret` treats a whitespace-only `<VAR>_FILE` as unset (it used to
  try to open the blank path and fail).

## [0.1.1] - 2026-10-13

- No functional changes.

## [0.1.0] - 2026-10-10

### Added

- `viperkit.FileSecretName`, `viperkit.ResolveFileSecret` and
  `viperkit.ResolveFileSecrets`: resolve a `<VAR>_FILE` environment variable
  into `<VAR>` at config-load time, so a secret can be mounted as a file
  instead of placed in the environment. Stdlib only.
- `viperconfig.RejectFileSecrets`: fail when a loaded TOML config file defines
  a secret key.
- `viperconfig.BindEnv`: resolve `<envVar>_FILE` and bind a viper key to
  `<envVar>` in one call.

[Unreleased]: https://github.com/ralvarezdev/viperkit/compare/v0.2.0...HEAD
[0.1.0]: https://github.com/ralvarezdev/viperkit/releases/tag/v0.1.0
[0.1.1]: https://github.com/ralvarezdev/viperkit/compare/v0.1.0...v0.1.1
[0.2.0]: https://github.com/ralvarezdev/viperkit/compare/v0.1.1...v0.2.0
