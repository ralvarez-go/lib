# Changelog

All notable changes to this module are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the module adheres to
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.1] - 2026-11-21
### Added
- A runnable `ExampleValidName` and the module's LICENSE.

## [0.1.0] - 2026-11-15

### Added

- `secrets.Store` (`Put`, `Get`, `Delete`) with `ErrNotFound`, `ErrUnavailable`, `ErrInvalidName` and `ValidName`.
- `secrets/memory`, an in-memory store; `secrets/storetest`, the contract tests an adapter runs.
- `secrets/openbao`, a store over OpenBao / Vault KV v2 with AppRole login, speaking the HTTP API with `net/http` (no dependency).
