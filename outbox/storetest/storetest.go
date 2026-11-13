// Package storetest is the conformance suite every outbox adapter runs. It asserts
// the guarantees the relay relies on: atomic append, leases, order per aggregate,
// parking and pruning.
package storetest

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"go.ralva.dev/lib/outbox"
)

var epoch = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// Fixture is one fresh, empty outbox under test.
type Fixture struct {
	Store outbox.Store
	// Writer appends in the transaction carried by the context.
	Writer outbox.Writer
	// Tx opens the transactions Writer joins.
	Tx outbox.Transactor
}

// Run executes the suite. newFixture must return an empty outbox, isolated from the
// ones returned for other cases.
func Run(t *testing.T, newFixture func(t *testing.T) Fixture) {
	t.Helper()

	cases := []struct {
		run  func(t *testing.T, f Fixture)
		name string
	}{
		{appendThenClaim, "append then claim round-trips the event"},
		{appendOutsideTx, "append outside a transaction fails with ErrNotInTx"},
		{appendRollsBack, "append rolls back with the transaction"},
		{appendIsIdempotent, "append of an existing id is a no-op"},
		{claimHonorsLimit, "claim honors the limit and oldest first"},
		{claimLeases, "a claimed event is hidden until the lease ends"},
		{orderPerAggregate, "an aggregate's events are claimed one at a time, in order"},
		{noAggregateIsIndependent, "events without an aggregate are independent"},
		{rescheduleCountsTries, "reschedule hides the event and counts the try"},
		{parkBlocksAggregate, "a parked event blocks its aggregate until retried"},
		{backlogCounts, "backlog counts waiting and parked events"},
		{pruneRemovesOnlyOldPublished, "prune removes only old published events, up to the limit"},
		{unknownIDIsNotFound, "settling an unknown id is ErrNotFound"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, newFixture(t))
		})
	}
}

func at(seconds int) time.Time { return epoch.Add(time.Duration(seconds) * time.Second) }

func ev(t *testing.T, aggregate string, n int) outbox.Event {
	t.Helper()

	e, err := outbox.NewEvent("thing.happened", aggregate, []byte("payload-"+strconv.Itoa(n)), at(n))
	if err != nil {
		t.Fatalf("NewEvent: %v", err)
	}

	return e
}

func appendTx(t *testing.T, f Fixture, events ...outbox.Event) {
	t.Helper()

	err := f.Tx.WithinTx(t.Context(), func(ctx context.Context) error {
		return f.Writer.Append(ctx, events...)
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
}

func claim(t *testing.T, f Fixture, now time.Time, limit int) []outbox.Event {
	t.Helper()

	got, err := f.Store.Claim(t.Context(), now, limit, time.Minute)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}

	return got
}

func ids(events []outbox.Event) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.ID
	}

	return out
}

func wantIDs(t *testing.T, got []outbox.Event, want ...outbox.Event) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("got %d events %v, want %d", len(got), ids(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID {
			t.Fatalf("event %d is %s, want %s", i, got[i].ID, want[i].ID)
		}
	}
}

func appendThenClaim(t *testing.T, f Fixture) {
	e := ev(t, "agg-1", 1)
	appendTx(t, f, e)

	got := claim(t, f, at(10), 10)
	wantIDs(t, got, e)
	if got[0].Type != e.Type || got[0].AggregateID != e.AggregateID || !bytes.Equal(got[0].Payload, e.Payload) {
		t.Fatalf("event changed in storage: %+v", got[0])
	}
	if !got[0].OccurredAt.Equal(e.OccurredAt) {
		t.Fatalf("OccurredAt = %v, want %v", got[0].OccurredAt, e.OccurredAt)
	}
	if got[0].Tries != 0 {
		t.Fatalf("Tries = %d, want 0", got[0].Tries)
	}
}

func appendOutsideTx(t *testing.T, f Fixture) {
	err := f.Writer.Append(t.Context(), ev(t, "agg-1", 1))
	if !errors.Is(err, outbox.ErrNotInTx) {
		t.Fatalf("Append outside a transaction = %v, want ErrNotInTx", err)
	}
}

