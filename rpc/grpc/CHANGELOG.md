# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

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
