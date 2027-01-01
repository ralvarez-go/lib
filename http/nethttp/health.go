package nethttp

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"
)

// defaultReadinessTimeout bounds each readiness check.
const defaultReadinessTimeout = 5 * time.Second

// Check reports whether a dependency is ready. A non-nil error marks the
// service not ready and its message is reported to the probe.
type Check func(ctx context.Context) error

// readinessBody is the JSON body a readiness probe writes.
type readinessBody struct {
	Failed map[string]string `json:"failed,omitempty"`
	Status string            `json:"status"`
}

// Health returns a liveness handler: the process is up, so it always answers
// 200 with "ok" and performs no checks. Use Readiness for dependency checks.
func Health() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(headerContentType, "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

// Readiness returns a readiness handler: it runs every check and answers 200
// when all pass, or 503 with the failures. Checks run in name order, each with
// its own defaultReadinessTimeout context, so one hung dependency cannot block
// the probe forever.
func Readiness(checks map[string]Check) http.Handler {
	return ReadinessWithTimeout(defaultReadinessTimeout, checks)
}

// ReadinessWithTimeout is Readiness with an explicit per-check timeout. A
// timeout <= 0 runs the checks under the request context alone.
func ReadinessWithTimeout(timeout time.Duration, checks map[string]Check) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failed := runChecks(r.Context(), timeout, checks)

		status := http.StatusOK
		body := readinessBody{Status: "ok"}
		if len(failed) > 0 {
			status = http.StatusServiceUnavailable
			body = readinessBody{Status: "unavailable", Failed: failed}
		}

		w.Header().Set(headerContentType, "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
}

// runChecks runs the named checks in name order, returning the failures keyed
// by check name. Deterministic order keeps the failure body stable.
func runChecks(ctx context.Context, timeout time.Duration, checks map[string]Check) map[string]string {
	names := make([]string, 0, len(checks))
	for name := range checks {
		names = append(names, name)
	}
	slices.Sort(names)

	var failed map[string]string
	for _, name := range names {
		checkCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			checkCtx, cancel = context.WithTimeout(ctx, timeout)
		}
		err := checks[name](checkCtx)
		if cancel != nil {
			cancel()
		}
		if err == nil {
			continue
		}
		if failed == nil {
			failed = map[string]string{}
		}
		failed[name] = err.Error()
	}

	return failed
}
