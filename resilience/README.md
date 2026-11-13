# resilience

Retry with backoff, a stateful backoff and a restart supervisor for Go
services, using only the standard library. Import just the subpackage you need; the root package exports nothing.

---

## Packages

- **`backoff`** — `Strategy` (`Next(attempt)`), `Exponential` (initial, max, factor, jitter; saturates instead of overflowing), `Linear` (initial, step, max, jitter), `Constant`, jitter modes `JitterNone` / `JitterFull` / `JitterEqual` with an injectable `Rand`, and the stateful `Backoff` (`Next`, `Reset`, `Attempts`)
- **`retry`** — `Do[T]` and `DoErr`: retry with a `Policy`; `Permanent` stops early, `After` honors a server `Retry-After`; failures come back as a typed `*retry.Error`
- **`supervise`** — `Run`: restart a function on error or panic with a backoff that resets after a healthy run and a restart budget; `Group`: supervise several at once

---

## retry

```go
policy := retry.Policy{
    MaxAttempts: 5, // zero = 3, negative = unlimited until ctx ends
    Backoff: backoff.Exponential{
        Initial: 100 * time.Millisecond, Max: 5 * time.Second, Jitter: backoff.JitterEqual,
    },
    Retryable:         isTransient,           // nil = everything but context.Canceled
    PerAttemptTimeout: 2 * time.Second,
    OnRetry: func(attempt int, err error, delay time.Duration) { log.Printf("attempt %d: %v", attempt, err) },
}

v, err := retry.Do(ctx, policy, func(ctx context.Context, attempt int) (Result, error) {
    res, err := call(ctx)
    var tooMany *TooManyRequests
    switch {
    case errors.As(err, &tooMany):
        return res, retry.After(err, tooMany.RetryAfter) // wait at least this long
    case isBadRequest(err):
        return res, retry.Permanent(err) // never retry
    }
    return res, err
})

var re *retry.Error
if errors.As(err, &re) {
    log.Printf("gave up after %d attempts: %v", re.Attempts, re.Unwrap())
}
```

`*retry.Error` unwraps to the last error, so `errors.Is` / `errors.As` see
through it. When the context ends between attempts the context error is joined
in, so `errors.Is(err, context.Canceled)` holds too. If the context is done
before the first call, its error is returned unwrapped.

## backoff

```go
b := backoff.New(backoff.Exponential{Initial: time.Second, Max: time.Minute})
for {
    if err := connect(ctx); err == nil {
        b.Reset()
        serve(ctx)
        continue
    }
    time.Sleep(b.Next()) // 1s, 2s, 4s ... 1m
}
```

## supervise

```go
err := supervise.Run(ctx, "consumer", consume, supervise.Config{
    Backoff:      backoff.Exponential{Initial: time.Second, Max: time.Minute, Jitter: backoff.JitterEqual},
    HealthyAfter: time.Minute,      // a run this long resets the backoff
    MaxRestarts:  5,                // more than 5 restarts ...
    RestartWindow: 10 * time.Minute, // ... within 10 minutes: give up
})
// nil on ctx cancellation or a clean exit; errors.Is(err, supervise.ErrRestartBudget) when it gave up

g, ctx := supervise.NewGroup(ctx, cfg)
g.Go("consumer", consume)
g.Go("publisher", publish)
err = g.Wait() // first give-up error; it also cancels the siblings
```

A panic is recovered, logged through `slog` with its stack and treated as a
failure (`*supervise.PanicError`). `RestartOnExit` restarts after a clean
return too.

---

## Testing

`retry.Policy.Sleep`, `supervise.Config.Sleep` / `Now` and the `Rand` fields on
the backoff strategies are injectable, so tests run without waiting.

## Not included yet

Deliberately left out:

- Circuit breaker, rate limiter (see [`ratelimit`](https://github.com/ralvarezdev/ratelimit)) and bulkhead.
- Metrics hooks (Prometheus/OpenTelemetry); use `OnRetry` / `OnRestart` for now.
- Hedged requests and retry budgets shared across calls.
- A [`restkit`](https://github.com/ralvarezdev/restkit) adapter that feeds HTTP `Retry-After` into `retry.After`.
- Supervising processes or child trees; `supervise` only restarts functions.

---

## License

MIT. See [LICENSE](LICENSE).
