package ratelimit

import "context"

// Limiter is the port every adapter implements: a token-bucket rate limiter
// keyed on an arbitrary string. Callers own what the key represents (a user
// ID, an IP, an API key) — the port itself is identity-agnostic, the same
// way it stays framework-agnostic (no adapter knows what Gin or net/http
// is).
type Limiter interface {
	// Allow spends one token from key's bucket, refilling it first per
	// Config.Rate. Returns Result.Allowed == false without error when key
	// is over its limit — that is an expected outcome, not a failure. A
	// non-nil error means the limiter itself could not evaluate the
	// request (e.g. the backing store is unreachable).
	Allow(ctx context.Context, key string) (Result, error)
}
