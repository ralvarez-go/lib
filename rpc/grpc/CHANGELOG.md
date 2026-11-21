# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.11.2] - 2026-11-21
### Changed
- `google.golang.org/genproto/googleapis/rpc` refreshed and `golang.org/x/net` v0.63.0 (was
  v0.62.0).

## [0.11.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`grpc: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.11.0] - 2026-11-13

## [0.10.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/grpckit` (was `go.ralvarez.dev/grpckit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

## [0.9.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/grpckit` (was `github.com/ralvarezdev/grpckit`); every import changes. Minor bump.

## [0.8.2] - 2026-10-13

### Changed

- Require corekit v0.3.0.

## [0.8.1] - 2026-10-13

### Changed (request ids)

- `newRequestID` uses `crypto/rand.Text` instead of hex-encoding 16 random
  bytes, and no longer has to return "" on failure.

### Changed (client)

- `isLoopback` parses the host with `netip.ParseAddr` instead of `net.ParseIP`.

### Changed (lint)

- Stop enforcing declaration order in `decorder`; house style reviews it.

## [0.8.0] - 2026-10-12

### Added (corekit)

- `KindCode` maps `corekit.KindPrecondition` to `codes.FailedPrecondition`, so
  a lost optimistic-concurrency race is distinct from a duplicate.

## [0.7.0] - 2026-10-12

### Added (corekit)

- `KindCode`, `KindStatusError` and `KindErrorMapper`: map a
  [`corekit`](https://github.com/ralvarezdev/corekit) typed error to its gRPC
  status (Kind -> codes.Code, with the error-level Issues as `BadRequest`
  field violations) once, replacing the per-transport switch.

### Added (client resilience)

- `ClientConfig.Timeout` and `TimeoutClientUnary`: a default per-call deadline that never overrides the caller's.
- `grpcretry.UnaryClient`: retries idempotent unary calls on chosen status codes with the `resilience` retry policy.

## [0.6.0] - 2026-10-04

### Added

- `NewServer` / `ServerConfig`: recovery, logging, extra and validation interceptors in a fixed order, optional reflection.
- Standalone interceptors: `RecoveryUnary`, `RecoveryStream`, `LoggingUnary`, `LoggingStream`, `ValidateUnary`, `ValidateStream`, plus `Validator` and `InternalMessage`.
- `NewClient` / `ClientConfig`: lazy client that fails closed unless TLS or loopback plaintext is chosen (`ErrNoTransportSecurity`, `ErrConflictingTransport`, `ErrInsecureRemote`).

## [0.5.0] - 2026-10-03

### Changed

- Re-tag of 0.4.0; no repository changes.

## [0.4.0] - 2026-10-03

### Added

- Add request-id propagation and message-size limits

## [0.3.0] - 2026-10-03

### Added

- Register the standard gRPC health service

## [0.2.0] - 2026-10-03

### Added

- Add bearer authentication and error mapping

## [0.1.0] - 2026-09-30

### Added

- Add NewServer, NewClient and recovery, logging and validation interceptors

[Unreleased]: https://github.com/ralvarezdev/grpckit/compare/v0.8.2...HEAD
[0.1.0]: https://github.com/ralvarezdev/grpckit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/grpckit/compare/v0.1.0...v0.2.0
[0.3.0]: https://github.com/ralvarezdev/grpckit/compare/v0.2.0...v0.3.0
[0.4.0]: https://github.com/ralvarezdev/grpckit/compare/v0.3.0...v0.4.0
[0.5.0]: https://github.com/ralvarezdev/grpckit/compare/v0.4.0...v0.5.0
[0.6.0]: https://github.com/ralvarezdev/grpckit/compare/v0.5.0...v0.6.0
[0.7.0]: https://github.com/ralvarezdev/grpckit/compare/v0.6.0...v0.7.0
[0.8.0]: https://github.com/ralvarezdev/grpckit/compare/v0.7.0...v0.8.0
[0.8.1]: https://github.com/ralvarezdev/grpckit/compare/v0.8.0...v0.8.1
[0.8.2]: https://github.com/ralvarezdev/grpckit/compare/v0.8.1...v0.8.2
