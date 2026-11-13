// Package backoff provides delay strategies for retry loops and restart
// supervisors, plus a small stateful wrapper.
//
// A [Strategy] is a pure function from an attempt number to a delay, so it is
// safe to share between goroutines. [Backoff] adds the attempt counter that
// long-running loops need (Next / Reset).
package backoff

import (
	"math"
	"math/rand/v2"
	"sync"
	"time"
)

const (
	// DefaultInitial is the first delay of an [Exponential] whose Initial is
	// not positive.
	DefaultInitial = 100 * time.Millisecond

	// DefaultMax is the delay cap used by [Default].
	DefaultMax = 30 * time.Second

	// DefaultFactor is the growth factor of an [Exponential] whose Factor is
	// below 1.
	DefaultFactor = 2.0

	maxDuration = time.Duration(math.MaxInt64)

	// DefaultStep divides a [Linear]'s Initial when it is given no Step of its
	// own, which is what makes that struct's zero value usable.
	DefaultStep = 3
)

const (
	// JitterNone returns d unchanged. It is the zero value.
	JitterNone Jitter = iota

	// JitterFull returns a random delay in [0, d).
	JitterFull

	// JitterEqual returns d/2 plus a random delay in [0, d/2).
	JitterEqual
)

// Jitter selects how randomness is applied to a computed delay d.
type Jitter uint8

// Strategy computes the delay to wait after a failed attempt.
//
// attempt is 1-based: Next(1) is the delay after the first failure. Values
// below 1 are treated as 1. Implementations must be safe for concurrent use
// and must never return a negative duration.
type Strategy interface {
	Next(attempt int) time.Duration
}

// Exponential grows the delay by Factor on every attempt: Initial,
// Initial*Factor, Initial*Factor^2, ... capped at Max, then jittered.
//
// The zero value is usable: Initial defaults to [DefaultInitial], Factor to
// [DefaultFactor], Max to "no cap" (the result saturates at the largest
// time.Duration instead of overflowing), and Jitter to [JitterNone].
type Exponential struct {
	// Rand returns a uniform value in [0, 1). Nil uses math/rand/v2. Inject a
	// fixed function in tests to make jittered delays deterministic.
	Rand func() float64

	// Initial is the delay after the first failure.
	Initial time.Duration

	// Max caps the delay before jitter. Zero or negative means no cap.
	Max time.Duration

	// Factor is the per-attempt growth. Values below 1 (including zero)
	// select [DefaultFactor].
	Factor float64

	// Jitter is the randomization mode.
	Jitter Jitter
}

// Constant waits the same Delay after every attempt, optionally jittered.
type Constant struct {
	// Rand returns a uniform value in [0, 1). Nil uses math/rand/v2.
	Rand func() float64

	// Delay is the wait after every failure. Negative values are treated as
	// zero.
	Delay time.Duration

	// Jitter is the randomization mode.
	Jitter Jitter
}

// Linear grows the delay by a fixed Step on every attempt: Initial,
// Initial+Step, Initial+2*Step, ... capped at Max, then jittered.
//
// It suits contention that needs spreading but not compounding — CAS retry
// loops on a hot key, where an exponential curve would back off far harder than
// the collision window warrants.
//
// The zero value is usable: Initial defaults to [DefaultInitial], Step to
// [DefaultStep] (a third of Initial, or DefaultInitial when Initial is unset),
// Max to "no cap" (the result saturates at the largest time.Duration instead of
// overflowing), and Jitter to [JitterNone].
type Linear struct {
	// Rand returns a uniform value in [0, 1). Nil uses math/rand/v2. Inject a
	// fixed function in tests to make jittered delays deterministic.
	Rand func() float64

	// Initial is the delay after the first failure.
	Initial time.Duration

	// Max caps the delay before jitter. Zero or negative means no cap.
	Max time.Duration

	// Step is the per-attempt growth. Values at or below zero select a third
	// of Initial, which keeps the zero value usable.
	Step time.Duration

	// Jitter is the randomization mode.
	Jitter Jitter
}

// Backoff is a stateful wrapper around a [Strategy]: every Next call advances
// an attempt counter and Reset rewinds it, which is the shape reconnect and
// restart loops need. The zero value is ready to use and behaves like
// New(Default()). It is safe for concurrent use.
type Backoff struct {
	strategy Strategy
	mu       sync.Mutex
	attempts int
}

