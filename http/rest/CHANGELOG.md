# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]
## [0.24.0] - 2026-12-16
### Added
- `httpcache.Entry.Header` stores the response headers and `cachedResponse` restores them on a fresh hit, a 304 revalidation and an offline hit, so pagination (`Link`) and rate-limit headers survive a cached response. Stores that do not persist headers keep the previous `ETag`/`Content-Type` fallback.
- `client.RequestOptions`, `Client.SendWith`, `client.DoWith` and `client.PutWith`: per-request headers (`If-Match`, `Idempotency-Key`, endpoint headers) and an optional token override. `Send`, `Do`, `Get`, `Post`, `Put`, `Delete` and `List` keep their existing behavior.
- `http/rest/idempotency/memory`: a bounded, concurrency-safe `idempotency.Store` for single-process servers and tests, with pending timeout and oldest-record eviction.

## [0.23.1] - 2026-11-21
### Fixed
- A `GET` no longer presets `Content-Length`; a gzip middleware in front must be free to decide and
  label the body it writes. `HEAD` still reports the length.
## [0.23.0] - 2026-11-21
### Changed
- `staticui` answers a method other than GET/HEAD with `405` and `Allow: GET, HEAD` instead of `404`.
- The shell writes its session cookie before the conditional check, so a `304` refreshes it instead of
  letting the session expire while the browser revalidates.
## [0.22.0] - 2026-11-21
### Added
- **`staticui`**: serves an embedded single-page app from the API process. A content-hashed file is
  immutable, a stable name is revalidated, a path without an extension falls back to the shell, and a
  miss under the API prefix is a 404 rather than HTML. Optional CSP and security headers, the
  Cloudflare edge-cache header, a session cookie on the shell, and start-up gzip; ETags give a 304 on
  a conditional request.

