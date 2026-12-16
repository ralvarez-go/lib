# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-16

### Added
- `Config.Accept` algorithm allow-list, forwarded to the identity verifier, and
  `Verifier.PreflightVerifier()` so a consumer can mount `jwt.PreflightHandler`
  without rebuilding the verifier. The existing `NewVerifier` behavior is
  unchanged when `Accept` is empty (EdDSA only).

## [0.1.0] - 2026-11-21

### Added
- The module is new: local access-token verification for a resource server.
  `NewVerifier` takes either a JWKS URL with bounded staleness or a pinned key
  set for an offline edge, and `Validate` returns the identity library's claim
  set. It mints nothing and calls the issuer only to refresh the key set.
  Module path `go.ralva.dev/lib/auth`.
