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

// Send (looking up the recipient's subscriptions is the caller's job, same
// as looking up an email address before calling email.Mailer.Send):
subs, _ := store.FindByUserID(ctx, userID)
for _, sub := range subs {
    err := sender.Send(ctx, sub, webpush.Notification{Title: "...", Body: "..."})
    if errors.Is(err, webpush.ErrSubscriptionGone) {
        // The user unsubscribed or the browser expired it; it will never
        // work again.
        _ = store.DeleteByEndpoint(ctx, sub.Endpoint)
    }
}
```

`Send` returns nil only once the push service has accepted the notification
(any 2xx). A 404 or 410 returns an error wrapping `webpush.ErrSubscriptionGone`;
any other status (a rejected VAPID token, a throttled or oversized send, a push
service outage) returns an error carrying the status and the start of the
response body. Earlier releases did not read the response at all, so a
rejected send returned nil.

There's no orchestrating "send to user" helper in this module — deciding who
to notify and how to handle partial failures across a user's devices is
app-specific, the same way `email` doesn't wrap "look up this user's address
and mail them."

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
    auth       text        NOT NULL,
    p256dh     text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);
```

## Guide

See [docs/2026-07-04-pwa-push-notifications.md](docs/2026-07-04-pwa-push-notifications.md)
for the full picture: the frontend half (manifest, service worker, the
subscribe flow) this module doesn't cover, plus the VAPID/deployment gotchas
that motivated its design.
