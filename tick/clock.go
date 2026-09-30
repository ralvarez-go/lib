package tick

import "time"

// Clock is the time source used by the runner. The zero Config uses
// [SystemClock]; tests inject a fake to drive ticks deterministically.
type Clock interface {
	// Now returns the current time, used to measure the duration of a run.
	Now() time.Time
	// NewTicker returns a ticker that fires every d, dropping ticks for slow
	// receivers exactly like [time.Ticker].
	NewTicker(d time.Duration) Ticker
	// NewTimer returns a timer that fires once after d; it is used for jitter.
	NewTimer(d time.Duration) Timer
}

// Ticker is the subset of [time.Ticker] the runner needs.
type Ticker interface {
	// C returns the channel on which ticks are delivered.
	C() <-chan time.Time
	// Stop turns the ticker off; it must be safe to call more than once.
	Stop()
}

// Timer is the subset of [time.Timer] the runner needs.
type Timer interface {
	// C returns the channel on which the expiry is delivered.
	C() <-chan time.Time
	// Stop prevents the timer from firing; it must be safe to call more than once.
	Stop()
}

// SystemClock is the [Clock] backed by the standard library.
type SystemClock struct{}

type systemTicker struct{ t *time.Ticker }

type systemTimer struct{ t *time.Timer }

// Now implements [Clock].
func (SystemClock) Now() time.Time { return time.Now() }

// NewTicker implements [Clock].
//
//nolint:ireturn // Clock contract returns the Ticker interface.
func (SystemClock) NewTicker(d time.Duration) Ticker { return systemTicker{time.NewTicker(d)} }

// NewTimer implements [Clock].
//
//nolint:ireturn // Clock contract returns the Timer interface.
func (SystemClock) NewTimer(d time.Duration) Timer { return systemTimer{time.NewTimer(d)} }

func (s systemTicker) C() <-chan time.Time { return s.t.C }
func (s systemTicker) Stop()               { s.t.Stop() }

func (s systemTimer) C() <-chan time.Time { return s.t.C }
func (s systemTimer) Stop()               { s.t.Stop() }
