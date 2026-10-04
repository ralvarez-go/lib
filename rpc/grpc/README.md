# grpckit

Builds gRPC servers and clients with house defaults: panic recovery that never
leaks the panic value, structured request logs without payloads or metadata,
optional protobuf validation, optional reflection, and a client that refuses
to dial without an explicit transport choice. The gRPC counterpart of
[ginkit](https://github.com/ralvarezdev/ginkit); the resulting `*grpc.Server`
is run by [svckit](https://github.com/ralvarezdev/svckit) through its
`GRPCServer` interface.

## Why

Two projects (uns-platform and vtitan) each hand-roll the same recovery,
logging and validation interceptors, the same chain wiring, the same
`reflection.Register` toggle and the same insecure client dial. grpckit owns
that overlap once. Everything only one project has is in the Roadmap.

## Evidence

| What | uns-platform | vtitan |
|---|---|---|
| `grpc.NewServer` + `ChainUnary/StreamInterceptor` | `internal/unsgrpc/grpcserver/server.go:97-115` | `other/apps/backend/cmd/server/main.go:94-105` |
| Unary recovery (panic to `Internal`, generic message) | `internal/unsgrpc/grpcserver/interceptors.go:55` | `other/apps/backend/cmd/server/main.go:204` |
| Stream recovery | `internal/unsgrpc/grpcserver/interceptors.go:69` | `other/apps/backend/cmd/server/main.go:166` |
| Unary logging (method, code, duration) | `internal/unsgrpc/grpcserver/interceptors.go:154` | `other/apps/backend/cmd/server/main.go:229` |
| Stream logging | not present | `other/apps/backend/cmd/server/main.go:242` |
| protovalidate unary interceptor (`InvalidArgument`) | `internal/unsgrpc/grpcserver/interceptors.go:111` | `other/apps/backend/cmd/server/main.go:217` |
| protovalidate stream wrapper (`RecvMsg`) | `internal/unsgrpc/grpcserver/interceptors.go:128` | `other/apps/backend/cmd/server/main.go:180-197` |
| Reflection behind a dev/debug flag | `internal/unsgrpc/grpcserver/server.go:117-119` | `other/apps/backend/cmd/server/main.go:108-110` |
| Lazy `grpc.NewClient` with `insecure.NewCredentials()` | `cmd/harness/main.go:342` | `src/go/internal/statemachine/robotcmd/client.go:54`, `other/apps/auto-annotator/api/domain/compute/grpc/client.go:64` |

Seen in only one project, so not in the API: bearer `authorization`
extraction (uns `auth.go:35-75`), error to status mapping table (uns
`interceptors.go:172-222`), metrics interceptors (uns `interceptors.go:93-108`),
per-call outgoing bearer metadata (uns `cmd/harness/main.go:350`).
Neither project sets keepalive, message-size limits, request ids, a health
service, retries, rate limits or OpenTelemetry.

## Usage

```go
srv := grpckit.NewServer(grpckit.ServerConfig{
    Logger:   logger,
    Validate: func(m proto.Message) error { return validator.Validate(m) },
    UnaryInterceptors: []grpc.UnaryServerInterceptor{authUnary, metricsUnary},
    EnableReflection:  cfg.Dev,
})
pb.RegisterThingServer(srv, handler)

// svckit runs it; *grpc.Server satisfies svckit.GRPCServer.
err := svckit.ServeGRPC(ctx, srv, ":50051", svckit.Config{})

conn, err := grpckit.NewClient("dns:///thing:50051", grpckit.ClientConfig{TLS: tlsCfg})
conn, err = grpckit.NewClient("127.0.0.1:50051", grpckit.ClientConfig{Insecure: true})
```

Chain order, outermost first: recovery, logging, `UnaryInterceptors` /
`StreamInterceptors`, validation, then any `grpc.ChainUnaryInterceptor`
options passed to `NewServer`. Recovery is outermost so it also catches panics
from the interceptors below it.

Interceptors are also exported for hand-built servers: `RecoveryUnary`,
`RecoveryStream`, `LoggingUnary`, `LoggingStream`, `ValidateUnary`,
`ValidateStream`. Recovery answers `codes.Internal` with the constant
`InternalMessage` and logs the panic and stack server side. Logging emits
`method`, `kind`, `code`, `duration_ms`, `peer` (Warn when the call failed) and
never payloads, error text or metadata. `Validator` is a plain
`func(proto.Message) error`, so grpckit does not depend on protovalidate.

`NewClient` is lazy like `grpc.NewClient` and fails closed: set `TLS`, or set
`Insecure` for a loopback or unix target. Plaintext to anything else needs
`AllowInsecureRemote` as well.

## Verified with svckit

`svckit_interface_test.go` asserts `(*grpc.Server)` satisfies a local copy of
svckit's `GRPCServer` (`Serve(net.Listener) error`, `GracefulStop()`,
`Stop()`) and runs a grpckit server end to end behind it, including graceful
and forced shutdown. svckit has no published tag yet, so the interface is
copied rather than imported.

## Health, bearer and error mapping

`BearerUnary(verify)` / `BearerStream(verify)` require an
`authorization: Bearer <token>` metadata entry, run `verify` on it and call the
handler with the context `verify` returned; `ClientConfig.Bearer` attaches the
token to outgoing calls. `ServerConfig.MapError` (or the standalone
`MapErrorsUnary` / `MapErrorsStream`) turns a handler's domain error into the
status the client sees, innermost, and `StatusError` is its client companion.
`RegisterHealth(srv)` registers the standard health service and returns a handle
whose `SetServingStatus` flips it for readiness and drain. `ServerConfig.RequestID`
and `ClientConfig.RequestID` add an `x-request-id` to every call (server-side read
via `RequestIDFromContext`, client-side set via `WithRequestID`); `MaxRecvMsgSize`
and `MaxSendMsgSize` on either config raise the message-size limit for large
payloads.

## Client timeout and retry

`ClientConfig.Timeout` (or `TimeoutClientUnary`) gives every unary call that has
no deadline one; a caller's own deadline always wins. It wraps the whole call,
retries included.

`grpcretry.UnaryClient` retries unary calls with the `resilience` retry policy.
It retries only methods you mark idempotent (`Config.Idempotent`; nil retries
nothing, because a retry can repeat a write the server already applied) and only
the status codes in `Config.Codes` (default `Unavailable`). The error it
returns is the server's own status, not a `*retry.Error`. Pass it through
`ClientConfig.DialOptions` with `grpc.WithChainUnaryInterceptor`.

## Roadmap

Deliberately not included until a second consumer needs it:
- Rate-limit unary interceptor over a tiny `Allow(ctx, key)` interface, once ratelimit has a second consumer.
- Metrics interceptors (uns only); `otel` subpackage if both adopt otelgrpc.

## Development

```
task test     # go test -race -count=1 ./...
task lint
```
