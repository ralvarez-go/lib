# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project adheres
to [Semantic Versioning](https://semver.org/).

## [Unreleased]

Recommended next version: v0.5.0.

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

## [0.4.3]

See the git history for earlier releases.
