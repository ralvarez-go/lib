# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project adheres
to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.9.2] - 2026-11-21
### Added
- `sqlc.yaml`, the config `sqlc generate` reads. The README cited it, the tree did not have it, so
  the committed `postgres/db/` could not be regenerated. With sqlc v1.31.1 it reproduces byte for
  byte; the one non-default option is the `uuid` → `string` override the API already assumed.
### Changed
- goose v3.30.1 and `db/postgres` v0.16.1 (was v0.15.0); `db/postgres/pgtest` is now a direct
  requirement for the migration tests. puddle v2.2.4, compress v1.20.5 and properties v1.18.13 in
  the transitive graph. No API change.

## [0.9.1] - 2026-11-20
### Changed
- `db/postgres` v0.15.0: one pgx (5.13) across the estate. No API change.

## [0.9.0] - 2026-11-13

## [0.8.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/webpush` (was `go.ralvarez.dev/webpush`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- `sqlc`: Read the schema from the migrations directly
- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.7.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/webpush` (was `github.com/ralvarezdev/webpush`); every import changes. Minor bump.

## [0.6.4] - 2026-10-13

- No functional changes.

## [0.6.3] - 2026-10-13

### Changed

- Require pgkit v0.7.4.

## [0.6.2] - 2026-10-13

### Changed

- Require pgkit v0.7.2.

## [0.6.1] - 2026-10-13

### Changed

- Use the standard library `uuid` package (Go 1.27) in place of
  `github.com/google/uuid`; `NewV7` no longer returns an error. The dependency
  is now only indirect, through `pgkit/pgtest`.
- `go mod tidy` demotes `testcontainers-go/modules/postgres` to indirect: it is
  reached through `pgkit/pgtest`, not imported directly.

## [0.6.0] - 2026-10-02

### Added

- `webpush.ErrInvalidKeys`: `Subscription.Validate` (hence `Save` and `Send`)
  checks that `Auth` decodes (base64url) to exactly 16 bytes and `P256dh` to a
  65 byte uncompressed point that is on the P-256 curve. It is a permanent
  `SendError` cause.
- `webpush.SendError.IsPermanent()`, same meaning as `Permanent()`, so one
  `interface{ IsPermanent() bool }` check covers this library and `email`.
- `vapid.Config.MaxRetryAfter` (zero = 24h) clamps `SendError.RetryAfter`.
- Optional store interfaces `webpush.StaleDeleter` (`DeleteStale`, conditional
  prune that keeps a subscription re-saved with fresh keys) and
  `webpush.OwnerReader` (`Owner`, to refuse a `Save` for an endpoint another
  user owns), implemented by the postgres store.
- README and godoc document the `Save` ownership semantics: a user submitting a
  victim's endpoint can cut the victim off (denial of service) but cannot read
  anything; call `Save` only with endpoints from the authenticated user's own
  browser.

### Fixed (behaviour-visible)

- The dial-time address guard also refuses NAT64 (`64:ff9b::/96`,
  `64:ff9b:1::/48`), 6to4, Teredo and IPv4-compatible addresses embedding a
  forbidden IPv4 address, `0.0.0.0/8`, `255.255.255.255`, `192.0.0.0/24`, the
  documentation ranges, `198.18.0.0/15`, `240.0.0.0/4`, `192.88.99.0/24`,
  `fec0::/10`, `100::/64`, `2001:db8::/32`, `3fff::/20` and anything not a
  global unicast address.
- The default transport is built explicitly instead of cloning
  `http.DefaultTransport`, which panicked when that had been replaced.
- The push service's error body is quoted in `SendError` messages (log
  injection): `answered 400: "bad jwt"` instead of the raw text.
- `Retry-After` is capped (previously up to about 136 years).
- `Send` with malformed stored keys, or keys webpush-go cannot encrypt to, now
  fails with a permanent `SendError` wrapping `ErrInvalidKeys`, and `Notify`
  prunes such subscriptions (previously retried forever). `Save` rejects
  malformed keys; previously only empty ones were refused.
- `Notify` prunes through `StaleDeleter` when available, so a subscription the
  user re-saved between the 404/410 and the delete is no longer lost.

## [0.5.0] - 2026-09-30

### Added

- `webpush.SendError` (`Err`, `RetryAfter`, `StatusCode`; `Permanent()`,
  `Temporary()`) returned by `vapid.Sender.Send` for every failure; 429/5xx and
  network errors are temporary, 400/401/403/413 and other 4xx permanent,
  `Retry-After` (seconds or HTTP-date) is parsed on 429 and 503.
- `webpush.Notify` / `webpush.NotifyConfig.Notify`: load a user's subscriptions,
  send with bounded concurrency, prune gone ones, report per-subscription
  `Outcome`s in a `Result`.
- Optional store interfaces `webpush.UserEndpointDeleter`
  (`DeleteByUserAndEndpoint`) and `webpush.UserDeleter` (`DeleteByUserID`),
  implemented by the postgres store.
- `vapid.Config`: `AllowedHosts`, `HTTPClient`, `Timeout` (default 10s),
  `AllowPrivateNetworks`.
- `vapid.Sender.PublicKey`, `vapid.GenerateKeys`, `cmd/vapidgen`.
- `Subscription.UserAgent` and `Subscription.ExpiresAt` (zero = unset), stored
  by migration 004 (nullable `user_agent`, `expires_at`).
- Sentinels `ErrInvalidEndpoint`, `ErrEndpointForbidden`, `ErrEndpointNotAllowed`,
  `ErrPayloadTooLarge`; constant `MaxPayloadSize` (3993).
- Documented the `Save` upsert ownership semantics (newest login owns the
  endpoint).

### Changed (hardening; webpush has no consumers yet)

- `Subscription.Validate` (hence `Save` and `Send`) rejects endpoints that are
  not https URLs with a host, or that embed credentials.
- The default HTTP client refuses loopback, private, link-local, multicast,
  unspecified and CGNAT addresses at dial time, does not follow redirects,
  ignores proxy environment variables and times out after 10s (previously
  `http.Client{}` with none of these).
- `Send` returns errors as `*webpush.SendError` (still wraps
  `ErrSubscriptionGone` for 404/410; messages gain a `webpush: send failed:`
  prefix) and rejects JSON payloads over `MaxPayloadSize` before sending.
- `Save` replaces `user_agent` and `expires_at` on conflict, clearing them when
  unset.

### Fixed

- README schema listed `auth`/`p256dh` as `text`; they have been `bytea` since
  migration 003.
- `migrate` tests use pgkit `pgtest` defaults instead of their own container
  constants.

## [0.4.3] - 2026-09-29

### Changed

- Build on pgkit for migrations and the test container

## [0.4.2] - 2026-09-29

### Changed

- Require moby/go-archive v0.3.0

## [0.4.1] - 2026-09-29

### Fixed

- `postgres`: Reassign subscription on endpoint conflict

## [0.4.0] - 2026-07-13

### Changed

- `postgres`: Convert cryptographic keys to bytea storage and resolve parallel test
  flakes

## [0.3.0] - 2026-07-08

### Changed

- Bump dependencies and correct the goose dependency type

## [0.2.0] - 2026-07-08

### Fixed

- `vapid`: Strip redundant mailto prefix from subscriber subject to prevent token
  corruption

## [0.1.1] - 2026-07-06

### Added

- `webpush`: Implement decoupled schema migration engine and containerized testing
  lifecycle

## [0.1.0] - 2026-07-04

### Added

- `push`: Extract the functional web push module

### Changed

- `push/postgres`: Adopt sqlc for database access

[Unreleased]: https://github.com/ralvarezdev/webpush/compare/v0.6.4...HEAD
[0.1.0]: https://github.com/ralvarezdev/webpush/releases/tag/v0.1.0
[0.1.1]: https://github.com/ralvarezdev/webpush/compare/v0.1.0...v0.1.1
[0.2.0]: https://github.com/ralvarezdev/webpush/compare/v0.1.1...v0.2.0
[0.3.0]: https://github.com/ralvarezdev/webpush/compare/v0.2.0...v0.3.0
[0.4.0]: https://github.com/ralvarezdev/webpush/compare/v0.3.0...v0.4.0
[0.4.1]: https://github.com/ralvarezdev/webpush/compare/v0.4.0...v0.4.1
[0.4.2]: https://github.com/ralvarezdev/webpush/compare/v0.4.1...v0.4.2
[0.4.3]: https://github.com/ralvarezdev/webpush/compare/v0.4.2...v0.4.3
[0.5.0]: https://github.com/ralvarezdev/webpush/compare/v0.4.3...v0.5.0
[0.6.0]: https://github.com/ralvarezdev/webpush/compare/v0.5.0...v0.6.0
[0.6.1]: https://github.com/ralvarezdev/webpush/compare/v0.6.0...v0.6.1
[0.6.2]: https://github.com/ralvarezdev/webpush/compare/v0.6.1...v0.6.2
[0.6.3]: https://github.com/ralvarezdev/webpush/compare/v0.6.2...v0.6.3
[0.6.4]: https://github.com/ralvarezdev/webpush/compare/v0.6.3...v0.6.4