// Next implements [Strategy]: the delay before attempt+1, jittered. Negative or
// missing fields fall back to their defaults, and the result saturates at the
// largest time.Duration rather than overflowing.
func (l Linear) Next(attempt int) time.Duration {
	initial := l.Initial
	if initial <= 0 {
		initial = DefaultInitial
	}
	step := l.Step
	if step <= 0 {
		step = initial / DefaultStep
		if step <= 0 {
			step = 1
		}
	}
	if attempt < 1 {
		attempt = 1
	}

	// attempt-1 steps past the initial delay, saturating at maxDuration so a
	// large attempt cannot overflow into a negative duration.
	steps := attempt - 1
	d := initial
	if steps > 0 {
		if step > (maxDuration-d)/time.Duration(steps) {
			d = maxDuration
		} else {
			d += step * time.Duration(steps)
		}
	}
	if l.Max > 0 {
		d = min(d, l.Max)
	}

	return applyJitter(d, l.Jitter, l.Rand)
}

// New returns a Backoff driven by s. A nil s selects [Default].
func New(s Strategy) *Backoff {
	return &Backoff{strategy: s}
}

// Next implements [Strategy].
func (e Exponential) Next(attempt int) time.Duration {
	initial := e.Initial
	if initial <= 0 {
		initial = DefaultInitial
	}
	factor := e.Factor
	if factor < 1 || math.IsNaN(factor) {
		factor = DefaultFactor
	}
	ceiling := maxDuration
	if e.Max > 0 {
		ceiling = e.Max
	}
	attempt = max(attempt, 1)

	grown := float64(initial) * math.Pow(factor, float64(attempt-1))
	d := ceiling
	if !math.IsNaN(grown) && grown < float64(ceiling) {
		d = time.Duration(grown)
	}
	return applyJitter(d, e.Jitter, e.Rand)
}

// Next implements [Strategy]; the attempt number is ignored.
func (c Constant) Next(int) time.Duration {
	return applyJitter(max(c.Delay, 0), c.Jitter, c.Rand)
}

// String returns the lower-case name of the jitter mode.
func (j Jitter) String() string {
	switch j {
	case JitterNone:
		return "none"
	case JitterFull:
		return "full"
	case JitterEqual:
		return "equal"
	default:
		return "unknown"
	}
}

// Default returns the strategy used when none is configured: exponential from
// [DefaultInitial] by [DefaultFactor], capped at [DefaultMax], with equal
// jitter.
func Default() Exponential {
	return Exponential{
		Initial: DefaultInitial,
		Max:     DefaultMax,
		Factor:  DefaultFactor,
		Jitter:  JitterEqual,
	}
}

// Next returns the delay for the next attempt and advances the counter.
func (b *Backoff) Next() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.attempts < math.MaxInt {
		b.attempts++
	}
	s := b.strategy
	if s == nil {
		s = Default()
	}
	return s.Next(b.attempts)
}

// Reset rewinds the counter so the next call to Next returns the first delay.
func (b *Backoff) Reset() {
	b.mu.Lock()
	b.attempts = 0
	b.mu.Unlock()
}

// Attempts reports how many delays have been handed out since the last Reset.
func (b *Backoff) Attempts() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.attempts
}

// applyJitter randomizes d according to mode. The result is always within
// [0, d].
func applyJitter(d time.Duration, mode Jitter, rnd func() float64) time.Duration {
	if d <= 0 {
		return 0
	}
	if mode != JitterFull && mode != JitterEqual {
		return d
	}
	if rnd == nil {
		rnd = rand.Float64
	}
	r := min(max(rnd(), 0), 1)
	if math.IsNaN(r) {
		r = 0
	}
	if mode == JitterFull {
		return scale(d, r)
	}
	half := d / 2
	return half + scale(d-half, r)
}

// scale returns d*r for r in [0, 1] without overflowing.
func scale(d time.Duration, r float64) time.Duration {
	f := float64(d) * r
	if f >= float64(maxDuration) {
		return d
	}
	return min(time.Duration(f), d)
}
