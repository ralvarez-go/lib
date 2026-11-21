# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.2] - 2026-11-21
### Changed
- `google.golang.org/genproto/googleapis/rpc` refreshed.

## [0.5.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`connectrpc: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.5.0] - 2026-11-13

## [0.4.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/connectrpckit` (was `go.ralvarez.dev/connectrpckit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

## [0.3.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/connectrpckit` (was `github.com/ralvarezdev/connectrpckit`); every import changes. Minor bump.

## [0.2.1] - 2026-10-17

### Fixed

- `clientcredentials`: Share one refresh and let each caller leave on its own context

## [0.2.0] - 2026-10-15

### Added

- Add an OAuth2 client-credentials token source for Connect clients

## [0.1.0] - 2026-10-15

### Added

- Add ConnectRPC server and client kit

[Unreleased]: https://github.com/ralvarezdev/connectrpckit/compare/v0.2.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/connectrpckit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/connectrpckit/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/ralvarezdev/connectrpckit/compare/v0.2.0...v0.2.1
