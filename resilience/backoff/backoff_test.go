package backoff_test

import (
	"math"
	"sync"
	"testing"
	"time"

	"github.com/ralvarezdev/resilience/backoff"
)

func fixed(v float64) func() float64 { return func() float64 { return v } }

func TestExponentialNoJitter(t *testing.T) {
	t.Parallel()
	e := backoff.Exponential{Initial: 100 * time.Millisecond, Max: time.Second, Factor: 2}
	want := []time.Duration{
		100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond,
		800 * time.Millisecond, time.Second, time.Second,
	}
	for i, w := range want {
		if got := e.Next(i + 1); got != w {
			t.Errorf("Next(%d) = %v, want %v", i+1, got, w)
		}
	}
}

func TestExponentialDefaults(t *testing.T) {
	t.Parallel()
	var e backoff.Exponential
	if got := e.Next(1); got != backoff.DefaultInitial {
		t.Errorf("Next(1) = %v, want %v", got, backoff.DefaultInitial)
	}
	if got := e.Next(3); got != 4*backoff.DefaultInitial {
		t.Errorf("Next(3) = %v, want %v", got, 4*backoff.DefaultInitial)
	}
	for _, a := range []int{0, -5} {
		if got := e.Next(a); got != backoff.DefaultInitial {
			t.Errorf("Next(%d) = %v, want the first delay", a, got)
		}
	}
}

func TestExponentialFactorBelowOneUsesDefault(t *testing.T) {
	t.Parallel()
	e := backoff.Exponential{Initial: time.Second, Factor: 0.5}
	if got := e.Next(2); got != 2*time.Second {
		t.Errorf("Next(2) = %v, want 2s", got)
	}
	if got := (backoff.Exponential{Initial: time.Second, Factor: math.NaN()}).Next(2); got != 2*time.Second {
		t.Errorf("NaN factor: Next(2) = %v, want 2s", got)
	}
}

func TestExponentialOverflowSaturates(t *testing.T) {
	t.Parallel()
	for _, e := range []backoff.Exponential{
		{Initial: time.Second, Factor: 10},
		{Initial: time.Hour, Factor: 2, Max: 0},
		{Initial: time.Second, Factor: 3, Max: 10 * time.Minute},
	} {
		for _, a := range []int{1, 40, 63, 64, 1000, math.MaxInt} {
			got := e.Next(a)
			if got < 0 {
				t.Fatalf("%+v Next(%d) = %v, negative", e, a, got)
			}
			if e.Max > 0 && got > e.Max {
				t.Fatalf("%+v Next(%d) = %v, above Max", e, a, got)
			}
		}
	}
	e := backoff.Exponential{Initial: time.Second, Factor: 10}
	if got := e.Next(math.MaxInt); got != time.Duration(math.MaxInt64) {
		t.Errorf("uncapped saturation = %v, want MaxInt64", got)
	}
	// Full jitter at saturation must not overflow either.
	e.Jitter, e.Rand = backoff.JitterFull, fixed(1)
	if got := e.Next(math.MaxInt); got < 0 {
		t.Errorf("jittered saturation = %v, negative", got)
	}
}

func TestJitterModes(t *testing.T) {
	t.Parallel()
	base := backoff.Exponential{Initial: time.Second, Max: time.Second}
	tests := []struct {
		name   string
		jitter backoff.Jitter
		r      float64
		want   time.Duration
	}{
		{"none ignores rand", backoff.JitterNone, 0.3, time.Second},
		{"full low", backoff.JitterFull, 0, 0},
		{"full mid", backoff.JitterFull, 0.5, 500 * time.Millisecond},
		{"equal low", backoff.JitterEqual, 0, 500 * time.Millisecond},
		{"equal mid", backoff.JitterEqual, 0.5, 750 * time.Millisecond},
		{"equal high", backoff.JitterEqual, 1, time.Second},
		{"rand above 1 is clamped", backoff.JitterFull, 7, time.Second},
		{"rand below 0 is clamped", backoff.JitterFull, -3, 0},
		{"NaN rand is zero", backoff.JitterFull, math.NaN(), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := base
			e.Jitter, e.Rand = tt.jitter, fixed(tt.r)
			if got := e.Next(1); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJitterDefaultRandStaysInRange(t *testing.T) {
	t.Parallel()
	e := backoff.Exponential{Initial: time.Second, Max: time.Second, Jitter: backoff.JitterEqual}
	for range 200 {
		if got := e.Next(1); got < 500*time.Millisecond || got > time.Second {
			t.Fatalf("equal jitter out of range: %v", got)
		}
	}
	e.Jitter = backoff.JitterFull
	for range 200 {
		if got := e.Next(1); got < 0 || got > time.Second {
			t.Fatalf("full jitter out of range: %v", got)
		}
	}
}

func TestJitterString(t *testing.T) {
	t.Parallel()
	for j, want := range map[backoff.Jitter]string{
		backoff.JitterNone: "none", backoff.JitterFull: "full", backoff.JitterEqual: "equal", 99: "unknown",
	} {
		if got := j.String(); got != want {
			t.Errorf("Jitter(%d).String() = %q, want %q", j, got, want)
		}
	}
}

func TestConstant(t *testing.T) {
	t.Parallel()
	c := backoff.Constant{Delay: time.Second}
	for _, a := range []int{1, 5, 1000} {
		if got := c.Next(a); got != time.Second {
			t.Errorf("Next(%d) = %v", a, got)
		}
	}
	if got := (backoff.Constant{Delay: -time.Second}).Next(1); got != 0 {
		t.Errorf("negative delay = %v, want 0", got)
	}
	j := backoff.Constant{Delay: time.Second, Jitter: backoff.JitterFull, Rand: fixed(0.25)}
	if got := j.Next(1); got != 250*time.Millisecond {
		t.Errorf("jittered = %v, want 250ms", got)
	}
}

func TestDefault(t *testing.T) {
	t.Parallel()
	d := backoff.Default()
	if d.Initial != backoff.DefaultInitial || d.Max != backoff.DefaultMax || d.Factor != backoff.DefaultFactor {
		t.Errorf("unexpected default %+v", d)
	}
	if got := d.Next(100); got > backoff.DefaultMax {
		t.Errorf("Next(100) = %v, above cap", got)
	}
}

func TestBackoffNextAndReset(t *testing.T) {
	t.Parallel()
	b := backoff.New(backoff.Exponential{Initial: time.Second, Max: 4 * time.Second})
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 4 * time.Second}
	for i, w := range want {
		if got := b.Next(); got != w {
			t.Errorf("call %d = %v, want %v", i+1, got, w)
		}
	}
	if b.Attempts() != len(want) {
		t.Errorf("Attempts = %d, want %d", b.Attempts(), len(want))
	}
	b.Reset()
	if b.Attempts() != 0 {
		t.Errorf("Attempts after Reset = %d", b.Attempts())
	}
	if got := b.Next(); got != time.Second {
		t.Errorf("after Reset = %v, want 1s", got)
	}
}

func TestBackoffZeroValueAndNilStrategy(t *testing.T) {
	t.Parallel()
	var zero backoff.Backoff
	if got := zero.Next(); got <= 0 || got > backoff.DefaultInitial {
		t.Errorf("zero value first delay = %v", got)
	}
	if got := backoff.New(nil).Next(); got <= 0 || got > backoff.DefaultInitial {
		t.Errorf("nil strategy first delay = %v", got)
	}
}

func TestBackoffConcurrent(t *testing.T) {
	t.Parallel()
	b := backoff.New(backoff.Constant{Delay: time.Millisecond})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				b.Next()
			}
		})
	}
	wg.Wait()
	if b.Attempts() != 800 {
		t.Errorf("Attempts = %d, want 800", b.Attempts())
	}
}
func TestLinearNoJitter(t *testing.T) {
	t.Parallel()
	l := backoff.Linear{Initial: 100 * time.Millisecond, Step: 50 * time.Millisecond}
	want := []time.Duration{
		100 * time.Millisecond, 150 * time.Millisecond, 200 * time.Millisecond,
		250 * time.Millisecond, 300 * time.Millisecond,
	}
	for i, w := range want {
		if got := l.Next(i + 1); got != w {
			t.Errorf("attempt %d = %v, want %v", i+1, got, w)
		}
	}
}

