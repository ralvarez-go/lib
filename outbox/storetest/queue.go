package storetest

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"go.ralvarez.dev/outbox"
)

const firstPayload = "payload-1"

// QueueFixture is one fresh, empty job queue under test.
type QueueFixture struct {
	Queue outbox.Queue
	// Producer puts jobs in the transaction carried by the context.
	Producer outbox.Producer
	// Tx opens the transactions Producer joins.
	Tx outbox.Transactor
}

// RunQueue executes the queue suite. newFixture must return an empty queue, isolated from
// the ones returned for other cases.
func RunQueue(t *testing.T, newFixture func(t *testing.T) QueueFixture) {
	t.Helper()

	cases := []struct {
		run  func(t *testing.T, f QueueFixture)
		name string
	}{
		{putThenClaim, "put then claim round-trips the job with a fresh token"},
		{putOutsideTx, "put outside a transaction fails with ErrNotInTx"},
		{putRollsBack, "put rolls back with the transaction"},
		{putIsIdempotent, "put of an existing id is a no-op"},
		{claimFiltersByTopic, "claim limits to a topic, and an empty topic claims all"},
		{claimOrdersByDueTime, "claim honors the limit, oldest due first"},
		{queueClaimLeases, "a claimed job is hidden until the lease ends, with a new token each time"},
		{acquireConsumesTheToken, "acquire consumes the token, so a repeat or stale handover finds nothing"},
		{finishDoneIsFinal, "a done job is never claimed again"},
		{finishFailedIsFinal, "a failed job is never claimed again"},
		{queueRescheduleKeepsAttempts, "reschedule hides the job until next and carries the attempts"},
		{deferDoesNotCountAnAttempt, "defer moves the due time, keeps the attempts and voids the token"},
		{queuePrune, "prune removes only old settled jobs, up to the limit"},
		{queueUnknownID, "settling an unknown or settled job is ErrNotFound"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, newFixture(t))
		})
	}
}

func job(id, topic string, n int) outbox.Job {
	return outbox.Job{ID: id, Topic: topic, Payload: []byte("payload-" + strconv.Itoa(n))}
}

func put(t *testing.T, f QueueFixture, jobs ...outbox.Job) {
	t.Helper()

	err := f.Tx.WithinTx(t.Context(), func(ctx context.Context) error {
		return f.Producer.Put(ctx, jobs...)
	})
	if err != nil {
		t.Fatalf("put: %v", err)
	}
}

func claimJobs(t *testing.T, f QueueFixture, now time.Time, topic string, limit int) []outbox.Job {
	t.Helper()

	got, err := f.Queue.Claim(t.Context(), now, topic, limit, time.Minute)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}

	return got
}

func jobIDs(jobs []outbox.Job) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = j.ID
	}

	return out
}

func wantJobs(t *testing.T, got []outbox.Job, want ...string) {
	t.Helper()

	ids := jobIDs(got)
	if len(ids) != len(want) {
		t.Fatalf("got jobs %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("got jobs %v, want %v", ids, want)
		}
	}
}

func rec(n int) outbox.Record {
	return outbox.Record{StartedAt: at(n), Took: time.Second, Reason: "r" + strconv.Itoa(n)}
}

func putThenClaim(t *testing.T, f QueueFixture) {
	j := job("j1", "email", 1)
	put(t, f, j)

	got := claimJobs(t, f, at(10), "", 10)
	wantJobs(t, got, "j1")
	if got[0].Topic != "email" || string(got[0].Payload) != firstPayload || got[0].Attempts != 0 {
		t.Fatalf("job changed in storage: %+v", got[0])
	}
	if got[0].Token == "" {
		t.Fatal("a claim must stamp a token")
	}
}

func putOutsideTx(t *testing.T, f QueueFixture) {
	if err := f.Producer.Put(t.Context(), job("j1", "email", 1)); !errors.Is(err, outbox.ErrNotInTx) {
		t.Fatalf("Put outside a transaction = %v, want ErrNotInTx", err)
	}
}

