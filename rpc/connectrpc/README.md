# connectrpckit

ConnectRPC servers and clients with house defaults — the Connect counterpart of
[grpckit](https://github.com/ralvarezdev/grpckit) and ginkit.

One `http.Handler` serves the **Connect**, **gRPC** and **gRPC-Web** protocols
from the same generated service, with:

- panic recovery that never leaks the panic value (CodeInternal only);
- one structured slog line per call (procedure, code, duration, peer);
- request-id propagation on the `X-Request-Id` header;
- optional protobuf validation at the boundary;
- one central mapping from `corekit.Kind` to `connect.Code`, with
  `google.rpc.ErrorInfo` / `BadRequest` details;
- the standard `grpc.health.v1.Health` service and gRPC reflection on a mux.

## Install

```sh
go get github.com/ralvarezdev/connectrpckit
```

## Server

```go
server := connectrpckit.NewServer(connectrpckit.ServerConfig{
    Logger:     logger,
    RequestID:  true,
    MapError:   connectrpckit.KindErrorMapper(logger),
    Validate:   func(m proto.Message) error { return validator.Validate(m) },
})

health := connectrpckit.NewHealthHandle("ralvarezdev.identity.v1.PoolService")

mux := server.NewServeMux(
    func(opts ...connect.HandlerOption) (string, http.Handler) {
        return identityv1connect.NewPoolServiceHandler(pools, opts...)
    },
    health.Register,
)
// mux is an http.Handler: run it with net/http or svckit.
```

The interceptor order is, outermost first: recovery, logging, request id,
`ServerConfig.Interceptors`, validation, `MapError`.

## Client

```go
client := connectrpckit.NewClient[GetPoolRequest, GetPoolResponse](
    "https://identity.internal"+identityv1connect.PoolServiceGetPoolProcedure,
    connectrpckit.ClientConfig{
        Bearer:    func(ctx context.Context) string { return tokenFrom(ctx) },
        RequestID: true,
        Timeout:   5 * time.Second,
    },
)
resp, err := client.CallUnary(ctx, connect.NewRequest(&GetPoolRequest{Id: id}))
```

`NewClient` takes the **full procedure URL** (base URL + procedure), the same
value a generated client passes to `connect.NewClient`.

## Testing

See `connectrpckit_test.go` for recovery, request-id round trips, health and the
`Kind` → `connect.Code` mapping. `go test ./...`.

See [AGENTS.md](AGENTS.md) for conventions. Protocol design follows the
`connectrpc-architect` and `protobuf-architect` skills.

## Calling another service as a service account

`ClientCredentialsSource` fetches an OAuth2 `client_credentials` token and caches
it until 30 seconds before it expires; its `Bearer` method plugs straight into
`ClientConfig.Bearer`:

```go
source, err := connectrpckit.NewClientCredentialsSource(connectrpckit.ClientCredentialsConfig{
    TokenURL:     "http://identity-service:8080/oauth/token",
    ClientID:     clientID,
    ClientSecret: clientSecret,
})
client := notifierv1connect.NewNotificationServiceClient(http.DefaultClient, baseURL,
    connectrpckit.ClientConfig{RequestID: true, Bearer: source.Bearer}.ClientOptions()...)
```

A failed token request adds no header, so the call is answered `Unauthenticated`;
`source.Token(ctx)` returns the cause. Response bodies are never echoed in errors.
