# grpckit

Builds gRPC servers and clients with house defaults: panic recovery that never leaks the panic value, structured request logs without payloads or metadata, optional protobuf validation, optional reflection, and a client that refuses to dial without an explicit transport choice. The gRPC counterpart of [ginkit](https://github.com/ralvarezdev/ginkit); the resulting `*grpc.Server` is run by [svckit](https://github.com/ralvarezdev/svckit) through its `GRPCServer` interface.

It exists because two projects (uns-platform and vtitan) each hand-rolled the same recovery, logging and validation interceptors, chain wiring, `reflection.Register` toggle and insecure client dial. grpckit owns that overlap once.

---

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

Chain order, outermost first: recovery, logging, `UnaryInterceptors` / `StreamInterceptors`, validation, then any `grpc.ChainUnaryInterceptor` options passed to `NewServer`. Recovery is outermost so it also catches panics from the interceptors below it.

## Features

- **Interceptors** — also exported for hand-built servers: `RecoveryUnary`, `RecoveryStream`, `LoggingUnary`, `LoggingStream`, `ValidateUnary`, `ValidateStream`. Recovery answers `codes.Internal` with the constant `InternalMessage` and logs the panic and stack server side. Logging emits `method`, `kind`, `code`, `duration_ms`, `peer` (Warn when the call failed) and never payloads, error text or metadata. `Validator` is a plain `func(proto.Message) error`, so grpckit does not depend on protovalidate.
- **Client** — `NewClient` is lazy like `grpc.NewClient` and fails closed: set `TLS`, or set `Insecure` for a loopback or unix target. Plaintext to anything else needs `AllowInsecureRemote` as well.
- **Bearer** — `BearerUnary(verify)` / `BearerStream(verify)` require an `authorization: Bearer <token>` metadata entry, run `verify` on it and call the handler with the context `verify` returned; `ClientConfig.Bearer` attaches the token to outgoing calls.
- **Error mapping** — `ServerConfig.MapError` (or the standalone `MapErrorsUnary` / `MapErrorsStream`) turns a handler's domain error into the status the client sees, innermost; `StatusError` is its client companion.
- **Health** — `RegisterHealth(srv)` registers the standard health service and returns a handle whose `SetServingStatus` flips it for readiness and drain.
- **Request ids** — `ServerConfig.RequestID` and `ClientConfig.RequestID` add an `x-request-id` to every call (server side read via `RequestIDFromContext`, client side set via `WithRequestID`).
- **Message size** — `MaxRecvMsgSize` and `MaxSendMsgSize` on either config raise the limit for large payloads.
- **Timeout** — `ClientConfig.Timeout` (or `TimeoutClientUnary`) gives every unary call that has no deadline one; a caller's own deadline always wins. It wraps the whole call, retries included.
- **Retry** — `grpcretry.UnaryClient` retries unary calls with the `resilience` retry policy. It retries only methods you mark idempotent (`Config.Idempotent`; nil retries nothing, because a retry can repeat a write the server already applied) and only the status codes in `Config.Codes` (default `Unavailable`). The error it returns is the server's own status, not a `*retry.Error`. Pass it through `ClientConfig.DialOptions` with `grpc.WithChainUnaryInterceptor`.

## Verified with svckit

`svckit_interface_test.go` asserts `(*grpc.Server)` satisfies a local copy of svckit's `GRPCServer` (`Serve(net.Listener) error`, `GracefulStop()`, `Stop()`) and runs a grpckit server end to end behind it, including graceful and forced shutdown. svckit has no published tag yet, so the interface is copied rather than imported.

## Roadmap

Deliberately not included until a second consumer needs it:

- Rate-limit unary interceptor over a tiny `Allow(ctx, key)` interface, once ratelimit has a second consumer.
- Metrics interceptors (only uns-platform has them); an `otel` subpackage if both adopt otelgrpc.

## Development

```bash
task test     # go test -race -count=1 ./...
task lint
```

## Related repositories

- [`restkit`](https://github.com/ralvarezdev/restkit) — companion Go kit.

## License

MIT.