func putRollsBack(t *testing.T, f QueueFixture) {
	boom := errors.New("boom")
	err := f.Tx.WithinTx(t.Context(), func(ctx context.Context) error {
		if err := f.Producer.Put(ctx, job("j1", "email", 1)); err != nil {
			return err
		}

		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("WithinTx = %v, want the callback's error", err)
	}
	wantJobs(t, claimJobs(t, f, at(10), "", 10))
}

func putIsIdempotent(t *testing.T, f QueueFixture) {
	put(t, f, job("j1", "email", 1))
	put(t, f, job("j1", "email", 2))

	got := claimJobs(t, f, at(10), "", 10)
	wantJobs(t, got, "j1")
	if string(got[0].Payload) != firstPayload {
		t.Fatalf("the first put wins, got %q", got[0].Payload)
	}
}

func claimFiltersByTopic(t *testing.T, f QueueFixture) {
	put(t, f, job("mail", "email", 1), job("push", "push", 2))

	wantJobs(t, claimJobs(t, f, at(10), "push", 10), "push")
	wantJobs(t, claimJobs(t, f, at(10), "", 10), "mail")
}

func claimOrdersByDueTime(t *testing.T, f QueueFixture) {
	put(t, f, job("a", "t", 1), job("b", "t", 2), job("c", "t", 3))

	wantJobs(t, claimJobs(t, f, at(10), "", 2), "a", "b")
	wantJobs(t, claimJobs(t, f, at(10), "", 2), "c")
}

func queueClaimLeases(t *testing.T, f QueueFixture) {
	put(t, f, job("a", "t", 1))

	first := claimJobs(t, f, at(10), "", 10)
	wantJobs(t, first, "a")
	wantJobs(t, claimJobs(t, f, at(10), "", 10))
	wantJobs(t, claimJobs(t, f, at(10+59), "", 10))

	again := claimJobs(t, f, at(10+61), "", 10)
	wantJobs(t, again, "a")
	if again[0].Token == "" || again[0].Token == first[0].Token {
		t.Fatalf("a new claim needs a new token, got %q after %q", again[0].Token, first[0].Token)
	}
	if again[0].Attempts != 0 {
		t.Fatalf("an expired lease is not an attempt, Attempts = %d", again[0].Attempts)
	}
}

func acquireConsumesTheToken(t *testing.T, f QueueFixture) {
	put(t, f, job("a", "t", 1))
	claimed := claimJobs(t, f, at(10), "", 10)[0]

	if _, ok, err := f.Queue.Acquire(t.Context(), "a", "wrong", at(11), time.Minute); err != nil || ok {
		t.Fatalf("Acquire with a wrong token = %v, %v; want false", ok, err)
	}
	got, ok, err := f.Queue.Acquire(t.Context(), "a", claimed.Token, at(11), time.Minute)
	if err != nil || !ok {
		t.Fatalf("Acquire = %v, %v; want true", ok, err)
	}
	if got.ID != "a" || string(got.Payload) != firstPayload || got.Token != "" {
		t.Fatalf("acquired job = %+v, want the job without a token", got)
	}
	if _, ok, _ := f.Queue.Acquire(t.Context(), "a", claimed.Token, at(12), time.Minute); ok {
		t.Fatal("a repeated handover must find nothing")
	}
	// The acquire's lease hides the job from other claims.
	wantJobs(t, claimJobs(t, f, at(12), "", 10))
	if err := f.Queue.Finish(t.Context(), "a", outbox.Done, 1, rec(12)); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	// A stale token from an earlier claim is voided by the next claim.
	put(t, f, job("b", "t", 2))
	old := claimJobs(t, f, at(100), "", 10)[0]
	fresh := claimJobs(t, f, at(100+61), "", 10)
	wantJobs(t, fresh, "b")
	if _, ok, _ := f.Queue.Acquire(t.Context(), "b", old.Token, at(100+62), time.Minute); ok {
		t.Fatal("a stale token must find nothing")
	}
}

func finishDoneIsFinal(t *testing.T, f QueueFixture) {
	put(t, f, job("a", "t", 1))
	claimJobs(t, f, at(10), "", 10)

	if err := f.Queue.Finish(t.Context(), "a", outbox.Done, 1, rec(10)); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	wantJobs(t, claimJobs(t, f, at(1000), "", 10))
	if err := f.Queue.Finish(t.Context(), "a", outbox.Done, 1, rec(10)); !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("a second Finish = %v, want ErrNotFound", err)
	}
}