## [0.21.2] - 2026-11-20
### Changed
- Error strings name the module they come from (`rest: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.21.1] - 2026-11-13

- No functional changes.

## [0.21.0] - 2026-11-13

### Changed
- **Breaking:** the module path is `go.ralva.dev/lib/http/rest` (was `go.ralva.dev/restkit`);
  every import changes.
### Added
- `client.Get`, `client.List`, `client.Post`, `client.Put` and `client.Delete` — the request helpers every consumer wrote around `Do` (`ralvafi/internal/restwire`, `identityclient/rest`, the `uns-platform` REST adapters): they pick the method, keep the envelope and the `APIError` mapping, and `List` returns the pagination metadata. `Do` and `Pages` are unchanged.

## [0.19.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/restkit` (was `go.ralvarez.dev/restkit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.18.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/restkit` (was `github.com/ralvarezdev/restkit`); every import changes. Minor bump.

## [0.17.0] - 2026-10-18

### Added

- `restkit.ClampPageSize(n, def, maxSize int) int` — `PageSize` for a size that is
  already an int: zero or less is `def`, above `maxSize` is `maxSize`, `maxSize <= 0`
  is no cap. Replaces the per-service `clampPage` copies.
- `restkit.EncodeTimeCursor(at, id)` and `restkit.DecodeTimeCursor(token)` — the
  cursor of a listing ordered by a timestamp and an id: base64url of
  `<RFC 3339 UTC>|<id>`, the token the services already hand out. An empty token
  decodes to the first page; anything malformed is `ErrInvalidCursor`.
- `problem.Catalog.Typed(status, slug, detail)` — a problem whose type is
  `Prefix+slug` for answers more specific than their status (a 403
  `second-factor-required`, a 503 `identity-unreachable`).

### Changed

- `problem.Catalog` overrides may now leave `Slug` or `Title` empty; the empty
  field falls back to the value derived from the HTTP status text instead of
  being emitted empty.

### Deprecated

- `httpx.QueryPageSize`, `QueryPageNumber`, `QueryPageSizeStrict` and
  `QueryPageNumberStrict`: call the `restkit.PageSize`, `PageNumber`,
  `PageSizeStrict` and `PageNumberStrict` parsers with the query value.
- `restkit.NewOffsetMeta` and `client.Pages`: no consumer; removal in the next
  major.

## [0.16.1] - 2026-10-17

### Fixed

- The `SinglePageApp` tests did not compile in v0.16.0 (a broken helper signature); the handler itself was unaffected.

## [0.16.0] - 2026-10-17

### Added

- `httpx.SinglePageApp(fs.FS)` — serves a built single-page app: a file when it exists, `index.html` for a
  deep link, 404 for a missing asset, `no-cache` on the shell and immutable caching under `assets/`, GET and
  HEAD only, and 503 when the app was not built into the binary. Extracted from the two services that each
  carried an identical copy.

## [0.15.0] - 2026-10-16

### Added

- `httpx.SecureHeaders(SecureHeadersConfig)` — net/http middleware that sends
  `X-Content-Type-Options`, `X-Frame-Options` and `Referrer-Policy`, an
  optional `Content-Security-Policy`, and `Cache-Control: no-store` for paths
  under configured prefixes, so token and one-time-secret answers are never
  cached. `httpx.SinglePageAppCSP` is a ready policy for an embedded app.

## [0.14.0] - 2026-10-16

### Added

- `httpx.BearerToken(header)` — the shared, case-insensitive
  Authorization bearer parser (the one `RequireBearer` already used), so
  framework adapters and services stop re-implementing it.

## [0.13.3] - 2026-10-13

### Changed

- Require corekit v0.3.0.

## [0.13.2] - 2026-10-13

### Changed

- `runChecks` and `Problem.Marshal` order string keys with `slices.Sort`.

## [0.13.1] - 2026-10-12

### Fixed

- `client.MapStatus` maps 412 to `corekit.KindPrecondition` (not
  `corekit.KindConflict`), so a lost optimistic-concurrency race is distinct
  from a duplicate.

## [0.13.0] - 2026-10-12

### Added

- `client.MapStatus` and `client.AsKind`: map an HTTP status, or an
  `*client.APIError`/`*corekit.Error`, to a
  [`corekit`](https://github.com/ralvarezdev/corekit) Kind, so a client
  classifies a REST failure once without re-deriving the kind from the status.
- `httpcache.Config.OnEvent`: a callback invoked with each cache decision
  (`EventMiss`, `EventHit`, `EventRevalidated`, `EventOfflineMiss`), for
  tracing which requests hit, fetched or revalidated.

## [0.12.0] - 2026-10-05

### Added

- `httpcache`: Report cache decisions via OnEvent

## [0.11.1] - 2026-10-05

### Fixed

- `httpcache`: `ModeOffline` no longer falls through to the origin for a
  request the `Cacheable` predicate rejects (or a non-GET); it returns
  `ErrOfflineMiss`. Offline now never contacts the network.

## [0.11.0] - 2026-10-05

### Added

- `httpcache`: an `http.RoundTripper` that caches GET responses with HTTP cache
  semantics — `Cache-Control: max-age` freshness, `If-None-Match` revalidation
  (a 304 reuses the stored body) and offline/refresh modes — over a pluggable
  `Store`. Standard library only.

### Fixed

- `httpx.RequireBearer` now matches the `Bearer` auth-scheme case-insensitively
  (RFC 9110) and tolerates any whitespace between scheme and token, matching
  `ginkit.RequireBearer`. It still fails closed; only the first `Authorization`
  header is consulted.

## [0.10.1] - 2026-09-30

### Fixed

- `httpx`: Match the Bearer scheme case-insensitively in RequireBearer

## [0.10.0] - 2026-09-30

### Added

- `httpx.RequireBearer`: net/http middleware gating a handler behind a static
  bearer secret (constant-time, 401 problem+json with `WWW-Authenticate:
  Bearer`, empty secret fails closed).

## [0.9.2] - 2026-09-30

### Changed

- Require Go 1.27.1 and golangci-lint 2.14.0.

## [0.9.1] - 2026-09-30

### Fixed

- `NewOffsetMeta` guards against overflow and a negative offset.

## [0.9.0] - 2026-09-30

### Added

- Strict page and page-size parsers.

## [0.8.0] - 2026-09-30

### Added

- `httpx` health and readiness handlers and page-param parsing.

## [0.7.0] - 2026-09-30

### Added

- `client.APIError.DebugString` for detail-error adapters.

## [0.6.0] - 2026-09-29

### Added

- `httpx.Config.PanicWriter` to shape the recovered-panic response.
- `etag.Weak`, a weak ETag hashed from a response's inputs.

## [0.5.0] - 2026-09-29

### Added

- Cursor codec lets a service keep its own separator.
- Weak ETags from a last-modified time.

## [0.4.1] - 2026-09-29

### Changed

- Order `idempotency` declarations for decorder.

## [0.4.0] - 2026-09-29

### Added

- `idempotency` store contract shared by ginkit and pgkit.

## [0.3.0] - 2026-09-29

### Added

- `httpx`, the net/http adapter (problem responses, request id, recovery).

## [0.2.0] - 2026-09-29

### Added

- `problem`: correlation id, status catalog, 5xx redaction and field-error
  lists.

## [0.1.0] - 2026-09-29

### Added

- REST envelope, cursor codec, problem details and client core.

[Unreleased]: https://github.com/ralvarezdev/restkit/compare/v0.17.0...HEAD
[0.1.0]: https://github.com/ralvarezdev/restkit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/restkit/compare/v0.1.0...v0.2.0
[0.3.0]: https://github.com/ralvarezdev/restkit/compare/v0.2.0...v0.3.0
[0.4.0]: https://github.com/ralvarezdev/restkit/compare/v0.3.0...v0.4.0
[0.4.1]: https://github.com/ralvarezdev/restkit/compare/v0.4.0...v0.4.1
[0.5.0]: https://github.com/ralvarezdev/restkit/compare/v0.4.1...v0.5.0
[0.6.0]: https://github.com/ralvarezdev/restkit/compare/v0.5.0...v0.6.0
[0.7.0]: https://github.com/ralvarezdev/restkit/compare/v0.6.0...v0.7.0
[0.8.0]: https://github.com/ralvarezdev/restkit/compare/v0.7.0...v0.8.0
[0.9.0]: https://github.com/ralvarezdev/restkit/compare/v0.8.0...v0.9.0
[0.9.1]: https://github.com/ralvarezdev/restkit/compare/v0.9.0...v0.9.1
[0.9.2]: https://github.com/ralvarezdev/restkit/compare/v0.9.1...v0.9.2
[0.10.0]: https://github.com/ralvarezdev/restkit/compare/v0.9.2...v0.10.0
[0.10.1]: https://github.com/ralvarezdev/restkit/compare/v0.10.0...v0.10.1
[0.11.0]: https://github.com/ralvarezdev/restkit/compare/v0.10.1...v0.11.0
[0.11.1]: https://github.com/ralvarezdev/restkit/compare/v0.11.0...v0.11.1
[0.12.0]: https://github.com/ralvarezdev/restkit/compare/v0.11.1...v0.12.0
[0.13.0]: https://github.com/ralvarezdev/restkit/compare/v0.12.0...v0.13.0
[0.13.1]: https://github.com/ralvarezdev/restkit/compare/v0.13.0...v0.13.1
[0.13.2]: https://github.com/ralvarezdev/restkit/compare/v0.13.1...v0.13.2
[0.13.3]: https://github.com/ralvarezdev/restkit/compare/v0.13.2...v0.13.3
[0.14.0]: https://github.com/ralvarezdev/restkit/compare/v0.13.3...v0.14.0
[0.15.0]: https://github.com/ralvarezdev/restkit/compare/v0.14.0...v0.15.0
[0.16.0]: https://github.com/ralvarezdev/restkit/compare/v0.15.0...v0.16.0
[0.16.1]: https://github.com/ralvarezdev/restkit/compare/v0.16.0...v0.16.1
[0.17.0]: https://github.com/ralvarezdev/restkit/compare/v0.16.1...v0.17.0
