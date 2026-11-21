# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.20.2] - 2026-11-21
### Changed
- Requires `http/nethttp` v0.2.0, `http/rest` v0.21.2 and `ratelimit` v0.10.0, the versions the
  workspace already resolves. No API change.

## [0.20.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`gin: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.20.0] - 2026-11-13

### Changed
- **Breaking:** the module path is `go.ralva.dev/lib/http/gin` (was `go.ralva.dev/ginkit`);
  every import changes.
### Removed
- The deprecated page-query wrappers: `rest` owns pagination, and `gin` re-exported it
  while the split was in flight.

## [0.19.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/ginkit` (was `go.ralvarez.dev/ginkit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- `ratelimit.With` gets both failure policies from `ratelimit.FailOpen` and `ratelimit.FailClosed` instead of handling the limiter error itself. The responses are unchanged: a limiter error still lets the request through (no headers, no refund) or answers 503 with `Retry-After` under `Options.FailClosed`. Needs the ratelimit release that adds them.

## [0.18.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/ginkit` (was `github.com/ralvarezdev/ginkit`); every import changes. Minor bump.

## [0.17.1] - 2026-10-19

### Deprecated

- `QueryPageSize`, `QueryPageNumber`, `QueryPageSizeStrict` and
  `QueryPageNumberStrict`: call the `restkit.PageSize`, `PageNumber`,
  `PageSizeStrict` and `PageNumberStrict` parsers with `c.Query(name)`.
- The `ginkit/testkit` package: no consumer; use `net/http/httptest`. Removal in
  the next major.

## [0.17.0] - 2026-10-16

### Added

- `secureheaders.Config.NoStorePrefixes` — `Cache-Control: no-store` under
  several path prefixes (adds to `NoStorePrefix`).
- `secureheaders.Config.ContentSecurityPolicy` — optional
  `Content-Security-Policy`, for a service that embeds a browser app.

## [0.16.0] - 2026-10-14

### Breaking

Middleware that owns a config type or its own dependency moved to a subpackage
and dropped the stuttering prefix. The response vocabulary (`OK`, `OKList`,
`OKMessage`, `Abort`, `AbortProblem`, `RequestID`, `Health`, ...) is unchanged.

| Before | After |
|---|---|
| `ginkit.CORS`, `ginkit.CORSConfig`, `ginkit.RequireOrigin`, `ginkit.ErrCORSConfig` | `cors.New`, `cors.Config`, `cors.RequireOrigin`, `cors.ErrConfig` (`ginkit/cors`) |
| `ginkit.Gzip`, `ginkit.GzipConfig` | `gzip.New`, `gzip.Config` (`ginkit/gzip`) |
| `ginkit.RateLimit`, `ginkit.RateLimitWith`, `ginkit.RateLimitOptions`, `ginkit.RefundNotModified` | `ratelimit.New`, `ratelimit.With`, `ratelimit.Options`, `ratelimit.RefundNotModified` (`ginkit/ratelimit`) |
| `ginkit.Idempotency`, `ginkit.IdempotencyConfig`, `ginkit.DefaultIdempotencyBodyLimit`, `ginkit.DefaultIdempotencyResponseLimit` | `idempotency.New`, `idempotency.Config`, `idempotency.DefaultBodyLimit`, `idempotency.DefaultResponseLimit` (`ginkit/idempotency`) |
| `ginkit.SecurityHeaders`, `ginkit.SecurityHeadersConfig` | `secureheaders.New`, `secureheaders.Config` (`ginkit/secureheaders`) |
| `ginkit.NotModified`, `ginkit.IfMatch` | `etag.NotModified`, `etag.IfMatch` (`ginkit/etag`) |

`ginkit.DefaultIdempotencyHeader`, `ginkit.HeaderIdempotencyReplayed` and the new
`ginkit.HeaderRetryAfter` stay in the root, shared by the subpackages.

## [0.15.4] - 2026-10-13

### Changed

- Require corekit v0.3.0 and restkit v0.13.3.

## [0.15.3] - 2026-10-13

### Changed

- Require corekit v0.2.0, ratelimit v0.5.2 and restkit v0.13.2.

## [0.15.2] - 2026-10-13

### Changed

- `ValidationProblemList` orders field errors with `slices.SortFunc`.

## [0.15.1] - 2026-10-13

### Changed

- `IsBodyTooLarge` and `validationEntries` use `errors.AsType` instead of
  `errors.As` over a pre-declared target.
- Stop enforcing declaration order in `decorder`; house style reviews it.

## [0.15.0] - 2026-10-12

### Added

