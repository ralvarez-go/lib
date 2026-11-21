# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.2] - 2026-11-21
### Changed
- The viper dependency tree moved: fsnotify v1.10.1, go-toml/v2 v2.4.3, locafero v0.12.0 and
  yaml/v3 v3.0.6. All are indirect; no direct requirement and no API changed.

## [0.1.1] - 2026-11-21

### Fixed
- `go.mod` declared no requirements although the package imports viper, pflag,
  `go-viper/mapstructure/v2` and `go.ralva.dev/lib/config`. A consumer only built because its own
  `go mod tidy` added those packages as indirect, so the module's dependency set was invisible and the
  selected versions were whatever the consumer's graph happened to hold.

## [0.1.0] - 2026-11-20

### Added
- The module is new: `Load[T]` — flag > environment > TOML > default precedence, per-key environment
  bindings, a `CONFIG_FILE_<service>` override, rejection of keys the struct does not consume, and an
  optional validator. It lives apart from `go.ralva.dev/lib/config` so a consumer that only needs
  file-sourced secrets never compiles viper, pflag or mapstructure.
