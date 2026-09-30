# ginkit

The [gin](https://github.com/gin-gonic/gin) glue for
[`github.com/ralvarezdev/restkit`](https://github.com/ralvarezdev/restkit): the response helpers,
validator registration and rate-limit middleware every gin service built on restkit would otherwise
copy. It lives in its own module so restkit stays free of any HTTP framework.

| | |
|---|---|
| `OK(c, data)` | 200 with `restkit.Response[T]`. |
| `OKList(c, data, meta)` | 200 with `meta` (see `restkit.NewCursorMeta` / `NewOffsetMeta`). |
| `OKMessage(c, data, message)` | 200 with a message. |
| `Err(c, status, message)` | Error body `{"data":null,"message":...,"status":...}`; statuses >= 500 are logged with `slog.Error`, with `request_id` when `RequestID()` is installed. |
| `ValidationStatus(c, err, status)` | `Validation` with a caller-chosen status (for example 422); `Validation` is `ValidationStatus` with 400. |
| `Validation(c, err)` | 400 `validation failed` with the `errors` field map from `FormatValidationErrors`; 413 `request body too large` when the bind failed on a `MaxBodySize` cap. |
| `Problem(c, p)` | RFC 9457 body (`application/problem+json`) with status `p.Status` (zero becomes 500). |
| `AbortProblem(c, p)` | Like `Problem`, but aborts and stamps `instance` and `correlation_id`. |
| `ValidationProblem(err, status)` / `ValidationProblemList` | Problem for a failed bind: `errors` as a field map or a `{pointer,title}` list; 413 for an oversized body. |
| `RequestID()` / `CorrelationID(c)` | `X-Request-Id` middleware (validates inbound ids), shared with `restkit/httpx`. |
| `Logger(cfg)` | One slog record per request; never logs the query string; optional `UserID` extractor; `SkipPaths` and `SkipPrefixes` (for health checks and static assets). |
| `Recovery(cfg)` | Panic to 500 problem with correlation id, stack in the log only. |
| `RecoveryWith(cfg, respond)` | Same logging, but `respond(c)` writes the response, for an API whose errors are an envelope and not problem details (`respond` typically calls `Abort`). |
| `NotModified(c, tag, cacheControl)` | Sets `ETag` (and `Cache-Control`) and, for a GET or HEAD whose `If-None-Match` lists the tag, aborts with 304 and returns true. Weak comparison, so strong forms, lists and `*` match. Build the tag with `etag.Encode` or `etag.Weak`. |
| `MaxBodySize(n)` / `MaxBodySizeFunc(limit)` / `IsBodyTooLarge(err)` | Cap the request body; the `Func` form picks the cap per request (by `c.FullPath()`, say) because wrapping twice cannot raise a limit. |
| `Idempotency(cfg)` | `Idempotency-Key` handling over any `restkit/idempotency.Store` (for example `pgkit/idempotency`): replay with `Idempotency-Replayed: true`, 409 while in flight, 422 for a reused key with a different request, 5xx and panics release the key, store outage answers 503 without running the handler. Install after `RequestID` and auth. |
| `CORS(cfg)` | Preflight and `Access-Control-*` headers on `gin-contrib/cors`, plus a startup check: no origins, a wildcard with credentials, a wildcard mixed with origins, or a malformed origin is an error, never "allow everyone". Always sets `Vary: Origin`; a foreign origin gets 403. Install it before middleware that sets `Vary`. |
| `RequireOrigin(origins)` | Optional CSRF-style gate for cookie-authenticated browser APIs: 403 problem unless `Origin` is listed. Also rejects requests with no `Origin`. |
| `testkit` (subpackage) | Test helpers: `NewRequest`, `WithBearer`, `WithHeader`, `Serve`, `DecodeJSON[T]`, `DecodeProblem`. |
| `Abort(c, status, message)` | Same body as `Err`, via `AbortWithStatusJSON`, for middleware. Does not log. |
| `RegisterValidators()` | Configures gin's validator once: wire field names (json, then form/uri tag), `iso_date`, `gte_date=Field`. Safe to call concurrently. |
| `FormatValidationErrors(err)` | `map[path]message`, keyed by the full wire path below the bound struct (`first_name`, `addr.zipCode`, `items[0].name`), names verbatim; `ValidationProblemList` turns these into JSON Pointers (`/items/0/name`); a non-validation error becomes `{"_": err.Error()}`. Keys are dotted paths, not JSON Pointers, ambiguous for map keys/json names containing `.`; at most `MaxValidationErrors` (100) entries. Pointers are RFC 6901-escaped. |
| `RateLimit(limiter, key)` | Middleware gating requests by `key(c)`. |
| `RateLimitWith(limiter, key, RateLimitOptions)` | `RateLimit` plus `FailClosed` (503 + `Retry-After` on limiter error, for login routes; default fails open), a `key` that returns `ok=false` must abort itself (else 500), plus optional `RateLimit` / `RateLimit-Policy` headers (draft -11, see below). Off by default. |
| `RequireBearer(secret)` | Shared-secret gate: `Authorization: Bearer <secret>`, constant-time compare, 401 problem with `WWW-Authenticate: Bearer`. An empty secret returns `ErrEmptyBearerSecret` and a handler that 401s everything (fail closed). |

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

api.Use(ginkit.RateLimit(limiter, func(c *gin.Context) (string, bool) {
    claims, ok := identitygin.Claims(c)
    if !ok {
        ginkit.Abort(c, http.StatusUnauthorized, "unauthorized")
        return "", false
    }
    return claims.UserID, true
}))
```

## Rate limiting

- When `key` returns `ok=false` it must already have responded (use `Abort`); the middleware then
  just returns.
- A denied request gets `429 {"data":null,"message":"too many requests","status":429}` and a
  `Retry-After` header rounded **up** to whole seconds, so a client that honours it never retries early.
- `RateLimitWith(l, key, RateLimitOptions{Headers: true, PolicyName: "default"})` also sets, on both
  allowed and 429 responses, the headers of
  [draft-ietf-httpapi-ratelimit-headers](https://datatracker.ietf.org/doc/draft-ietf-httpapi-ratelimit-headers/)
  (draft -11; an Internet-Draft, not an RFC, so the format may still change):
  `RateLimit-Policy: "default";q=<limit>;w=<window seconds>` and
  `RateLimit: "default";r=<remaining>;t=<reset seconds, rounded up>`. They need `Result.Limit > 0`
  (ratelimit v0.4.0+); `w` is added when the limiter has a `Policy()` method. 429 keeps `Retry-After`.
- If the limiter itself errors, the request is let through and a warning is logged: a limiter outage
  should not take the API down.

## Out of scope

A general ETag or cache middleware. `NotModified` is the conditional-GET helper; `restkit/etag` has the ETag encoding and comparison, and the handler decides what tag and `Cache-Control` to send.

## Development

```bash
go test -race ./...
golangci-lint run ./...
```

## Two error families

- **Envelope errors** (`Err`, `Validation`, `ValidationStatus`, `Abort`, `RecoveryWith`) write
  `restkit.Response` bodies: `{"data":null,"message":...,"errors":{...},"status":...}`. Choose them for an API
  whose clients already consume the envelope.
- **Problem errors** (`Problem`, `AbortProblem`, `ValidationProblem`, `ValidationProblemList`, `Recovery`)
  write RFC 9457 `application/problem+json`. Choose them for new APIs; `AbortProblem` also stamps `instance` and
  the correlation id.

Pick one family per API and use it everywhere, middleware included.
