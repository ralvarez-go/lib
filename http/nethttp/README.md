# nethttp

The `net/http` adapter for [`rest`](../rest): RFC 9457 problem responses, a request-id middleware, panic recovery, health and readiness probes, a server bootstrap, and a single-page-app file handler. It imports only the standard library, `rest/problem` and `lifecycle`, so a service that does not use a router framework — or wants one less dependency in its graph — gets the house conventions without pulling `gin`.

## What it provides

- **Server** — `NewServer(ServerConfig)` builds an `http.Server` that serves `GET /healthz` (plus `GET /readyz` and `GET /metrics` when configured), wraps a caller-owned mux (or an application `Handler` mounted at `/`, for a router from another package) in `RequestID` and `Recovery`, applies the lifecycle default timeouts, and shuts down gracefully through `Serve(ctx)`.

- **Problems** — `WriteProblem` writes an `application/problem+json` body; `Config.WriteError` logs the error with the request context and writes a problem for a status, hiding 5xx detail unless `Config.Debug` is set.
- **Recovery** — `Config.Recovery` turns a panic into a 500 problem and logs the stack. It re-panics `http.ErrAbortHandler`, as `net/http` expects.
- **Request ids** — `RequestID` accepts a valid inbound `X-Request-Id` or mints one, stores it in the context, and echoes it back. `RequestIDFromContext` reads it from anywhere, including `WriteProblem`.
- **Health** — `Health()` is liveness (always 200, no checks); `Readiness(checks)` and `ReadinessWithTimeout` run dependency checks and answer 503 with the failures when one fails.
- **Auth** — `RequireBearer(secret)` and `BearerToken(header)` for a service that terminates bearer auth itself.
- **Headers and assets** — `SecureHeaders(cfg)` and `SinglePageApp(fsys)` for a SPA served from an `embed.FS`, with a content-security policy that fits it.

## Usage

```go
cfg := nethttp.Config{Logger: log, Catalog: problems}

mux := http.NewServeMux()
mux.Handle("GET /healthz", nethttp.Health())
mux.Handle("GET /readyz", nethttp.Readiness(map[string]nethttp.Check{
    "postgres": pool.Ping,
}))

var h http.Handler = mux
h = nethttp.RequireBearer(token)(h)
h = cfg.Recovery(h)          // inside RequestID, so the 500 carries the id
h = nethttp.RequestID(h)
h = nethttp.SecureHeaders(secure)(h)

_ = http.ListenAndServe(addr, h)
```

Or let the package run it. `NewServer` mounts the probe and metrics routes and owns the middleware chain, so the caller only registers application routes:

```go
srv := nethttp.NewServer(nethttp.ServerConfig{
    Name:      "loans",
    Addr:      ":8080",
    Logger:    log,
    Problems:  nethttp.Config{Logger: log, Catalog: problems},
    Metrics:   promhttp.Handler(),
    Readiness: map[string]nethttp.Check{"postgres": pool.Ping},
})
srv.Mux().Handle("GET /loans/{id}", getLoan)

_ = srv.Serve(ctx) // graceful shutdown when ctx is canceled
```

A handler that fails writes the same body through one call:

```go
func (s *server) getLoan(w http.ResponseWriter, r *http.Request) {
    loan, err := s.store.Loan(r.Context(), r.PathValue("id"))
    if err != nil {
        cfg.WriteError(w, r, http.StatusNotFound, "", err) // problem.FromStatus on a 404
        return
    }
    _ = json.NewEncoder(w).Encode(loan)
}
```

## Request ids

One context key is owned by this package, so `WriteProblem` always finds the id the `RequestID` middleware assigned. The `gin` adapter uses the same key, which is why a service can mount both and still correlate logs.

`ValidRequestID` accepts only letters, digits and `. _ : -`, bounded in length, so an upstream proxy or client cannot forge a log line through the header; anything else is replaced.

## Health and readiness

`Readiness` runs the checks in name order, each under its own timeout (five seconds by default; `ReadinessWithTimeout` sets it), so one hung dependency cannot block the probe forever. It answers `{"status":"ok"}` with 200, or `{"status":"unavailable","failed":{"postgres":"..."}}` with 503. This body is the probe's own shape, not a problem detail — it is read by an orchestrator, not a client.

---

## Stability

Pre-1.0: the API may change until a second project has adopted it. Eight repositories already require this module.

## Related modules

- [`rest`](../rest) — the wire contract this adapter writes.
- [`gin`](../gin) — the same conventions for a Gin router.
- [`lifecycle`](../../lifecycle) — `Serve` for graceful shutdown around this handler.

## License

MIT. The licence text is at the workspace root.