func finishFailedIsFinal(t *testing.T, f QueueFixture) {
	put(t, f, job("a", "t", 1))
	claimJobs(t, f, at(10), "", 10)

	if err := f.Queue.Finish(t.Context(), "a", outbox.Failed, 3, rec(10)); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	wantJobs(t, claimJobs(t, f, at(1000), "", 10))
}

func queueRescheduleKeepsAttempts(t *testing.T, f QueueFixture) {
	put(t, f, job("a", "t", 1))
	claimJobs(t, f, at(10), "", 10)

	if err := f.Queue.Reschedule(t.Context(), "a", 1, at(100), rec(10)); err != nil {
		t.Fatalf("Reschedule: %v", err)
	}
	wantJobs(t, claimJobs(t, f, at(99), "", 10))

	got := claimJobs(t, f, at(100), "", 10)
	wantJobs(t, got, "a")
	if got[0].Attempts != 1 {
		t.Fatalf("Attempts = %d, want 1", got[0].Attempts)
	}
}

func deferDoesNotCountAnAttempt(t *testing.T, f QueueFixture) {
	put(t, f, job("a", "t", 1))
	claimed := claimJobs(t, f, at(10), "", 10)[0]

	if err := f.Queue.Defer(t.Context(), "a", at(100)); err != nil {
		t.Fatalf("Defer: %v", err)
	}
	if _, ok, _ := f.Queue.Acquire(t.Context(), "a", claimed.Token, at(11), time.Minute); ok {
		t.Fatal("Defer must void the outstanding token")
	}
	wantJobs(t, claimJobs(t, f, at(99), "", 10))
	got := claimJobs(t, f, at(100), "", 10)
	wantJobs(t, got, "a")
	if got[0].Attempts != 0 {
		t.Fatalf("Attempts = %d, a deferral is not an attempt", got[0].Attempts)
	}
}

func queuePrune(t *testing.T, f QueueFixture) {
	put(t, f, job("old1", "t", 1), job("old2", "t", 2), job("fresh", "t", 3), job("waiting", "t", 4))
	claimJobs(t, f, at(10), "", 10)
	for i, id := range []string{"old1", "old2", "fresh"} {
		if err := f.Queue.Finish(
			t.Context(),
			id,
			outbox.Done,
			1,
			outbox.Record{StartedAt: at(20 + i*100), Took: 0},
		); err != nil {
			t.Fatalf("Finish: %v", err)
		}
	}

	if n, err := f.Queue.Prune(t.Context(), at(150), 1); err != nil || n != 1 {
		t.Fatalf("Prune with limit 1 = %d, %v; want 1", n, err)
	}
	if n, err := f.Queue.Prune(t.Context(), at(150), 10); err != nil || n != 1 {
		t.Fatalf("Prune = %d, %v; want the other old one", n, err)
	}
	if n, err := f.Queue.Prune(t.Context(), at(150), 10); err != nil || n != 0 {
		t.Fatalf("Prune = %d, %v; want nothing left", n, err)
	}
	if n, _ := f.Queue.Prune(t.Context(), at(10_000), 10); n != 1 {
		t.Fatalf("Prune later = %d, want the fresh settled one; the waiting job is never pruned", n)
	}
}

func queueUnknownID(t *testing.T, f QueueFixture) {
	ctx := t.Context()
	if err := f.Queue.Finish(ctx, "nope", outbox.Done, 1, rec(1)); !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Finish = %v, want ErrNotFound", err)
	}
	if err := f.Queue.Reschedule(ctx, "nope", 1, at(1), rec(1)); !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Reschedule = %v, want ErrNotFound", err)
	}
	if err := f.Queue.Defer(ctx, "nope", at(1)); !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Defer = %v, want ErrNotFound", err)
	}
}
