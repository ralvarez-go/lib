# mcpserver

Small helpers for MCP servers built on the official [go-sdk](https://github.com/modelcontextprotocol/go-sdk) (`v1.8.0`) that the SDK does not provide. Extracted from finance-platform's MCP server, with the tool-result and auth helpers from the plc-platform and uns-platform gateways.

**Note:** This module is `v0.x`. It is extracted from a single consumer, so the API is expected to move until a second MCP server adopts it.

## Features

- **`RecoverMiddleware(next)`** — `mcp.Middleware` (wraps an `mcp.MethodHandler`) that turns a handler panic into an error response instead of crashing the process.
- **`RecoverWith(cfg)`** — same, but logs through `cfg.Logger` (`*slog.Logger`, default `slog.Default()`) with the panic value and `debug.Stack()`.
- **`TokenCheck`** — `func(ctx, token) (userID, error)`: validates a token against your backend (for example `GET /auth/me`).
- **`BackendVerifier(check, extraKey)`** — `auth.TokenVerifier` that delegates to a `TokenCheck`, wraps failures with `auth.ErrInvalidToken`, and stores the verified token in `TokenInfo.Extra[extraKey]`.
- **`CallerToken(ctx, extraKey, fallback)`** — the verified caller's token from ctx if present, else `fallback` (for example a locally configured token).
- **`ErrorMsg{Public, Debug}`, `Get(debug, err)`, `ToolError(logger, err)`** — a tool error message that is safe by default: public mode gives `Public` (or, for a `DetailError`, the server's own message), debug mode adds the cause. `Debug` is an optional `fmt` format taking `(Public, err)`, default `"%s: %v"`. `ToolError` logs the cause and returns the agent-safe error to hand back from a tool handler, so the model never sees internals.
- **`AddTool(s, cfg, tool, handler)` / `SafeHandler(cfg, name, handler)`** — `mcp.AddTool` with every returned error made agent-safe: `"<tool> failed"`, or a `DetailError`'s own message, with the cause logged to `cfg.Logger` (`ToolConfig{Logger, Debug}`). A receiving middleware cannot do this: the SDK has already folded a handler error into the result by then. A `*jsonrpc.Error` still reaches the client as a protocol error.
- **`httpguard`** (subpackage) — net/http middleware in front of the MCP handler: `HostGuard(allowed)` (421 for a Host outside the list), `ClientIP(r, platformHeader)` and `IPKey` (the real client behind a platform proxy such as `CF-Connecting-IP`), `RateLimit(LimitConfig{Limiter, Key, Logger})` (429 with `Retry-After`, fails open) and `PerMinute{Rate, Burst}.Config(defaultRate, defaultBurst)`.
- **`http`** (subpackage) — the serve skeleton: `Handler`/`Serve(Config{MCP, Auth, Before, After, Addr, ...})` mounts the MCP handler on `/mcp` behind `Before` (host guard, cross-origin, per-address limit), `Auth` (bearer verification) and `After` (per-caller limit), with an unguarded `/healthz`, a header timeout and a graceful shutdown.
- **`DetailError`** — `error` plus `DebugString()`, for HTTP client errors whose message is fit for an agent and whose method, path and status are debug-only.
- **`Callers[V]` / `NewCallers[V]()`** — concurrency-safe per-caller state keyed by the verified `TokenInfo.UserID`; `Get(ctx)`, `Set(ctx, v)` and `Delete(ctx)`. A ctx with no verified caller shares one key.
- **`ui`** (subpackage) — MCP Apps helpers: `AddUIExtension`/`HasUI` (the `io.modelcontextprotocol/ui` capability), the typed `ToolUI`/`ResourceUI`/`CSP` metadata, `AddAppTool`/`AddAppOnlyTool` (a `ui://` result renderer, optionally app-only) and `AddAppResource` (a `text/html;profile=mcp-app` UI resource), plus `ValidateApp` as a drift guard. The `_meta.ui.*` keys and the MIME type are a draft, so expect a breaking change.
- **`config`** (subpackage) — writes an MCP server into the config the clients read: `.mcp.json` for Claude Code (`mcpServers`, `command`/`args`, or `type: http` with a URL) and `opencode.json` for OpenCode (`mcp.servers`, `type: local`/`remote`). One `Server{Name, Command | URL, Headers}`; other servers and keys are preserved, a repeated install changes nothing, and the flat `mcp.<name>` shape older tools wrote is read and rewritten nested.
- **`mcpserver`** (subpackage) — the MCP server builder over a backend port: `New(Config{...})` installs the recover middleware and makes `tools/list` cacheable (`ToolsTTL`); `RegisterTool(spec, argsSchema, outputSchema, handler)` registers a tool from its JSON Schemas; `SchemaSet`/`NewSchemaSet(fs.FS, dir)` loads them from an embedded tree (solving `go:embed` not crossing a module); a failure that is a `errkind` typed error becomes agent-safe text (`Messages` per kind, the `Issues` listed for `KindInvalid`); and a read-only tool is retried while the kind reports `Retryable` (brings `errkind` and `resilience`).

## Usage

```go
server := mcp.NewServer(&mcp.Implementation{Name: "my-mcp", Version: "1.0.0"}, nil)
server.AddReceivingMiddleware(mcpserver.RecoverMiddleware)

// Register tools through mcpserver.AddTool so a handler's error text never reaches the agent.
mcpserver.AddTool(server, mcpserver.ToolConfig{Logger: logger}, &mcp.Tool{Name: "get_thing"}, getThing)

verifier := mcpserver.BackendVerifier(func(ctx context.Context, token string) (string, error) {
    user, err := backend.Me(ctx, token)
    return user.ID, err
}, "backend_token")
protected := auth.RequireBearerToken(verifier, nil)(mcpHandler)

// Before the token is looked at: Host allow-list, then a per-address limit.
limit := httpguard.RateLimit(httpguard.LimitConfig{
    Limiter: addressLimiter, Key: httpguard.IPKey("CF-Connecting-IP"),
})
handler := httpguard.HostGuard([]string{"mcp.example.com"})(limit(protected))

// In a tool handler: call the backend as the caller, and keep per-caller state.
token := mcpserver.CallerToken(ctx, "backend_token", cfg.LocalToken)
activeProfile := mcpserver.NewCallers[string]() // shared; call Get/Set(ctx) per request
```

## Not included

`JSONResult` (the go-sdk fills tool `Content` from the output value when a handler returns a nil result) and pointer helpers (Go 1.26 `new(expr)`).

## Related repositories

- [`rest`](https://github.com/ralvarezdev/rest) — companion Go kit.

## License

MIT.
