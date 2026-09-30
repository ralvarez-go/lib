package tick_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ralvarezdev/tick"
)

const wait = 5 * time.Second

// fakeClock is a deterministic tick.Clock: tickers and timers fire only when
// the test says so.
type fakeClock struct {
	now     time.Time
	tickers chan *fakeTicker
	timers  chan *fakeTimer
	mu      sync.Mutex
}

type fakeTicker struct {
	ch      chan time.Time
	d       time.Duration
	stopped atomic.Bool
}

type fakeTimer struct {
	ch      chan time.Time
	d       time.Duration
	stopped atomic.Bool
}

func newFakeClock() *fakeClock {
	return &fakeClock{
		now:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		tickers: make(chan *fakeTicker, 4),
		timers:  make(chan *fakeTimer, 64),
	}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

//nolint:ireturn // implements tick.Clock.
func (c *fakeClock) NewTicker(d time.Duration) tick.Ticker {
	t := &fakeTicker{ch: make(chan time.Time, 1), d: d}
	c.tickers <- t
	return t
}

//nolint:ireturn // implements tick.Clock.
func (c *fakeClock) NewTimer(d time.Duration) tick.Timer {
	t := &fakeTimer{ch: make(chan time.Time, 1), d: d}
	c.timers <- t
	return t
}

// ticker waits for the runner to create its ticker.
func (c *fakeClock) ticker(tb testing.TB) *fakeTicker {
	tb.Helper()
	select {
	case t := <-c.tickers:
		return t
	case <-time.After(wait):
		tb.Fatal("ticker was not created")
		return nil
	}
}

// timer waits for the runner to create a jitter timer.
func (c *fakeClock) timer(tb testing.TB) *fakeTimer {
	tb.Helper()
	select {
	case t := <-c.timers:
		return t
	case <-time.After(wait):
		tb.Fatal("timer was not created")
		return nil
	}
}

func (t *fakeTicker) C() <-chan time.Time { return t.ch }
func (t *fakeTicker) Stop()               { t.stopped.Store(true) }

// fire delivers a tick, dropping it when one is already pending (like time.Ticker).
func (t *fakeTicker) fire() {
	select {
	case t.ch <- time.Time{}:
	default:
	}
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }
func (t *fakeTimer) Stop()               { t.stopped.Store(true) }
func (t *fakeTimer) fire()               { t.ch <- time.Time{} }
