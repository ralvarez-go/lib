# lifecycle

Run Go servers and long-lived services correctly. A listen or bind failure
fails the process instead of being logged while it idles, shutdown is graceful
and uniform for `net/http` and gRPC, sibling services stop together when one
fails, and the exit code says why the process ended. Standard library only:
gRPC is supported through a three-method interface that `*grpc.Server`
satisfies, so lifecycle never imports grpc.

## The bug this fixes

The idle-forever pattern: the listener fails (port already in use), the error
is only logged, and `<-ctx.Done()` blocks until a signal. The process stays up
serving nothing, the orchestrator sees a healthy container, and the exit code
is 0 or 130 instead of a failure.

```go
// Before: a bind failure is logged, then the process idles forever.
srv := &http.Server{Addr: addr, Handler: h}
go func() {
    if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
        slog.Error("listen", "err", err)
    }
}()
<-ctx.Done()
shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
_ = srv.Shutdown(shutdownCtx)
```

```go
// After: the bind is synchronous, so the error comes back immediately and
// main exits non-zero; on a signal the shutdown is graceful.
srv := &http.Server{Addr: addr, Handler: h}
if err := lifecycle.Serve(ctx, srv, lifecycle.Config{Name: "api", Timeouts: lifecycle.DefaultTimeouts()}); err != nil {
    return err
}
```

---

## Usage

A whole `main`, with several services, signal handling and exit codes:

```go
func main() {
    ctx, stop := lifecycle.NotifyContext(context.Background()) // SIGINT, SIGTERM
    defer stop()

    err := run(ctx)
    if err != nil && !errors.Is(err, lifecycle.ErrInterrupted) {
        fmt.Fprintln(os.Stderr, err)
    }
    os.Exit(lifecycle.ExitCode(err)) // 0 clean, 1 failure, 130 after a signal
}

func run(ctx context.Context) error {
    g := lifecycle.NewGroup(ctx)
    g.Go("api", func(ctx context.Context) error {
        return lifecycle.Serve(ctx, apiServer, lifecycle.Config{Name: "api"})
    })
    g.Go("grpc", func(ctx context.Context) error {
        return lifecycle.ServeGRPC(ctx, grpcServer, ":9090", lifecycle.Config{Name: "grpc"})
    })
    return g.Wait() // "service grpc: listen on :9090: ... address already in use"
}
```

If `grpc` cannot bind, the shared context is cancelled, `api` shuts down
gracefully, and `Wait` returns an error naming `grpc`.

With a single server, fold the signal into the result yourself:

```go
err := lifecycle.Serve(ctx, srv, lifecycle.Config{})
return lifecycle.Finish(ctx, err) // nil -> ErrInterrupted after a caught signal
```

---

## API

```go
type Config struct {
    Logger          *slog.Logger    // nil: slog.Default()
    OnListening     func(net.Addr)  // called with the bound address before serving
    Name            string          // log label
    ShutdownTimeout time.Duration   // zero: 10s
    TLS             bool            // ServeTLS with srv.TLSConfig
}

func Serve(ctx context.Context, srv *http.Server, cfg Config) error
func ServeListener(ctx context.Context, srv *http.Server, ln net.Listener, cfg Config) error

type GRPCServer interface { Serve(net.Listener) error; GracefulStop(); Stop() }
func ServeGRPC(ctx context.Context, s GRPCServer, addr string, cfg Config) error
func ServeGRPCListener(ctx context.Context, s GRPCServer, ln net.Listener, cfg Config) error

func NewGroup(parent context.Context) *Group
func (g *Group) Go(name string, fn func(ctx context.Context) error)
func (g *Group) Wait() error
func (g *Group) Context() context.Context
type ServiceError struct{ Name string; Err error }

func NotifyContext(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc)
var ErrInterrupted error
func Finish(ctx context.Context, err error) error
func ExitCode(err error) int // ExitOK 0, ExitFailure 1, ExitInterrupted 130
```

Semantics:

- The bind happens first and synchronously; `OnListening` runs only after it
  succeeded. Tests pass `:0` and read the port from `OnListening`, or use
  `ServeListener` with their own listener.
- On cancellation `Serve` calls `srv.Shutdown` within `ShutdownTimeout` (waiting
  for in-flight requests), then `srv.Close` when it elapses and returns an
  error wrapping `context.DeadlineExceeded`. `http.ErrServerClosed` is never an
  error. gRPC follows the same rule with `GracefulStop` then `Stop`.
- A context that is already cancelled returns nil without binding.
- `Group` cancels the shared context on the first failure. A service that
  returns nil, or only `context.Canceled` because the group was cancelled, is
  not a failure. All failures are joined, first one first.
- `ExitCode` keeps the semantics of finance's `cmd/api`: 130 for a clean
  signal-driven shutdown (`ErrInterrupted`), 1 for any failure, 0 otherwise.

---

## Not included yet

Deliberately left out:

- Readiness and health endpoints, and a pre-stop drain delay for load balancers.
- Restart or backoff supervision of failing services.
- A `Stop` hook ordering (start and stop dependencies between services).
- Unix-socket and systemd socket-activation helpers.
- A sub-package with a real `grpc-go` integration test (kept out of the
  stdlib-only core).

---

## Development

```sh
task test    # go test -race -count=1 ./...
task lint    # golangci-lint run
task check   # fmt, align, lint, scan
```

## Related repositories

- [`rest`](https://github.com/ralvarezdev/rest) — companion Go kit.

## License

MIT. See [LICENSE](LICENSE).
