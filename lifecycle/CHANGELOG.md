# Changelog
All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
## [0.7.0] - 2026-11-21
### Added
- **`Closers`**: the release stack two deployments were copying — `Add` right after a resource opens,
  `CloseAll` on the failure path (reverse order, once), and `Release` to hand the lot to the caller
  and disarm the rollback.
- **`ServerProtocols`**: the main HTTP listener's protocols — HTTP/1.1 plus cleartext HTTP/2, so a gRPC
  client reaches the Connect handlers inside the network without TLS.

## [0.6.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`lifecycle: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.6.0] - 2026-11-13
### Changed
- Moved to the `lib` workspace as `go.ralva.dev/lib/lifecycle` (was `go.ralva.dev/svckit`); package `svckit` → `lifecycle`. Git history is carried
  from the source repository.

## [0.5.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/svckit` (was `go.ralvarez.dev/svckit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

## [0.4.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/svckit` (was `github.com/ralvarezdev/svckit`); every import changes. Minor bump.

## [0.3.1] - 2026-10-13

- No functional changes.

## [0.3.0] - 2026-10-12

### Added

- `Timeouts` and `DefaultTimeouts()`: fill a server's zero I/O timeouts
  (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`) through
  `Config.Timeouts`. A field already set on the server wins; the zero value
  leaves the server untouched.

## [0.2.0] - 2026-10-11

### Added

- `Probe(ctx, url)`: a healthcheck subcommand's request. 200 is healthy; a redirect, another status or an
  unreachable server is an error, bounded by ctx.

## [0.1.0]

### Added

- `Serve` and `ServeListener`: bind first, serve `net/http`, graceful shutdown
  with a forced close on timeout, optional TLS, `OnListening` hook.
- `GRPCServer`, `ServeGRPC` and `ServeGRPCListener` for gRPC without importing
  grpc.
- `Group`, `Group.Go`, `Group.Wait` and `ServiceError`: first failure cancels
  siblings and names the failing service.
- `NotifyContext`, `ErrInterrupted`, `Finish` and `ExitCode` (0, 1, 130).

[Unreleased]: https://github.com/ralvarezdev/svckit/compare/v0.3.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/svckit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/svckit/compare/v0.1.0...v0.2.0
[0.3.0]: https://github.com/ralvarezdev/svckit/compare/v0.2.0...v0.3.0
[0.3.1]: https://github.com/ralvarezdev/svckit/compare/v0.3.0...v0.3.1
