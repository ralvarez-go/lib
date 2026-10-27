# ratelimit

A reusable Go module for rate limiting requests by key (user, IP, API key): the `Limiter` port, a `Config`/`Result` pair, and token-bucket adapters for in-memory and Valkey-backed enforcement.

Server-side inbound rate limiting is infrastructure any HTTP service needs. It is not an identity/auth concern (that is `identity/auth.AttemptLimiter`, which counts failed login attempts, not API throughput) and is not tied to any one app's domain, so it lives in its own repo, as [`webpush`](https://github.com/ralvarezdev/webpush) does.

---

## Packages

- **`ratelimit` (root)** — `Limiter` port, the optional `Refunder` capability (give back a token a cheap request spent, e.g. a 304), `Config`/`Result` types — no third-party imports
- **`memory/`** — adapter: in-process token bucket, guarded by a mutex — for tests and single-instance fallback
- **`valkey/`** — adapters: `Limiter` (token bucket) and `GCRALimiter` (GCRA), each an atomic Lua script over `github.com/valkey-io/valkey-go` — for multi-instance deployments sharing one Valkey

The root package declares the port; nothing outside `memory/` and `valkey/`
imports a specific backing store. A consumer wires whichever adapter fits
its deployment and depends only on `ratelimit.Limiter` everywhere else —
same hexagonal shape as `webpush.SubscriptionStore`/`postgres.Store`.

---

## Algorithm

Token bucket, not fixed window: each key starts with `Config.Burst` tokens
and refills continuously at `Config.Rate` tokens/second, capped at `Burst`.
`Allow` spends one token per call. This absorbs short bursts without letting
sustained traffic exceed `Rate` — a fixed window lets a key spend 2x its
budget by timing requests around the window boundary, which token bucket
doesn't allow.

`valkey.Limiter` performs the read-refill-spend cycle atomically in a single
Lua script per call, using the Valkey server's own `TIME` command rather
than the caller's clock — so concurrent instances never race on the same
key, and clock skew between app instances can't desynchronize a bucket's
state.

`valkey.GCRALimiter` admits/denies identically (same `Config`, same
`Result`) via GCRA — a token-bucket-equivalent algorithm that stores one
value per key (the theoretical arrival time of the next conforming request)
instead of two, and does less arithmetic per call. Prefer it over
`valkey.Limiter` unless you specifically want the token-bucket
implementation; see [docs/designs/2026-07-17-rate-limiting-algorithms.md](docs/designs/2026-07-17-rate-limiting-algorithms.md)
for the tradeoffs of algorithms not implemented here.

---

## Quick start

```go
cfg := ratelimit.Config{Rate: 10, Burst: 20} // 10 req/s, bursts up to 20

// Single instance / tests:
limiter, err := memory.New(cfg)

// Multiple instances sharing state:
limiter, err := valkey.New(client, cfg)     // token bucket
limiter, err := valkey.NewGCRA(client, cfg) // GCRA — same behavior, cheaper

// Framework-agnostic — the core doesn't know what Gin or net/http is,
// same as identity's auth.AttemptLimiter. Wrap it in your own middleware:
result, err := limiter.Allow(ctx, apiKey)
if err != nil {
    // limiter itself failed (e.g. store unreachable) — caller decides
    // whether to fail open or closed.
}
if !result.Allowed {
    // reject with result.RetryAfter
}
```

Every `Result` also carries `Limit` (the bucket capacity, `Config.Burst`) and
`Reset` (time until the key's bucket is fully replenished, measured after the
call). Zero means unknown; replies from older Valkey scripts without a reset
field decode with `Reset == 0`. Each limiter exposes `Policy()` returning
`ratelimit.Policy{Quota, Window}` (`Config.Policy()` computes the same), where
`Window` is `Burst/Rate`, the time to refill an empty bucket.

Two helpers cover what callers kept rewriting. `ratelimit.PerWindow(3, time.Hour)` is the `Config` for
"3 requests per hour" (a burst of 3, one token back every 20 minutes; a token bucket, not a sliding
window). `ratelimit.FailOpen(limiter, onError)` and `ratelimit.FailClosed(limiter, onError)` wrap any `Limiter`
with the failure policy as the only difference, both keeping `Refund` and `Policy` and both reporting the
outage to `onError`. `FailOpen` lets the request through with `Result.Degraded` set (use it where an outage
of the store must not take a feature down; skip the refund for a degraded result); `FailClosed` returns an
error matching `ErrLimiterUnavailable`, to answer 503 rather than 429 where the limit is the protection.

`ginkit.RateLimit` (in [`ginkit`](https://github.com/ralvarezdev/ginkit)) is such a middleware: it wraps
`Limiter.Allow` for Gin.

`memory.Limiter` evicts idle keys lazily (a bucket untouched for
`Burst/Rate` seconds has fully refilled and is dropped during a sweep on
`Allow`), so its map stays bounded by the number of recently active keys.

---

## Testing

`memory/` uses table-style unit tests with no external dependencies.
`valkey/` uses the exported [`valkeytest/`](valkeytest) package to spin up an
ephemeral Valkey container via testcontainers-go — no manual docker compose
step required (consumers can reuse it in their own tests). Run `task test:valkey` (docker required) or
`task test` for both.

---

## License

MIT. See [LICENSE](LICENSE).
