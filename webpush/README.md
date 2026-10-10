# webpush

A reusable Go module for Web Push notifications: the `Sender` and `SubscriptionStore` ports, `Subscription` and `Notification` types, and adapters for sending (VAPID) and storage (Postgres).

**Note:** This repository is archived and read-only.

Push notifications are infrastructure, not an identity or auth concern and not tied to any one app's domain, the same category as sending an email. That is why this is a separate module instead of a slice inside `identity`.

---

## Packages

- **`webpush`** (root) — `Sender` and `SubscriptionStore` ports plus `Subscription` and `Notification` types, with no third-party imports.
- **`vapid/`** — `Sender` adapter built on `github.com/SherClockHolmes/webpush-go`, authenticated with a VAPID keypair.
- **`cmd/vapidgen`** — Prints a new VAPID keypair.
- **`postgres/`** — `SubscriptionStore` adapter using sqlc-generated code (`postgres/db/`) over `pgx`.
- **`migrate/`** and **`migrations/`** — Embedded goose SQL migrations and a `migrate.Up` helper.

## Usage

```go
sender := vapid.New(vapid.Config{
    PublicKey:  cfg.VAPIDPublicKey,
    PrivateKey: cfg.VAPIDPrivateKey,
    Subscriber: "mailto:ops@example.com", // required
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

`webpush.Notify` only loads, sends and prunes. Bounded concurrency comes from `webpush.NotifyConfig{Concurrency: n}.Notify` (default 4), and pruning goes through `UserEndpointDeleter` when the store has it. Deciding who to notify and what to do about failed sends stays with the application.

### Errors

`Send` returns nil only once the push service has accepted the notification (any 2xx). Every failure is a `*webpush.SendError`:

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

`SendError.StatusCode` is the push service's status (0 before an answer), and `RetryAfter` is parsed from `Retry-After` (seconds or HTTP-date) on 429 and 503. Other statuses carry the start of the response body in the message.

### Keys and the frontend

`vapid.GenerateKeys()` or `go run github.com/ralvarezdev/webpush/cmd/vapidgen` creates a keypair. `sender.PublicKey()` returns the value the frontend passes as `applicationServerKey`.

## Endpoint safety

Endpoints are supplied by browsers, so the `vapid` sender treats them as untrusted (SSRF):

- **Validation** — `Subscription.Validate` requires an `https` URL with a host and no credentials.
- **Address guard** — The default HTTP client refuses loopback, private, link-local, multicast, unspecified and CGNAT addresses at dial time on the resolved address, so DNS rebinding cannot bypass it (`webpush.ErrEndpointForbidden`). It never follows redirects, ignores proxy environment variables and times out after `Config.Timeout` (default 10s).
- **`Config.AllowedHosts`** — Optionally restricts endpoints to hosts and their subdomains (`"fcm.googleapis.com"`); empty allows any public host.
- **Payload size** — Notifications whose JSON exceeds `webpush.MaxPayloadSize` (3993 bytes, what fits RFC 8030's 4096-byte body after RFC 8291 overhead) are rejected before sending (`webpush.ErrPayloadTooLarge`).
- **Test escape hatches** — `Config.AllowPrivateNetworks` turns the address guard off, for tests and local development only. `Config.HTTPClient` replaces the default client entirely, guard included.

## Subscription ownership

The endpoint URL identifies one browser registration and is unique across users. `Save` upserts on it: if a different user subscribes from the same browser, the row is transferred to them, and the keys, `UserAgent` and `ExpiresAt` are replaced by the new values (unset clears). `Save` also validates the keys (`webpush.ErrInvalidKeys`: auth must be 16 bytes, p256dh a valid uncompressed P-256 point).

- **Deleting** — Use `DeleteByUserAndEndpoint` (prune, unsubscribe handlers) rather than `DeleteByEndpoint` when the caller has a user, so a stale delete cannot remove an endpoint someone else just took over. Use `DeleteByUserID` on account deletion. Both are optional interfaces (`webpush.UserEndpointDeleter`, `webpush.UserDeleter`) the Postgres store implements; `SubscriptionStore` itself is unchanged.
- **Stale pruning** — `Notify` prunes through `webpush.StaleDeleter` when the store has it, so a subscription re-saved with fresh keys in the meantime is kept.
- **Takeover risk** — Because the upsert transfers an existing endpoint to whoever saves it, a user who submits a victim's endpoint cannot read the victim's notifications (payloads are encrypted to keys the browser generated) but can make the victim stop receiving them on that browser. Call `Save` only with endpoints taken from the authenticated user's own browser, and consider refusing when the endpoint already belongs to someone else: `webpush.OwnerReader` (`Owner(ctx, endpoint) (userID, ok, err)`, implemented by the Postgres store) reads the current owner.

## Postgres schema

[`migrations/`](migrations/) holds the goose-formatted SQL migrations that are the source of truth for `sqlc generate` (config in [`sqlc.yaml`](sqlc.yaml); queries in `postgres/queries/`). Do not edit `postgres/db/` by hand; run `sqlc generate` after changing a query or a migration. Call `migrate.Up` (see [`migrate/`](migrate)) before the consuming app's own migrations; webpush tracks its own history in a dedicated `webpush_schema_version` table.

Resulting schema (requires PostgreSQL 18+ for `uuidv7()`):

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

See [`docs/2026-07-04-pwa-push-notifications.md`](docs/2026-07-04-pwa-push-notifications.md) for the frontend half this module does not cover (manifest, service worker, subscribe flow) and the VAPID and deployment gotchas that motivated its design.

## License

MIT. See [LICENSE](LICENSE).
