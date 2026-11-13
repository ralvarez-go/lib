package outbox_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.ralva.dev/lib/outbox"
	"go.ralva.dev/lib/outbox/memory"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// sinkFunc adapts a function to outbox.Sink and records what it was given.
type sinkFunc struct {
	fn   func(outbox.Event) error
	seen []string
	mu   sync.Mutex
}

type harness struct {
	store *memory.Store
	relay *outbox.Relay
	sink  *sinkFunc
	now   time.Time
}

type failingStore struct {
	outbox.Store
	markErr error
}

type brokenClaim struct{ outbox.Store }

type countingStore struct {
	outbox.Store
	prunes atomic.Int32
}

func (s *sinkFunc) Publish(_ context.Context, e outbox.Event) error {
	s.mu.Lock()
	s.seen = append(s.seen, e.ID)
	s.mu.Unlock()
	if s.fn == nil {
		return nil
	}

	return s.fn(e)
}

func (s *sinkFunc) published() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.seen...)
}

func newHarness(t *testing.T, cfg outbox.RelayConfig, fn func(outbox.Event) error) *harness {
	t.Helper()

	h := &harness{store: memory.New(), sink: &sinkFunc{fn: fn}, now: t0}
	cfg.Now = func() time.Time { return h.now }
	cfg.Rand = func() float64 { return 1 } // the full backoff, no jitter off the top
	cfg.Logger = slog.New(slog.DiscardHandler)
	h.relay = outbox.NewRelay(h.store, h.sink, cfg)

	return h
}

func (h *harness) add(t *testing.T, aggregate string) outbox.Event {
	t.Helper()

	e, err := outbox.NewEvent("thing.happened", aggregate, []byte("p"), h.now)
	if err != nil {
		t.Fatal(err)
	}
	err = h.store.WithinTx(t.Context(), func(ctx context.Context) error { return h.store.Append(ctx, e) })
	if err != nil {
		t.Fatal(err)
	}

	return e
}

func (h *harness) pass(t *testing.T) outbox.RelayPass {
	t.Helper()

	p, err := h.relay.Pass(t.Context())
	if err != nil {
		t.Fatalf("Pass: %v", err)
	}

	return p
}

func (h *harness) claimIDs(t *testing.T) []string {
	t.Helper()

	got, err := h.store.Claim(t.Context(), h.now, 100, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(got))
	for i, e := range got {
		out[i] = e.ID
	}

	return out
}

func TestPassPublishesInOrderAndSettles(t *testing.T) {
	t.Parallel()

	h := newHarness(t, outbox.RelayConfig{}, nil)
	a, b := h.add(t, "x"), h.add(t, "y")

	p := h.pass(t)
	if p.Published != 2 || p.Failed != 0 {
		t.Fatalf("pass = %+v, want 2 published", p)
	}
	if got := h.sink.published(); len(got) != 2 || got[0] != a.ID || got[1] != b.ID {
		t.Fatalf("published %v, want [%s %s]", got, a.ID, b.ID)
	}
	if p.Backlog.Unpublished != 0 {
		t.Fatalf("backlog after pass = %+v, want empty", p.Backlog)
	}
	if got := h.claimIDs(t); len(got) != 0 {
		t.Fatalf("published events were claimable again: %v", got)
	}
}

func TestPassReportsToOnPass(t *testing.T) {
	t.Parallel()

	var got outbox.RelayPass
	h := newHarness(t, outbox.RelayConfig{OnPass: func(p outbox.RelayPass) { got = p }}, nil)
	h.add(t, "x")
	h.pass(t)

	if got.Published != 1 {
		t.Fatalf("OnPass saw %+v", got)
	}
}

func TestPassAfterTransientFailureStopsAndBacksOff(t *testing.T) {
	t.Parallel()

	var failID string
	h := newHarness(t, outbox.RelayConfig{}, func(e outbox.Event) error {
		if e.ID == failID {
			return errors.New("broker down")
		}

		return nil
	})
	first, second, third := h.add(t, "a"), h.add(t, "b"), h.add(t, "c")
	failID = second.ID

	p := h.pass(t)
	if p.Published != 1 || p.Failed != 1 {
		t.Fatalf("pass = %+v, want 1 published and 1 failed", p)
	}
	if got := h.sink.published(); len(got) != 2 || got[0] != first.ID || got[1] != second.ID {
		t.Fatalf("sink saw %v: it must stop at the first transient failure, before %s", got, third.ID)
	}

	h.now = t0.Add(time.Second - time.Nanosecond)
	if got := h.claimIDs(t); len(got) != 0 {
		t.Fatalf("the failed event came back before its backoff: %v", got)
	}
	h.now = t0.Add(time.Second)
	got, _ := h.store.Claim(t.Context(), h.now, 100, time.Minute)
	if len(got) != 1 || got[0].ID != second.ID || got[0].Tries != 1 {
		t.Fatalf("after the backoff got %+v, want the failed event with Tries 1", got)
	}
}

func TestPassParksAPermanentFailureAfterParkAfterTriesAndCarriesOn(t *testing.T) {
	t.Parallel()

	var bad string
	h := newHarness(t, outbox.RelayConfig{ParkAfter: 3}, func(e outbox.Event) error {
		if e.ID == bad {
			return outbox.Permanent(errors.New("unroutable"))
		}

		return nil
	})
	poison := h.add(t, "bad")
	bad = poison.ID
	h.add(t, "good")

	p := h.pass(t)
	if p.Failed != 1 || p.Published != 1 || p.Parked != 0 {
		t.Fatalf("pass 1 = %+v: a permanent failure must not hold up the rest of the batch", p)
	}
	h.now = h.now.Add(time.Minute + time.Second)
	if p = h.pass(t); p.Failed != 1 || p.Parked != 0 {
		t.Fatalf("pass 2 = %+v", p)
	}
	h.now = h.now.Add(time.Minute + time.Second)
	if p = h.pass(t); p.Parked != 1 || p.Backlog.Parked != 1 {
		t.Fatalf("pass 3 = %+v, want the event parked", p)
	}

	parked, err := h.store.Parked(t.Context(), 10)
	if err != nil || len(parked) != 1 || parked[0].ID != poison.ID || parked[0].Reason != "unroutable" {
		t.Fatalf("Parked = %+v, %v", parked, err)
	}

	h.now = h.now.Add(time.Hour)
	if p = h.pass(t); p.Failed != 0 {
		t.Fatalf("a parked event must not be tried again: %+v", p)
	}
}

