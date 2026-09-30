# webpush

A reusable Go module for Web Push notifications — the `Sender` and
`SubscriptionStore` ports, a `Subscription`/`Notification` payload, and
adapters for sending (VAPID) and storage (Postgres). Reused across every
project in `../` the same way [`email`](../email) is a reused mechanism:
apps need it independently of any one domain model, so it's a shared module,
not a slice inside `identity`.

## Why this is a separate repo

Push notifications aren't an identity/auth concern, and they aren't tied to
any one app's domain — they're infrastructure, the same category as sending
an email. `identity`'s own spec draws exactly this line for `email` ("email
delivery is not a domain; it is a mechanism apps need independently of
identity"); the same reasoning applies here.

## Packages

| Package | Owns |
|---|---|
| `webpush` (root) | `Sender`/`SubscriptionStore` ports, `Subscription`/`Notification` types — no third-party imports |
| `vapid/` | adapter: `Sender` via `github.com/SherClockHolmes/webpush-go`, authenticated with a VAPID keypair |
| `cmd/vapidgen` | prints a new VAPID keypair |
| `postgres/` | adapter: `SubscriptionStore` via sqlc-generated code (`postgres/db/`) over `pgx` — same pattern as `identity/auth/postgres` |

## Quick start

```go
sender := vapid.New(vapid.Config{
    PublicKey:  cfg.VAPIDPublicKey,
    PrivateKey: cfg.VAPIDPrivateKey,
    Subscriber: "mailto:ops@example.com", // required — see the guide below
})
store := postgres.NewStore(pool)

// Subscribe (from your POST /push/subscribe handler):
_ = store.Save(ctx, webpush.Subscription{
    UserID:   userID,
    Endpoint: body.Endpoint,
    Auth:     body.Keys.Auth,
    P256dh:   body.Keys.P256dh,
})

// Send to everything a user has registered (load, send, prune):
res, err := webpush.Notify(ctx, store, sender, userID, webpush.Notification{Title: "...", Body: "..."})
// err is set only if the subscriptions could not be loaded; res.Outcomes has
// one entry per subscription, res.Sent()/Pruned()/Failed() summarise them.
```

`Send` returns nil only once the push service has accepted the notification
(any 2xx). Every failure is a `*webpush.SendError` (same shape as `email`'s
`smtp.SendError`, but in the root package so one check works for any adapter):

```go
var se *webpush.SendError
if errors.As(err, &se) {
    switch {
    case errors.Is(err, webpush.ErrSubscriptionGone): // 404/410: drop the subscription
    case se.Permanent():                              // 400/401/403/413, bad endpoint: do not retry
    case se.Temporary():                              // network, 429, 5xx: retry after se.RetryAfter
    }
}
```

`SendError.StatusCode` is the push service's status (0 before an answer),
`RetryAfter` is parsed from `Retry-After` (seconds or HTTP-date) on 429 and 503.
Other statuses carry the start of the response body in the message. Earlier
releases did not read the response at all, so a rejected send returned nil.

`webpush.Notify` only loads, sends and prunes (bounded concurrency via
`webpush.NotifyConfig{Concurrency: n}.Notify`, default 4; it prunes through
`UserEndpointDeleter` when the store has it). Deciding who to notify and what
to do about failed sends stays with the application.

### Endpoint safety

Endpoints are supplied by browsers, i.e. by users, so the `vapid` sender treats
them as untrusted (SSRF):

- `Subscription.Validate` requires an `https` URL with a host and no credentials.
- The default HTTP client refuses, at dial time on the resolved address (so DNS
  rebinding cannot bypass it), loopback, private, link-local, multicast,
  unspecified and CGNAT addresses (`webpush.ErrEndpointForbidden`), never
  follows redirects, ignores proxy environment variables and times out after
  `Config.Timeout` (default 10s).
- `Config.AllowedHosts` optionally restricts endpoints to hosts and their
  subdomains (`"fcm.googleapis.com"`); empty allows any public host.
- Notifications whose JSON exceeds `webpush.MaxPayloadSize` (3993 bytes, the
  plaintext that fits RFC 8030's 4096-byte body after RFC 8291 overhead) are
  rejected before sending (`webpush.ErrPayloadTooLarge`).
- `Config.AllowPrivateNetworks` turns the address guard off, for tests and local
  development only. `Config.HTTPClient` replaces the default client entirely,
  guard included.

### Keys and the frontend

`vapid.GenerateKeys()` (or `go run github.com/ralvarezdev/webpush/cmd/vapidgen`)
creates a keypair; `sender.PublicKey()` returns the value the frontend passes
as `applicationServerKey`.

### Subscription ownership

The endpoint URL identifies one browser registration and is unique across
users. `Save` upserts on it: if a different user logs in on the same browser
and subscribes, the row is transferred to them (newest login owns the
endpoint), and the keys, `UserAgent` and `ExpiresAt` are replaced by the new
values (unset clears). Use `DeleteByUserAndEndpoint` (prune, unsubscribe
handlers) rather than `DeleteByEndpoint` when the caller has a user, so a stale
delete cannot remove an endpoint someone else just took over, and
`DeleteByUserID` on account deletion. Both are optional interfaces
(`webpush.UserEndpointDeleter`, `webpush.UserDeleter`) the Postgres store
implements; `SubscriptionStore` itself is unchanged.

Because the upsert transfers an existing endpoint to whoever saves it, a user
who submits a victim's endpoint cannot read the victim's notifications
(payloads are encrypted to keys the browser generated) but can make the victim
stop receiving them on that browser: a denial of service, not a leak. Call
`Save` only with endpoints taken from the authenticated user's own browser, and
consider refusing the call when the endpoint already belongs to someone else:
`webpush.OwnerReader` (`Owner(ctx, endpoint) (userID, ok, err)`, implemented by
the Postgres store) reads the current owner. `Save` also validates the keys
(`webpush.ErrInvalidKeys`: auth must be 16 bytes, p256dh a valid uncompressed
P-256 point), and `Notify` prunes through `webpush.StaleDeleter` when the store
has it, so a subscription re-saved with fresh keys meanwhile is kept.

## Postgres schema

[`migrations/`](migrations/) holds the goose-formatted SQL migrations that
are the source of truth for `sqlc generate` (config in
[`sqlc.yaml`](sqlc.yaml); queries in `postgres/queries/`, generated code in
`postgres/db/` — do not edit that directory by hand, run `sqlc generate`
after changing a query or a migration). Call `migrate.Up` (see
[`migrate/`](migrate)) before the consuming app's own migrations to apply
them; webpush tracks its own history in a dedicated
`webpush_schema_version` table, independent of the app's.

Resulting schema (requires **PostgreSQL 18+** for `uuidv7()`):

```sql
CREATE TABLE push_subscriptions (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid        NOT NULL,
    endpoint   text        NOT NULL UNIQUE,
    auth       bytea       NOT NULL,
    p256dh     bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    user_agent text,         -- migration 004, nullable
    expires_at timestamptz   -- migration 004, nullable
);
CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);
```

## Guide

See [docs/2026-07-04-pwa-push-notifications.md](docs/2026-07-04-pwa-push-notifications.md)
for the full picture: the frontend half (manifest, service worker, the
subscribe flow) this module doesn't cover, plus the VAPID/deployment gotchas
that motivated its design.
