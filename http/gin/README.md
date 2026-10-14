# ginkit

The [gin](https://github.com/gin-gonic/gin) glue for [`github.com/ralvarezdev/restkit`](https://github.com/ralvarezdev/restkit): the response helpers, validator registration and middleware every gin service built on restkit would otherwise copy. It lives in its own module so restkit stays free of any HTTP framework.

---

## Response helpers

- **`OK(c, data)`** — 200 with `restkit.Response[T]`.
- **`OKList(c, data, meta)`** — 200 with `meta` (see `restkit.NewCursorMeta` / `NewOffsetMeta`).
- **`OKMessage(c, data, message)`** — 200 with a message.
- **`Err(c, status, message)`** — error body `{"data":null,"message":...,"status":...}`; statuses >= 500 are logged with `slog.Error`, with `request_id` when `RequestID()` is installed.
- **`Abort(c, status, message)`** — same body as `Err`, via `AbortWithStatusJSON`, for middleware. Does not log.
- **`Validation(c, err)`** — 400 `validation failed` with the `errors` field map from `FormatValidationErrors`; 413 `request body too large` when the bind failed on a `MaxBodySize` cap.
- **`ValidationStatus(c, err, status)`** — `Validation` with a caller-chosen status (for example 422); `Validation` is `ValidationStatus` with 400.
- **`Problem(c, p)`** — RFC 9457 body (`application/problem+json`) with status `p.Status` (zero becomes 500).
- **`AbortProblem(c, p)`** — like `Problem`, but aborts and stamps `instance` and `correlation_id`.
- **`ValidationProblem(err, status)` / `ValidationProblemList`** — problem for a failed bind: `errors` as a field map or a `{pointer,title}` list; 413 for an oversized body.
- **`etag.NotModified(c, tag, cacheControl)`** (`ginkit/etag`) — sets `ETag` (and `Cache-Control`) and, for a GET or HEAD whose `If-None-Match` lists the tag, aborts with 304 and returns true. Weak comparison, so strong forms, lists and `*` match. Build the tag with `etag.Encode` or `etag.Weak`.
- **`etag.IfMatch(c, current)`** (`ginkit/etag`) — the write-side counterpart: enforces `If-Match` against a resource's last-modified time. A stale or unparseable version aborts with 412 (problem) and the current `ETag`; no header and `*` go on, so it is opt-in. Pair it with `etag.Encode(updatedAt)` on reads, and make the `UPDATE` itself conditional to close the compare-then-write window.

### Two error families

- **Envelope errors** (`Err`, `Validation`, `ValidationStatus`, `Abort`, `RecoveryWith`) write `restkit.Response` bodies: `{"data":null,"message":...,"errors":{...},"status":...}`. Choose them for an API whose clients already consume the envelope.
- **Problem errors** (`Problem`, `AbortProblem`, `ValidationProblem`, `ValidationProblemList`, `Recovery`) write RFC 9457 `application/problem+json`. Choose them for new APIs; `AbortProblem` also stamps `instance` and the correlation id.

Pick one family per API and use it everywhere, middleware included.

## Middleware

- **`RequestID()` / `CorrelationID(c)`** — `X-Request-Id` middleware (validates inbound ids), shared with `restkit/httpx`.
- **`Logger(cfg)`** — one slog record per request; never logs the query string; optional `UserID` extractor; `SkipPaths` and `SkipPrefixes` (for health checks and static assets).
- **`Recovery(cfg)`** — panic to 500 problem with correlation id, stack in the log only.
- **`RecoveryWith(cfg, respond)`** — same logging, but `respond(c)` writes the response, for an API whose errors are an envelope and not problem details (`respond` typically calls `Abort`).
- **`MaxBodySize(n)` / `MaxBodySizeFunc(limit)` / `IsBodyTooLarge(err)`** — cap the request body; the `Func` form picks the cap per request (by `c.FullPath()`, say) because wrapping twice cannot raise a limit.
- **`idempotency.New(cfg)`** (`ginkit/idempotency`; `idempotency.Config`) — `Idempotency-Key` handling over any `restkit/idempotency.Store` (for example `pgkit/idempotency`): replay with `Idempotency-Replayed: true`, 409 while in flight, 422 for a reused key with a different request, 5xx and panics release the key, store outage answers 503 without running the handler. Install after `RequestID` and auth.
- **`cors.New(cfg)`** (`ginkit/cors`; `cors.Config`, `cors.RequireOrigin`, `cors.ErrConfig`) — preflight and `Access-Control-*` headers on `gin-contrib/cors`, plus a startup check: no origins, a wildcard with credentials, a wildcard mixed with origins, or a malformed origin is an error, never "allow everyone". Always sets `Vary: Origin`; a foreign origin gets 403. Install it before middleware that sets `Vary`.
- **`RequireOrigin(origins)`** — optional CSRF-style gate for cookie-authenticated browser APIs: 403 problem unless `Origin` is listed. Also rejects requests with no `Origin`.
- **`RequireBearer(secret)`** — shared-secret gate: `Authorization: Bearer <secret>`, constant-time compare, 401 problem with `WWW-Authenticate: Bearer`. An empty secret returns `ErrEmptyBearerSecret` and a handler that 401s everything (fail closed).
- **`ratelimit.New(limiter, key)` / `ratelimit.With(limiter, key, ratelimit.Options)`** (`ginkit/ratelimit`) — see below.
- **`secureheaders.New(cfg)`** (`ginkit/secureheaders`; `secureheaders.Config`) — baseline hardening headers (nosniff, frame-deny, referrer, COOP/CORP, `Permissions-Policy`), opt-in HSTS and opt-in `Cache-Control: no-store` for a path prefix (the API group).
- **`gzip.New(cfg)`** (`ginkit/gzip`; `gzip.Config`) — compress responses over `gin-contrib/gzip` with a minimum length, excluded extensions and a level.
- **`Health()`, `Readiness(checks)`, `ReadinessWithTimeout(timeout, checks)`** — health and readiness handlers.

## Validation and pagination

- **`RegisterValidators()`** — configures gin's validator once: wire field names (json, then form/uri tag), `iso_date`, `gte_date=Field`. Safe to call concurrently.
- **`FormatValidationErrors(err)`** — `map[path]message`, keyed by the full wire path below the bound struct (`first_name`, `addr.zipCode`, `items[0].name`), names verbatim. `ValidationProblemList` turns these into JSON Pointers (`/items/0/name`, RFC 6901-escaped); a non-validation error becomes `{"_": err.Error()}`. Keys are dotted paths, not JSON Pointers, so they are ambiguous for map keys or json names containing `.`. At most `MaxValidationErrors` (100) entries.
- **`QueryPageSize`, `QueryPageNumber`** — query parameter helpers, each with a `Strict` variant that returns an error.
- **`testkit`** (subpackage) — test helpers: `NewRequest`, `WithBearer`, `WithHeader`, `Serve`, `DecodeJSON[T]`, `DecodeProblem`.

---

## Usage

```go
ginkit.RegisterValidators() // before routes are registered

r.GET("/things/:id", func(c *gin.Context) {
    t, err := store.Get(c.Request.Context(), c.Param("id"))
    if err != nil {
        ginkit.Err(c, http.StatusNotFound, "not found")
        return
    }
    ginkit.OK(c, t)
})

api.Use(ratelimit.New(limiter, func(c *gin.Context) (string, bool) {
    claims, ok := identitygin.Claims(c)
    if !ok {
        ginkit.Abort(c, http.StatusUnauthorized, "unauthorized")
        return "", false
    }
    return claims.UserID, true
}))
```

### Rate limiting

- When `key` returns `ok=false` it must already have responded (use `Abort`); the middleware then just returns.
- A denied request gets `429 {"data":null,"message":"too many requests","status":429}` and a `Retry-After` header rounded up to whole seconds, so a client that honours it never retries early.
- `ratelimit.With` adds `FailClosed` (503 + `Retry-After` on limiter error, for login routes; default fails open) and optional headers (off by default). `ratelimit.With(l, key, ratelimit.Options{Headers: true, PolicyName: "default"})` sets, on both allowed and 429 responses, the headers of [draft-ietf-httpapi-ratelimit-headers](https://datatracker.ietf.org/doc/draft-ietf-httpapi-ratelimit-headers/) (draft -11, an Internet-Draft, so the format may still change): `RateLimit-Policy: "default";q=<limit>;w=<window seconds>` and `RateLimit: "default";r=<remaining>;t=<reset seconds, rounded up>`. They need `Result.Limit > 0` (ratelimit v0.4.0+); `w` is added when the limiter has a `Policy()` method. 429 keeps `Retry-After`. `RefundWhen` (with `ratelimit.RefundNotModified` for a 304) gives the spent token back after the handler ran, on limiters with a `Refund(ctx, key) error` method (ratelimit v0.5.0+); a denied request is never refunded.
- If the limiter itself errors, the request is let through and a warning is logged: a limiter outage should not take the API down.

## Out of scope

A general ETag or cache middleware. `etag.NotModified` is the conditional-GET helper; `restkit/etag` has the ETag encoding and comparison, and the handler decides what tag and `Cache-Control` to send.

## Development

```bash
go test -race ./...
golangci-lint run ./...
```

## Related repositories

- [`restkit`](https://github.com/ralvarezdev/restkit) — companion Go kit.

## License

MIT.