- `AbortKind(c, err)`: map a [`corekit`](https://github.com/ralvarezdev/corekit)
  typed error to its RFC 9457 problem (`Kind.HTTPStatus` status,
  `Kind.DefaultMessage` detail, and the error's error-severity `Issues` as
  field entries). An unclassified or `KindUnknown` error is a bare 500, its
  cause logged through `gin.Context.Error`.

## [0.14.0] - 2026-10-12

### Added

- `SecurityHeaders(cfg)`: the baseline browser-hardening response headers
  (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, COOP, CORP,
  `Permissions-Policy`), opt-in HSTS and an opt-in `Cache-Control: no-store`
  default for a path prefix (the API group).
- `Gzip(cfg)`: response compression over `gin-contrib/gzip` with a minimum
  length, excluded extensions and an explicit level.

## [0.13.0] - 2026-10-11
### Added

- `RateLimitOptions.RefundWhen` and `RefundNotModified`: give back the token a
  request spent when the handler answered 304, on limiters that can refund
  (`Refund(ctx, key) error`, ratelimit v0.5.0+). A denied request is never
  refunded and a refund failure is logged, not surfaced.

## [0.12.0] - 2026-10-11

### Added

- `IfMatch`: enforces an `If-Match` precondition on a state-changing request
  against a resource's last-modified time (`restkit/etag`). A stale or
  unparseable version aborts with 412 and the current `ETag`; no header and `*`
  go on, so the guard is opt-in.

## [0.11.0] - 2026-09-30

### Added

- `RateLimitOptions.FailClosed`: reject with 503 and `Retry-After` when the
  limiter errors, instead of failing open (default unchanged). For login and
  other brute-force-sensitive routes.
- `MaxValidationErrors` (100): cap on the failures reported by
  `FormatValidationErrors` and `ValidationProblemList`.

### Fixed

- `RequireBearer` compares SHA-256 digests of the presented and expected
  secrets, so the secret's length no longer leaks through early return.
- `RateLimit`/`RateLimitWith`: a key function that returned `ok=false` without
  aborting used to let the request through; it now aborts with a 500 problem.
- `RateLimitOptions.PolicyName` is rendered as a valid RFC 8941 sf-string
  (printable ASCII, `"` and `\` escaped); names with other bytes fall back to
  `"default"` instead of emitting `\x00`/`\u` escapes.
- `ValidationProblemList` JSON Pointers escape `~` as `~0` and `/` as `~1` per
  RFC 6901 and split bracket indexes/map keys from dotted names unambiguously.
- Validation error output is capped at `MaxValidationErrors` entries.

### Documentation

- `FormatValidationErrors` keys are dotted paths, not JSON Pointers, and are
  ambiguous for map keys or json names containing `.`, `[` or `]`.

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

[Unreleased]: https://github.com/ralvarezdev/ginkit/compare/v0.17.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/ginkit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/ginkit/compare/v0.1.0...v0.2.0
[0.3.0]: https://github.com/ralvarezdev/ginkit/compare/v0.2.0...v0.3.0
[0.3.1]: https://github.com/ralvarezdev/ginkit/compare/v0.3.0...v0.3.1
[0.4.0]: https://github.com/ralvarezdev/ginkit/compare/v0.3.1...v0.4.0
[0.5.0]: https://github.com/ralvarezdev/ginkit/compare/v0.4.0...v0.5.0
[0.6.0]: https://github.com/ralvarezdev/ginkit/compare/v0.5.0...v0.6.0
[0.7.0]: https://github.com/ralvarezdev/ginkit/compare/v0.6.0...v0.7.0
[0.8.0]: https://github.com/ralvarezdev/ginkit/compare/v0.7.0...v0.8.0
[0.8.1]: https://github.com/ralvarezdev/ginkit/compare/v0.8.0...v0.8.1
[0.9.0]: https://github.com/ralvarezdev/ginkit/compare/v0.8.1...v0.9.0
[0.9.1]: https://github.com/ralvarezdev/ginkit/compare/v0.9.0...v0.9.1
[0.10.0]: https://github.com/ralvarezdev/ginkit/compare/v0.9.1...v0.10.0
[0.11.0]: https://github.com/ralvarezdev/ginkit/compare/v0.10.0...v0.11.0
[0.12.0]: https://github.com/ralvarezdev/ginkit/compare/v0.11.0...v0.12.0
[0.13.0]: https://github.com/ralvarezdev/ginkit/compare/v0.12.0...v0.13.0
[0.14.0]: https://github.com/ralvarezdev/ginkit/compare/v0.13.0...v0.14.0
[0.15.0]: https://github.com/ralvarezdev/ginkit/compare/v0.14.0...v0.15.0
[0.15.1]: https://github.com/ralvarezdev/ginkit/compare/v0.15.0...v0.15.1
[0.15.2]: https://github.com/ralvarezdev/ginkit/compare/v0.15.1...v0.15.2
[0.15.3]: https://github.com/ralvarezdev/ginkit/compare/v0.15.2...v0.15.3
[0.15.4]: https://github.com/ralvarezdev/ginkit/compare/v0.15.3...v0.15.4
[0.16.0]: https://github.com/ralvarezdev/ginkit/compare/v0.15.4...v0.16.0
[0.17.0]: https://github.com/ralvarezdev/ginkit/compare/v0.16.0...v0.17.0
[0.17.1]: https://github.com/ralvarezdev/ginkit/compare/v0.17.0...v0.17.1
