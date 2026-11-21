# rest

The framework-free half of the house REST conventions. It imports only the standard library and the stdlib-only [`errkind`](https://github.com/ralvarezdev/errkind) error vocabulary, so any HTTP framework adapter (see `gin`) and any client can share one wire contract.

## Packages


- **`rest`** — `Response[T]` envelope, `Meta` (offset and cursor variants), `NewCursorMeta`, `NewOffsetMeta`, `EncodeCursor` / `DecodeCursor`, and `EncodeCursorSep` / `DecodeCursorSep` for services that must keep an existing separator
- **`rest/problem`** — RFC 9457 problem details (`application/problem+json`, obsoletes RFC 7807): `Problem`, `FromStatus`, `Catalog` (per-status type URIs), `WithErrors`/`WithFieldErrors`, `WithCorrelationID`, `RedactServerError`, extension members
- **`rest/nethttp`** — `net/http` adapter, stdlib only: `WriteProblem`, `Config.WriteError`, `RequestID` middleware (validates inbound ids), `Config.Recovery` (re-panics `http.ErrAbortHandler`; `Config.PanicWriter` replaces the 500 problem for services whose errors are not problem details)
- **`rest/etag`** — weak ETags: `Encode` / `Decode` from a last-modified time (an `If-Match` value turns back into the timestamp, for compare-and-swap), `Weak(parts...)` for a hash of the inputs that determine a response, and `Match` (`If-None-Match` weak comparison, lists and `*`)
- **`rest/client`** — HTTP client core: bearer auth, `Do[T]`, `Pages[T]` (cursor iterator), one `*APIError` for both envelope and problem-details errors
- **`rest/httpcache`** — `http.RoundTripper` caching GET responses: `Cache-Control: max-age` freshness, `If-None-Match` revalidation, offline/refresh modes, pluggable `Store`
- **`rest/idempotency`** — the `Store` contract between `Idempotency-Key` middleware and its storage backend (pending/completed claims, `ErrLostClaim`), so a router adapter and a store can agree without importing each other
- **`rest/staticui`** — serves an embedded single-page app: a content-hashed file is immutable, a stable name is revalidated, a path without an extension falls back to the shell, a miss under the API prefix is a 404, with optional CSP, Cloudflare edge-cache header, session cookie on the shell and start-up gzip

---

## Wire format

```json
{"data": {...}, "meta": {"nextCursor": "...", "hasMore": true}, "status": 200}
{"data": null, "errors": {"email": "required"}, "message": "validation failed", "status": 400}
```

`Meta` field names are **camelCase** on purpose, unlike the snake_case bodies: existing clients depend
on it. `response_test.go` pins the exact bytes.

`Meta`'s int fields use `omitempty`, so a zero `total`, `page`, `perPage`, `totalPages` or `offset` is
omitted from the JSON; clients must treat a missing number as zero.

`NewOffsetMeta` is overflow-safe: `offset` is never negative (page below 1 gives 0) and saturates at
`math.MaxInt`. The lenient parsers (`PageSize`, `PageNumber`) fall back to the default on a bad value, and
`PageSize` clamps a size above `maxSize`; the strict parsers (`PageSizeStrict`, `PageNumberStrict`) return
an error for malformed, sub-1 and over-max values.

## Usage

```go
// Server side (framework adapter writes these):
resp := rest.Response[[]Loan]{Status: 200, Data: loans, Meta: rest.NewCursorMeta(next)}

// Client side: endpoint methods stay hand-written on top of Do / Pages.
c, _ := client.New(client.Config{
    BaseURL:  "https://api.example.com",
    BasePath: "/api",
    Token:    func(ctx context.Context) string { return tokenFor(ctx) },
})

loan, _, err := client.Do[Loan](ctx, c, http.MethodGet, "/loans/"+id, nil, nil)

for page, err := range client.Pages[Loan](ctx, c, "/loans", url.Values{"limit": {"50"}}) {
    if err != nil { return err }
    // page is []Loan; iteration follows meta.nextCursor until it is empty
}
```

Every non-2xx response becomes an `*client.APIError` (`Status`, `Message`, `Fields`, and `Problem` when
the server answered with problem details), so callers handle one error type.

## Response caching

`httpcache` is an `http.RoundTripper`: wrap it once, and a client serves cacheable GETs locally.

```go
tr, _ := httpcache.New(httpcache.Config{
    Store:         store,                // implements httpcache.Store
    DefaultMaxAge: time.Minute,          // fallback when a response carries no max-age
    Mode:          httpcache.ModeNormal, // ModeOffline serves only the cache; ModeRefresh always fetches
})
c, _ := client.New(client.Config{
    BaseURL: "https://api.example.com",
    HTTP:    &http.Client{Transport: tr},
})
```

It buffers cacheable 200 responses, serves them while fresh (`Cache-Control: max-age`, else `DefaultMaxAge`),
revalidates a stale entry with `If-None-Match` when it carries an `ETag` (a 304 reuses the stored body), and
never caches a non-GET, a non-200 or a `no-store` response. `Store` is the only required field; `DefaultKey`
scopes an entry by method, URL and a fingerprint of the `Authorization` header, so two credentials never
share a stored response.

An optional `Config.OnEvent` receives each decision (`miss`, `hit`, `revalidated`, `offline-miss`) for
tracing.

## Problem details

```go
p := problem.FromStatus(http.StatusBadRequest, "validation failed").
    WithErrors(map[string]string{"email": "required"})
// {"type":"about:blank","title":"Bad Request","detail":"validation failed","status":400,"errors":{...}}
```

Extension members are flattened into the object on the wire, and unknown members are kept when decoding
(RFC 9457 requires consumers to ignore extensions they do not recognise). The shape of `errors` is
application-defined; this package uses a field map.

---

## Stability

Pre-1.0: the API may change until a second project has adopted it.

## Related repositories

- [`gin`](https://github.com/ralvarezdev/gin) — Gin adapter for rest.
- [`grpc`](https://github.com/ralvarezdev/grpc) — companion Go kit.
- [`mcpserver`](https://github.com/ralvarezdev/mcpserver) — companion Go kit.
- [`lifecycle`](https://github.com/ralvarezdev/lifecycle) — companion Go kit.
- [`postgres`](https://github.com/ralvarezdev/postgres) — companion Go kit.
- [`sqlite`](https://github.com/ralvarezdev/sqlite) — companion Go kit.

## License

MIT. See [LICENSE](LICENSE).
