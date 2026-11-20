# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-11-20

### Added
- The module is new: `Load[T]` — flag > environment > TOML > default precedence, per-key environment
  bindings, a `CONFIG_FILE_<service>` override, rejection of keys the struct does not consume, and an
  optional validator. It lives apart from `go.ralva.dev/lib/config` so a consumer that only needs
  file-sourced secrets never compiles viper, pflag or mapstructure.
