// Package ratelimit throttles how often a key (user, IP, API key) may act
// within a time window. It provides the Limiter port and the Config/Result
// types shared by all adapters. The domain has no external dependencies —
// only adapters may import third-party libs.
package ratelimit

import (
	"errors"
	"math"
	"time"
)

// Config configures a token-bucket rate limiter. Rate is the steady-state
// throughput; Burst is the largest spike a key may spend in one instant.
//
// A key starts with a full bucket of Burst tokens. Each Allow call spends
// one token; tokens refill continuously at Rate tokens/second, capped at
// Burst. This absorbs short bursts without letting sustained traffic exceed
// Rate — unlike a fixed window, which lets a key spend 2x its budget by
// timing requests around the window boundary.
type Config struct {
	Rate  float64
	Burst int
}

var (
	// ErrInvalidRate is returned when Config.Rate is not positive.
	ErrInvalidRate = errors.New("ratelimit: rate must be positive")
	// ErrInvalidBurst is returned when Config.Burst is not positive.
	ErrInvalidBurst = errors.New("ratelimit: burst must be positive")
)

// Validate checks that c has the minimum fields required to construct a
// Limiter.
func (c Config) Validate() error {
	var errs []error
	if c.Rate <= 0 {
		errs = append(errs, ErrInvalidRate)
	}
	if c.Burst <= 0 {
		errs = append(errs, ErrInvalidBurst)
	}
	return errors.Join(errs...)
}

// Result is the outcome of a Limiter.Allow call.
type Result struct {
	// RetryAfter is how long the caller should wait before the key is
	// likely to have enough tokens to be allowed again. Zero when Allowed
	// is true.
	RetryAfter time.Duration
	// Remaining is the number of tokens left in the bucket after this
	// call, rounded down. Never negative.
	Remaining int
	// Limit is the bucket capacity (Config.Burst) the decision was made
	// against. Zero means unknown.
	Limit int
	// Reset is how long until the key's bucket or quota is fully
	// replenished, measured after this call. Zero means unknown (or
	// already full).
	Reset time.Duration
	// Allowed reports whether the call consumed a token and should proceed.
	Allowed bool
	// Degraded is true when the limiter failed and a FailOpen wrapper allowed
	// the call without a decision: no token was spent, and every other field is
	// zero. A caller should not refund, or report quota headers, for it.
	Degraded bool
}

// Policy describes a limiter's quota: at most Quota requests may be spent
// in one burst, and a spent bucket fully refills within Window.
type Policy struct {
	// Quota is the bucket capacity (Config.Burst).
	Quota int
	// Window is the time to refill an empty bucket (Burst / Rate).
	Window time.Duration
}

// Policy returns the quota and window implied by c.
func (c Config) Policy() Policy {
	var w time.Duration
	if c.Rate > 0 {
		w = time.Duration(math.Round(float64(c.Burst) / c.Rate * float64(time.Second)))
	}
	return Policy{Quota: c.Burst, Window: w}
}

// PerWindow returns the Config for "at most n requests per window", the way a
// quota is usually said ("3 reset mails per hour"): Burst is n and Rate is
// n/window, so n requests may be spent at once and the bucket refills one token
// every window/n. It is a token bucket, not a sliding window: a key that has
// spent its n requests gets one back every window/n, not all n at the end of
// the window. A non-positive n or window gives a Config that Validate rejects.
func PerWindow(n int, window time.Duration) Config {
	if n <= 0 || window <= 0 {
		return Config{Rate: 0, Burst: n}
	}

	return Config{Rate: float64(n) / window.Seconds(), Burst: n}
}
