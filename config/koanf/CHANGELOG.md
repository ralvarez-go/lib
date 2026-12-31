# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-31
### Added
- The module is new: `Load[T]` — flag > environment > TOML > default precedence, per-key environment
  bindings, a `CONFIG_FILE_<service>` override, rejection of keys the struct does not consume, and an
  optional validator. It is the koanf twin of `go.ralva.dev/lib/config/viper` on
  `github.com/knadh/koanf/v2`, so consumers can migrate one service at a time while the viper module
  stays as the compatibility shim.
