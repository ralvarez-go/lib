# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.10.0] - 2026-09-30

### Added

- `RateLimitWith` and `RateLimitOptions{Headers, PolicyName}`: optional
  `RateLimit` and `RateLimit-Policy` response headers per
  draft-ietf-httpapi-ratelimit-headers (draft -11, an Internet-Draft, not an
  RFC), on allowed and 429 responses. Off by default; `RateLimit` is unchanged.
- `RequireBearer(secret)` and `ErrEmptyBearerSecret`: constant-time shared
  secret gate answering 401 problems with `WWW-Authenticate: Bearer`; an empty
  secret fails closed.

### Changed

- Bump ratelimit to v0.4.0 and restkit to v0.9.2.

## [0.9.1] - 2026-09-30

### Changed

- Require Go 1.27.1 and golangci-lint 2.14.0; make the golangci config valid
  against the v2 schema; add CLAUDE.md.

## [0.9.0] - 2026-09-30

### Added

- `ValidationStatus` to answer validation failures with a chosen status.

### Changed

- `FormatValidationErrors` keys errors on the full wire path.
- Bump restkit to v0.9.1.

## [0.8.1] - 2026-09-30

### Changed

- Bump ratelimit to v0.3.0 and fix the README scope line.

## [0.8.0] - 2026-09-30

### Added

- Strict page / page-size readers.

## [0.7.0] - 2026-09-30

### Added

- Health and readiness handlers and page-param readers.

## [0.6.0] - 2026-09-29

### Added

- `RecoveryWith` for APIs whose errors are not problems.
- `NotModified` for conditional GETs.

## [0.5.0] - 2026-09-29

### Added

- `MaxBodySizeFunc` for per-request body caps.
- `SkipPrefixes` option for the logger.

### Fixed

- Validation answers 413 when the bind failed on the body cap.

## [0.4.0] - 2026-09-29

### Added

- `CORS` and `RequireOrigin` with a startup config check.
- `testkit` subpackage with gin test helpers.

## [0.3.1] - 2026-09-29

### Changed

- Bump x/crypto, x/net, quic-go and ratelimit.

## [0.3.0] - 2026-09-29

### Added

- `Idempotency` middleware.

## [0.2.0] - 2026-09-29

### Added

- `RequestID`, `Logger`, `Recovery`, `MaxBodySize`, `AbortProblem` and
  `ValidationProblem`.

## [0.1.0] - 2026-09-29

### Added

- Response helpers, validators and the `RateLimit` middleware.

[0.10.0]: https://github.com/ralvarezdev/ginkit/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/ralvarezdev/ginkit/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/ralvarezdev/ginkit/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/ralvarezdev/ginkit/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/ralvarezdev/ginkit/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/ralvarezdev/ginkit/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/ralvarezdev/ginkit/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/ralvarezdev/ginkit/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/ralvarezdev/ginkit/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/ralvarezdev/ginkit/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/ralvarezdev/ginkit/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/ralvarezdev/ginkit/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/ralvarezdev/ginkit/releases/tag/v0.1.0
