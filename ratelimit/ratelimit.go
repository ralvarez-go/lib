// Package ratelimit throttles how often a key (user, IP, API key) may act
// within a time window. It provides the Limiter port and the Config/Result
// types shared by all adapters. The domain has no external dependencies —
// only adapters may import third-party libs.
package ratelimit

import (
	"errors"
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
	// Allowed reports whether the call consumed a token and should proceed.
	Allowed bool
}