func TestLinearDefaults(t *testing.T) {
	t.Parallel()
	l := backoff.Linear{}
	if got := l.Next(1); got != backoff.DefaultInitial {
		t.Errorf("zero-value first delay = %v, want %v", got, backoff.DefaultInitial)
	}
	step := backoff.DefaultInitial / backoff.DefaultStep
	if got, want := l.Next(2), backoff.DefaultInitial+step; got != want {
		t.Errorf("zero-value second delay = %v, want %v", got, want)
	}
}

func TestLinearMaxCaps(t *testing.T) {
	t.Parallel()
	l := backoff.Linear{Initial: 10 * time.Millisecond, Step: 5 * time.Millisecond, Max: 22 * time.Millisecond}
	for _, attempt := range []int{5, 100} {
		if got := l.Next(attempt); got != 22*time.Millisecond {
			t.Errorf("attempt %d = %v, want the 22ms cap", attempt, got)
		}
	}
}

func TestLinearOverflowSaturates(t *testing.T) {
	t.Parallel()
	l := backoff.Linear{Initial: time.Second, Step: time.Second}
	if got := l.Next(1 << 40); got <= 0 {
		t.Errorf("a huge attempt = %v, want a positive saturated duration, not an overflow", got)
	}
}

func TestLinearAttemptBelowOneIsFirstDelay(t *testing.T) {
	t.Parallel()
	l := backoff.Linear{Initial: 10 * time.Millisecond, Step: 5 * time.Millisecond}
	for _, attempt := range []int{0, -1, -100} {
		if got := l.Next(attempt); got != 10*time.Millisecond {
			t.Errorf("attempt %d = %v, want the first delay 10ms", attempt, got)
		}
	}
}

// plc-platform's casBackoff grows a window by a fixed base and sleeps
// window/2 + rand(0..window)/2, which is JitterEqual over a Linear window.
func TestLinearEqualJitterSpansTheCASRange(t *testing.T) {
	t.Parallel()
	const base = 100 * time.Millisecond

	low := backoff.Linear{Initial: base, Step: base, Jitter: backoff.JitterEqual, Rand: fixed(0)}
	if got := low.Next(2); got != base {
		t.Errorf("attempt 2 at rand 0 = %v, want %v", got, base)
	}
	high := backoff.Linear{Initial: base, Step: base, Jitter: backoff.JitterEqual, Rand: fixed(0.999)}
	if got := high.Next(2); got < 2*base-2*time.Millisecond {
		t.Errorf("attempt 2 at rand ~1 = %v, want just under %v", got, 2*base)
	}
}

func TestLinearThroughStatefulBackoff(t *testing.T) {
	t.Parallel()
	b := backoff.New(backoff.Linear{Initial: time.Millisecond, Step: time.Millisecond})
	if got := b.Next(); got != time.Millisecond {
		t.Errorf("first = %v, want 1ms", got)
	}
	if got := b.Next(); got != 2*time.Millisecond {
		t.Errorf("second = %v, want 2ms", got)
	}
	b.Reset()
	if got := b.Next(); got != time.Millisecond {
		t.Errorf("after Reset = %v, want 1ms", got)
	}
}
