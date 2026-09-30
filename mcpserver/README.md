# mcpkit

Small helpers for MCP servers built on the official
[go-sdk](https://github.com/modelcontextprotocol/go-sdk) (`v1.8.0`) that the SDK does not provide.
Extracted from finance-platform's MCP server, with the tool-result and auth helpers from the plc-platform and uns-platform gateways.

| | |
|---|---|
| `RecoverMiddleware(next)` | `mcp.Middleware` (wraps an `mcp.MethodHandler`) that turns a handler panic into an error response instead of crashing the process. |
| `TokenCheck` | `func(ctx, token) (userID, error)`: validates a token against your backend (e.g. `GET /auth/me`). |
| `BackendVerifier(check, extraKey)` | `auth.TokenVerifier` that delegates to a `TokenCheck`, wraps failures with `auth.ErrInvalidToken`, and stores the verified token in `TokenInfo.Extra[extraKey]`. |
| `CallerToken(ctx, extraKey, fallback)` | The verified caller's token from ctx if present, else `fallback` (e.g. a locally configured token). |
| `ErrorMsg{Public, Debug}` / `Get(debug, err)` | A tool error message that is safe by default: public mode gives `Public` (or, for a `DetailError`, the server's own message), debug mode adds the cause. `Debug` is an optional `fmt` format taking `(Public, err)`, default `"%s: %v"`. |
| `DetailError` | `error` plus `DebugString()`, for HTTP client errors whose message is fit for an agent and whose method, path and status are debug-only. |
| `ToolOutput[T]` / `ToolStatus` | One status, message and errors envelope for every tool; `String()` renders it for the agent with `Data`'s own text after it. |
| `ToolError[T](msg, errs...)` / `ToolSuccess(data, msg)` | Build the `(*mcp.CallToolResult, ToolOutput[T], error)` a handler returns. `ToolError` sets `IsError`; `T`'s `String` must cope with its zero value. |
| `BearerToken(req)` | The bearer token from the tool call's HTTP `Authorization` header, so a capability token never has to be a JSON argument the model can see. |
| `RequireAPIKey(key, next)` | `http.Handler` gate for the MCP endpoint: 401 with `WWW-Authenticate: Bearer` unless `Authorization: Bearer <key>` matches, compared in constant time whatever the length. An empty key is `ErrEmptyAPIKey`. |
| `RecoverWith(cfg)` | Same as `RecoverMiddleware` but logs through `cfg.Logger` (`*slog.Logger`, default `slog.Default()`) with the panic value and `debug.Stack()`. |
| `Callers[V]` / `NewCallers[V]()` | Concurrency-safe per-caller state keyed by the verified `TokenInfo.UserID`; `Get(ctx)`, `Set(ctx, v)` and `Delete(ctx)`. A ctx with no verified caller shares one key. |

## Usage

```go
server := mcp.NewServer(&mcp.Implementation{Name: "my-mcp", Version: "1.0.0"}, nil)
server.AddReceivingMiddleware(mcpkit.RecoverMiddleware)

verifier := mcpkit.BackendVerifier(func(ctx context.Context, token string) (string, error) {
    user, err := backend.Me(ctx, token)
    return user.ID, err
}, "backend_token")
protected := auth.RequireBearerToken(verifier, nil)(mcpHandler)

// In a tool handler: call the backend as the caller, and keep per-caller state.
token := mcpkit.CallerToken(ctx, "backend_token", cfg.LocalToken)
activeProfile := mcpkit.NewCallers[string]() // shared; call Get/Set(ctx) per request
```

## Stability

This module is `v0.x`. It is extracted from a single consumer, so the API is expected to move until a
second MCP server adopts it.

## Not included

`JSONResult` (the go-sdk fills tool `Content` from the output value when a handler returns a nil
result) and pointer helpers (Go 1.26 `new(expr)`).
