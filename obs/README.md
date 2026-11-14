# obs

Structured logging, log-level parsing and OpenTelemetry tracer setup for the
house services. Generic by design: no tenant, asset or other domain term.

## API

```go
// go.ralva.dev/lib/obs
func NewLogger(w io.Writer, opts *slog.HandlerOptions) *slog.Logger
func ParseLevel(value string) slog.Level
func InitTracer(ctx context.Context, serviceName, endpoint string) (trace.Tracer, func(context.Context) error, error)
```

- `NewLogger` is a JSON `slog` logger that redacts known-sensitive attribute
  keys (`token`, `password`, `api_key`, `private_key`, …) by key name. It runs
  any caller-supplied `ReplaceAttr` first.
- `ParseLevel` ignores case and whitespace, accepts `warning` as `warn`, and
  falls back to `info`, so a typo never silences logs.
- `InitTracer` installs the W3C tracecontext propagator and the process tracer
  provider. An empty endpoint means no export. The returned shutdown must be
  deferred by `main`.

## Layout

One module, three files: `logging.go`, `level.go`, `tracing.go`. Domain meters
and spans do not belong here.