func TestPassBoundsAndCleansTheParkReason(t *testing.T) {
	t.Parallel()

	h := newHarness(t, outbox.RelayConfig{ParkAfter: 1}, func(outbox.Event) error {
		return outbox.Permanent(errors.New(strings.Repeat("é", 2000) + "\xff"))
	})
	h.add(t, "a")
	h.pass(t)

	parked, _ := h.store.Parked(t.Context(), 1)
	if len(parked) != 1 || parked[0].Reason == "" || len(parked[0].Reason) > 1024 {
		t.Fatalf("parked = %+v", parked)
	}
	if strings.ToValidUTF8(parked[0].Reason, "\x00") != parked[0].Reason {
		t.Fatal("reason must be valid UTF-8")
	}
}

func (s failingStore) MarkPublished(context.Context, string, time.Time) error { return s.markErr }

func TestPassStopsWhenAPublishedEventCannotBeMarked(t *testing.T) {
	t.Parallel()

	store := memory.New()
	sink := &sinkFunc{}
	r := outbox.NewRelay(failingStore{Store: store, markErr: errors.New("db down")}, sink, outbox.RelayConfig{
		Now:    func() time.Time { return t0 },
		Logger: slog.New(slog.DiscardHandler),
	})
	for _, agg := range []string{"a", "b"} {
		e, _ := outbox.NewEvent("t", agg, nil, t0)
		_ = store.WithinTx(t.Context(), func(ctx context.Context) error { return store.Append(ctx, e) })
	}

	p, err := r.Pass(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if p.Published != 0 || len(sink.published()) != 1 {
		t.Fatalf("pass = %+v after %d publishes; it must stop after the first unmarked one", p, len(sink.published()))
	}
}

func (brokenClaim) Claim(context.Context, time.Time, int, time.Duration) ([]outbox.Event, error) {
	return nil, errors.New("db down")
}

func TestPassReturnsClaimErrors(t *testing.T) {
	t.Parallel()

	r := outbox.NewRelay(brokenClaim{memory.New()}, &sinkFunc{}, outbox.RelayConfig{})
	if _, err := r.Pass(t.Context()); err == nil {
		t.Fatal("a claim failure must be returned")
	}
}

func (s *countingStore) Prune(ctx context.Context, before time.Time, limit int) (int, error) {
	s.prunes.Add(1)

	return s.Store.Prune(ctx, before, limit) //nolint:wrapcheck // a test decorator
}

func TestRunPublishesPrunesAndStopsOnCancel(t *testing.T) {
	t.Parallel()

	mem := memory.New()
	store := &countingStore{Store: mem}
	sink := &sinkFunc{}
	r := outbox.NewRelay(store, sink, outbox.RelayConfig{
		Interval:   5 * time.Millisecond,
		PruneEvery: 5 * time.Millisecond,
		Logger:     slog.New(slog.DiscardHandler),
	})
	e, _ := outbox.NewEvent("t", "a", nil, time.Now())
	_ = mem.WithinTx(t.Context(), func(ctx context.Context) error { return mem.Append(ctx, e) })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()

	deadline := time.After(5 * time.Second)
	for len(sink.published()) == 0 || store.prunes.Load() == 0 {
		select {
		case <-deadline:
			t.Fatalf("Run published %d events and pruned %d times", len(sink.published()), store.prunes.Load())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run on cancel = %v, want nil", err)
	}
}

func TestRunRejectsAnInvalidInterval(t *testing.T) {
	t.Parallel()

	r := outbox.NewRelay(memory.New(), &sinkFunc{}, outbox.RelayConfig{Interval: -time.Second})
	if err := r.Run(t.Context()); err == nil {
		t.Fatal("a negative interval must be rejected")
	}
}

func TestRunDrainsABacklogWithoutWaitingOutTheInterval(t *testing.T) {
	t.Parallel()

	h := newHarness(t, outbox.RelayConfig{Batch: 2, Interval: time.Hour, PruneEvery: time.Hour}, nil)
	for i := range 5 {
		h.add(t, string(rune('a'+i)))
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- h.relay.Run(ctx) }()

	deadline := time.After(5 * time.Second)
	for len(h.sink.published()) < 5 {
		select {
		case <-deadline:
			t.Fatalf(
				"Run published %d of 5 events: a full batch must be followed by another pass",
				len(h.sink.published()),
			)
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPruneRemovesPublishedEventsPastRetentionAndCountsThem(t *testing.T) {
	t.Parallel()

	h := newHarness(t, outbox.RelayConfig{Retention: time.Hour}, nil)
	h.add(t, "a")
	h.add(t, "b")
	h.pass(t)

	if n, err := h.relay.Prune(t.Context()); err != nil || n != 0 {
		t.Fatalf("Prune inside the retention window = %d, %v; want 0", n, err)
	}
	h.now = h.now.Add(2 * time.Hour)
	if n, err := h.relay.Prune(t.Context()); err != nil || n != 2 {
		t.Fatalf("Prune past the retention window = %d, %v; want 2", n, err)
	}
}
