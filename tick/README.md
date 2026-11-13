# tick

One tested periodic runner for Go background jobs (reapers, pruners, refresh
loops), replacing the hand-written `ticker; select { ctx.Done / ticker.C };
log the error` loop. Stdlib only.

---

## Semantics

- **Cadence** — Driven by a `time.Ticker` (no `time.Sleep`), so the period does not drift with the job's duration.
- **Overlap** — Never. Runs are sequential; ticks that arrive during a slow run are dropped like `time.Ticker` does (one pending tick is kept, so an overrunning job restarts immediately and the cadence re-synchronizes).
- **First run** — After one interval; immediately with `RunImmediately` (the ticker starts first, so a long first run drops ticks instead of shifting the schedule).
- **Jitter** — `Jitter` delays each run by a random duration in `[0, Jitter)` after its tick (the immediate run included). Must be smaller than the interval. Does not shift the ticker, so it never accumulates.
- **Timeout** — `Timeout` bounds each run with `context.WithTimeout`.
- **Errors** — Logged (slog, Error) and sent to `OnError`; the loop continues unless `StopOnError`.
- **Panics** — Recovered by default, logged with stack, reported as a failed run carrying a `*PanicError`. `DisableRecover` lets them propagate.
- **Stop** — Cancelling the context ends the loop after the in-flight run returns; the run's context is canceled too, so jobs should honor it. A run ended by that cancellation is not a failure (no log, no `OnError`; `OnRun` still sees it).
- **Return value** — `Every` returns `nil` on cancellation (so an errgroup does not report `context.Canceled` on a clean shutdown), a validation error before running, or with `StopOnError` the first run error wrapped with the job name.

---

## Usage

```go
// Blocking, e.g. inside an errgroup.
g.Go(func() error {
    return tick.Every(ctx, time.Minute, tick.Config{
        Name:           "worker-reaper",
        RunImmediately: true,
        Jitter:         5 * time.Second,
        Timeout:        30 * time.Second,
        Logger:         logger,
        OnRun: func(name string, d time.Duration, err error) {
            jobDuration.WithLabelValues(name).Observe(d.Seconds())
        },
    }, reaper.Reap)
})

// Background, with graceful stop.
r, err := tick.Start(ctx, time.Hour, tick.Config{Name: "prune"}, pruner.Run)
if err != nil { return err }
defer func() {
    stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    _ = r.Stop(stopCtx) // cancels, then waits for the in-flight run
}()
```

---

## API

```go
func Every(ctx context.Context, interval time.Duration, cfg Config, fn func(context.Context) error) error
func Start(ctx context.Context, interval time.Duration, cfg Config, fn func(context.Context) error) (*Runner, error)

func (r *Runner) Stop(ctx context.Context) error // cancel + wait for the in-flight run
func (r *Runner) Done() <-chan struct{}
func (r *Runner) Err() error

type Config struct {
    Logger         *slog.Logger // nil = slog.Default()
    Clock          Clock        // nil = SystemClock
    Rand           func() float64 // jitter source in [0,1); nil = math/rand/v2
    OnError        func(name string, err error)
    OnRun          func(name string, d time.Duration, err error)
    Name           string // default "tick"
    Jitter         time.Duration
    Timeout        time.Duration
    RunImmediately bool
    StopOnError    bool
    DisableRecover bool
}
func (c Config) Validate(interval time.Duration) error

type PanicError struct{ Value any; Stack []byte }
type Clock interface{ Now() time.Time; NewTicker(time.Duration) Ticker; NewTimer(time.Duration) Timer }
type SystemClock struct{}
var ErrInvalidInterval, ErrInvalidConfig, ErrNilFunc error
```

A zero interval or negative `Jitter`/`Timeout` is rejected with
`ErrInvalidInterval` / `ErrInvalidConfig` before anything runs. `Clock` exists
so tests can fire ticks and timers deterministically.

---

## Not included yet

Deliberately left out of the first version:

- Cron-style schedules, backoff after failures and per-error retry.
- Metrics adapters (use `OnRun` / `OnError`; a Prometheus subpackage can follow
  once a second consumer needs it).
- Overlapping or concurrent runs (this is a sequential runner by design).
- A `fakeclock` package: the `Clock` interface is small enough to fake in the
  consumer's tests.

---

## Development

```sh
task test     # go test -race -count=1 ./...
task lint
```

## License

MIT. See [LICENSE](LICENSE).