func appendRollsBack(t *testing.T, f Fixture) {
	boom := errors.New("boom")
	err := f.Tx.WithinTx(t.Context(), func(ctx context.Context) error {
		if err := f.Writer.Append(ctx, ev(t, "agg-1", 1)); err != nil {
			return err
		}

		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("WithinTx = %v, want the callback's error", err)
	}
	if got := claim(t, f, at(10), 10); len(got) != 0 {
		t.Fatalf("a rolled-back event was claimable: %v", ids(got))
	}
}

func appendIsIdempotent(t *testing.T, f Fixture) {
	e := ev(t, "agg-1", 1)
	appendTx(t, f, e)
	appendTx(t, f, e)

	wantIDs(t, claim(t, f, at(10), 10), e)
}

func claimHonorsLimit(t *testing.T, f Fixture) {
	a, b, c := ev(t, "a", 1), ev(t, "b", 2), ev(t, "c", 3)
	appendTx(t, f, a, b)
	appendTx(t, f, c)

	wantIDs(t, claim(t, f, at(10), 2), a, b)
	wantIDs(t, claim(t, f, at(10), 2), c)
}

func claimLeases(t *testing.T, f Fixture) {
	e := ev(t, "a", 1)
	appendTx(t, f, e)

	wantIDs(t, claim(t, f, at(10), 10), e)
	wantIDs(t, claim(t, f, at(10), 10))
	wantIDs(t, claim(t, f, at(10+59), 10))

	got := claim(t, f, at(10+61), 10)
	wantIDs(t, got, e)
	if got[0].Tries != 0 {
		t.Fatalf("an expired lease is not a failed try, Tries = %d", got[0].Tries)
	}
}

func orderPerAggregate(t *testing.T, f Fixture) {
	first, second, other := ev(t, "agg-1", 1), ev(t, "agg-1", 2), ev(t, "agg-2", 3)
	appendTx(t, f, first, second, other)

	wantIDs(t, claim(t, f, at(10), 10), first, other)

	if err := f.Store.MarkPublished(t.Context(), first.ID, at(11)); err != nil {
		t.Fatalf("MarkPublished: %v", err)
	}
	wantIDs(t, claim(t, f, at(12), 10), second)
}

func noAggregateIsIndependent(t *testing.T, f Fixture) {
	a, b := ev(t, "", 1), ev(t, "", 2)
	appendTx(t, f, a, b)

	wantIDs(t, claim(t, f, at(10), 10), a, b)
}

func rescheduleCountsTries(t *testing.T, f Fixture) {
	e := ev(t, "a", 1)
	appendTx(t, f, e)
	claim(t, f, at(10), 10)

	if err := f.Store.Reschedule(t.Context(), e.ID, at(100)); err != nil {
		t.Fatalf("Reschedule: %v", err)
	}
	wantIDs(t, claim(t, f, at(99), 10))

	got := claim(t, f, at(100), 10)
	wantIDs(t, got, e)
	if got[0].Tries != 1 {
		t.Fatalf("Tries = %d, want 1", got[0].Tries)
	}
}

func parkBlocksAggregate(t *testing.T, f Fixture) {
	first, second := ev(t, "agg-1", 1), ev(t, "agg-1", 2)
	appendTx(t, f, first, second)
	claim(t, f, at(10), 10)

	if err := f.Store.Park(t.Context(), first.ID, at(11), "cannot be routed"); err != nil {
		t.Fatalf("Park: %v", err)
	}
	wantIDs(t, claim(t, f, at(1000), 10))

	parked, err := f.Store.Parked(t.Context(), 10)
	if err != nil {
		t.Fatalf("Parked: %v", err)
	}
	if len(parked) != 1 || parked[0].ID != first.ID || parked[0].Reason != "cannot be routed" ||
		!parked[0].ParkedAt.Equal(at(11)) || parked[0].Tries != 1 {
		t.Fatalf("Parked = %+v", parked)
	}

	ok, err := f.Store.RetryParked(t.Context(), first.ID, at(20))
	if err != nil || !ok {
		t.Fatalf("RetryParked = %v, %v; want true", ok, err)
	}
	if again, _ := f.Store.RetryParked(t.Context(), first.ID, at(21)); again {
		t.Fatal("RetryParked on an event that is no longer parked must report false")
	}

	got := claim(t, f, at(20), 10)
	wantIDs(t, got, first)
	if got[0].Tries != 0 {
		t.Fatalf("a retried event starts over, Tries = %d", got[0].Tries)
	}
}

func backlogCounts(t *testing.T, f Fixture) {
	empty, err := f.Store.Backlog(t.Context())
	if err != nil || empty != (outbox.Backlog{}) {
		t.Fatalf("empty Backlog = %+v, %v", empty, err)
	}

	a, b, c := ev(t, "a", 5), ev(t, "b", 3), ev(t, "c", 4)
	appendTx(t, f, a, b, c)
	claim(t, f, at(10), 10)
	if err := f.Store.Park(t.Context(), c.ID, at(11), "x"); err != nil {
		t.Fatalf("Park: %v", err)
	}
	if err := f.Store.MarkPublished(t.Context(), a.ID, at(12)); err != nil {
		t.Fatalf("MarkPublished: %v", err)
	}

	got, err := f.Store.Backlog(t.Context())
	if err != nil {
		t.Fatalf("Backlog: %v", err)
	}
	if got.Unpublished != 1 || got.Parked != 1 || !got.Oldest.Equal(b.OccurredAt) {
		t.Fatalf("Backlog = %+v, want 1 waiting (oldest %v) and 1 parked", got, b.OccurredAt)
	}
}

func pruneRemovesOnlyOldPublished(t *testing.T, f Fixture) {
	old1, old2, fresh, waiting := ev(t, "a", 1), ev(t, "b", 2), ev(t, "c", 3), ev(t, "d", 4)
	appendTx(t, f, old1, old2, fresh, waiting)
	claim(t, f, at(10), 10)
	for i, e := range []outbox.Event{old1, old2, fresh} {
		if err := f.Store.MarkPublished(t.Context(), e.ID, at(20+i*100)); err != nil {
			t.Fatalf("MarkPublished: %v", err)
		}
	}

	n, err := f.Store.Prune(t.Context(), at(150), 1)
	if err != nil || n != 1 {
		t.Fatalf("Prune with limit 1 = %d, %v; want 1", n, err)
	}
	n, err = f.Store.Prune(t.Context(), at(150), 10)
	if err != nil || n != 1 {
		t.Fatalf("Prune = %d, %v; want the other old one", n, err)
	}
	n, err = f.Store.Prune(t.Context(), at(150), 10)
	if err != nil || n != 0 {
		t.Fatalf("Prune = %d, %v; want nothing left to remove", n, err)
	}

	// The fresh published one and the unpublished one survive.
	b, _ := f.Store.Backlog(t.Context())
	if b.Unpublished != 1 {
		t.Fatalf("Backlog = %+v, want the waiting event kept", b)
	}
	if n, _ := f.Store.Prune(t.Context(), at(10_000), 10); n != 1 {
		t.Fatalf("Prune later = %d, want the fresh published one", n)
	}
}

func unknownIDIsNotFound(t *testing.T, f Fixture) {
	ctx := t.Context()
	if err := f.Store.MarkPublished(ctx, "nope", at(1)); !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("MarkPublished = %v, want ErrNotFound", err)
	}
	if err := f.Store.Reschedule(ctx, "nope", at(1)); !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Reschedule = %v, want ErrNotFound", err)
	}
	if err := f.Store.Park(ctx, "nope", at(1), "x"); !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Park = %v, want ErrNotFound", err)
	}
	if ok, err := f.Store.RetryParked(ctx, "nope", at(1)); ok || err != nil {
		t.Fatalf("RetryParked of an unknown id = %v, %v; want false, nil", ok, err)
	}
}
