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

// PolicyProvider is an optional capability of a Limiter: it names the policy
// the limiter enforces, so a caller can read its window without knowing the
// adapter. A wrapper uses it to keep the wrapped limiter's policy, and a
// caller to fill a quota header; assert for it:
//
//	if p, ok := l.(ratelimit.PolicyProvider); ok { ... }
type PolicyProvider interface {
	// Policy returns the quota and window the limiter enforces.
	Policy() Policy
}

// Refunder is an optional capability of a Limiter: giving back a token that
// Allow spent. A caller uses it when the request turned out to cost nothing
// (a 304 Not Modified to a conditional GET, say), so the cheap request does
// not eat into the budget meant for expensive ones.
//
// It is a separate interface so Limiter stays unchanged; assert for it:
//
//	if r, ok := l.(ratelimit.Refunder); ok { ... }
type Refunder interface {
	// Refund returns one token to key's bucket, never raising it above
	// Config.Burst. A key with no bucket (never seen, or already expired
	// and therefore full) is a no-op. Best effort: an error means the token
	// was not returned, and the caller should log it, not fail the request.
	Refund(ctx context.Context, key string) error
}
