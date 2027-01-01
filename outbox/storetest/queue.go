package storetest

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.ralva.dev/lib/outbox"
)

const (
	firstPayload   = "payload-1"
	testTopicEmail = "email"
)

// labels are the job names the cases use. uid maps each to a UUID-shaped id, ordered like the labels,
// so a store that keys jobs by uuid can run the suite and ties break the way insertion order does.
var labels = []string{"a", "b", "c", "fresh", "j1", "mail", "nope", "old1", "old2", "push", "waiting"}

// QueueFixture is one fresh, empty job queue under test.
//
// The kit's own adapters set Queue, Producer and Tx. A consumer that keeps its jobs in its own
// tables, and so cannot be a Producer, sets Queue and Seed instead: Seed puts the jobs in by
// whatever means the consumer has, and the cases about putting in a transaction are skipped.
type QueueFixture struct {
	Queue outbox.Queue
	// Producer puts jobs in the transaction carried by the context. Optional.
	Producer outbox.Producer
	// Tx opens the transactions Producer joins. Needed with Producer.
	Tx outbox.Transactor
	// Seed puts jobs in the queue, due immediately. Optional when Producer and Tx are set.
	Seed func(t *testing.T, jobs ...outbox.Job)
	// PayloadOf returns the payload a seeded job was given, from a job the queue returns. Optional:
	// nil compares Job.Payload as it is. A consumer that re-encodes payloads sets it.
	PayloadOf func(job outbox.Job) []byte
	// Epoch is the time the suite counts from; seeded jobs must be due at it and after. Zero means
	// 2026-01-01. A consumer whose rows are due from their insertion time sets it to now.
	Epoch time.Time
	// SkipPrune skips the prune case, for a consumer that retires settled jobs by its own retention
	// (the notifier prunes deliveries, not jobs).
	SkipPrune bool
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
		{queueUnknownID, "settling an unknown or settled job changes nothing and is nil or ErrNotFound"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, newFixture(t))
		})
	}
}

func uid(label string) string {
	for i, l := range labels {
		if l == label {
			return "00000000-0000-7000-8000-" + strings.Repeat("0", 11) + strconv.FormatInt(int64(i+1), 16)
		}
	}
	panic("storetest: unknown job label " + label)
}

func skipWithoutProducer(t *testing.T, f QueueFixture) {
	t.Helper()

	if f.Producer == nil || f.Tx == nil {
		t.Skip("the fixture has no Producer: the consumer puts jobs in by its own means")
	}
}

func job(label, topic string, n int) outbox.Job {
	return outbox.Job{ID: uid(label), Topic: topic, Payload: []byte("payload-" + strconv.Itoa(n))}
}

func (f QueueFixture) payload(j outbox.Job) string {
	if f.PayloadOf != nil {
		return string(f.PayloadOf(j))
	}

	return string(j.Payload)
}

func put(t *testing.T, f QueueFixture, jobs ...outbox.Job) {
	t.Helper()

	if f.Seed != nil {
		f.Seed(t, jobs...)

		return
	}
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
		if ids[i] != uid(want[i]) {
			t.Fatalf("got jobs %v, want %v", ids, want)
		}
	}
}

func (f QueueFixture) at(seconds int) time.Time {
	base := f.Epoch
	if base.IsZero() {
		base = epoch
	}

	return base.Add(time.Duration(seconds) * time.Second)
}

func (f QueueFixture) rec(n int) outbox.Record {
	return outbox.Record{StartedAt: f.at(n), Took: time.Second, Reason: "r" + strconv.Itoa(n)}
}

func putThenClaim(t *testing.T, f QueueFixture) {
	j := job("j1", testTopicEmail, 1)
	put(t, f, j)

	got := claimJobs(t, f, f.at(10), "", 10)
	wantJobs(t, got, "j1")
	if got[0].Topic != testTopicEmail || f.payload(got[0]) != firstPayload || got[0].Attempts != 0 {
		t.Fatalf("job changed in storage: %+v", got[0])
	}
	if got[0].Token == "" {
		t.Fatal("a claim must stamp a token")
	}
}

func putOutsideTx(t *testing.T, f QueueFixture) {
	skipWithoutProducer(t, f)
	if err := f.Producer.Put(t.Context(), job("j1", testTopicEmail, 1)); !errors.Is(err, outbox.ErrNotInTx) {
		t.Fatalf("Put outside a transaction = %v, want ErrNotInTx", err)
	}
}

func putRollsBack(t *testing.T, f QueueFixture) {
	skipWithoutProducer(t, f)
	boom := errors.New("boom")
	err := f.Tx.WithinTx(t.Context(), func(ctx context.Context) error {
		if err := f.Producer.Put(ctx, job("j1", testTopicEmail, 1)); err != nil {
			return err
		}

		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("WithinTx = %v, want the callback's error", err)
	}
	wantJobs(t, claimJobs(t, f, f.at(10), "", 10))
}

func putIsIdempotent(t *testing.T, f QueueFixture) {
	skipWithoutProducer(t, f)
	put(t, f, job("j1", testTopicEmail, 1))
	put(t, f, job("j1", testTopicEmail, 2))

	got := claimJobs(t, f, f.at(10), "", 10)
	wantJobs(t, got, "j1")
	if f.payload(got[0]) != firstPayload {
		t.Fatalf("the first put wins, got %q", f.payload(got[0]))
	}
}

func claimFiltersByTopic(t *testing.T, f QueueFixture) {
	put(t, f, job("mail", testTopicEmail, 1), job("push", "push", 2))

	wantJobs(t, claimJobs(t, f, f.at(10), "push", 10), "push")
	wantJobs(t, claimJobs(t, f, f.at(10), "", 10), "mail")
}

func claimOrdersByDueTime(t *testing.T, f QueueFixture) {
	put(t, f, job("a", testTopicEmail, 1), job("b", testTopicEmail, 2), job("c", testTopicEmail, 3))

	wantJobs(t, claimJobs(t, f, f.at(10), "", 2), "a", "b")
	wantJobs(t, claimJobs(t, f, f.at(10), "", 2), "c")
}

func queueClaimLeases(t *testing.T, f QueueFixture) {
	put(t, f, job("a", testTopicEmail, 1))

	first := claimJobs(t, f, f.at(10), "", 10)
	wantJobs(t, first, "a")
	wantJobs(t, claimJobs(t, f, f.at(10), "", 10))
	wantJobs(t, claimJobs(t, f, f.at(10+59), "", 10))

	again := claimJobs(t, f, f.at(10+61), "", 10)
	wantJobs(t, again, "a")
	if again[0].Token == "" || again[0].Token == first[0].Token {
		t.Fatalf("a new claim needs a new token, got %q after %q", again[0].Token, first[0].Token)
	}
	if again[0].Attempts != 0 {
		t.Fatalf("an expired lease is not an attempt, Attempts = %d", again[0].Attempts)
	}
}

func acquireConsumesTheToken(t *testing.T, f QueueFixture) {
	put(t, f, job("a", testTopicEmail, 1))
	claimed := claimJobs(t, f, f.at(10), "", 10)[0]

	if _, ok, err := f.Queue.Acquire(t.Context(), uid("a"), "wrong", f.at(11), time.Minute); err != nil || ok {
		t.Fatalf("Acquire with a wrong token = %v, %v; want false", ok, err)
	}
	got, ok, err := f.Queue.Acquire(t.Context(), uid("a"), claimed.Token, f.at(11), time.Minute)
	if err != nil || !ok {
		t.Fatalf("Acquire = %v, %v; want true", ok, err)
	}
	if got.ID != uid("a") || f.payload(got) != firstPayload || got.Token != "" {
		t.Fatalf("acquired job = %+v, want the job without a token", got)
	}
	if _, ok, _ := f.Queue.Acquire(t.Context(), uid("a"), claimed.Token, f.at(12), time.Minute); ok {
		t.Fatal("a repeated handover must find nothing")
	}
	// The acquire's lease hides the job from other claims.
	wantJobs(t, claimJobs(t, f, f.at(12), "", 10))
	if err := f.Queue.Finish(t.Context(), uid("a"), outbox.Done, 1, f.rec(12)); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	// A stale token from an earlier claim is voided by the next claim.
	put(t, f, job("b", testTopicEmail, 2))
	old := claimJobs(t, f, f.at(100), "", 10)[0]
	fresh := claimJobs(t, f, f.at(100+61), "", 10)
	wantJobs(t, fresh, "b")
	if _, ok, _ := f.Queue.Acquire(t.Context(), uid("b"), old.Token, f.at(100+62), time.Minute); ok {
		t.Fatal("a stale token must find nothing")
	}
}

func finishDoneIsFinal(t *testing.T, f QueueFixture) {
	put(t, f, job("a", testTopicEmail, 1))
	claimJobs(t, f, f.at(10), "", 10)

	if err := f.Queue.Finish(t.Context(), uid("a"), outbox.Done, 1, f.rec(10)); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	wantJobs(t, claimJobs(t, f, f.at(1000), "", 10))
	if err := f.Queue.Finish(
		t.Context(),
		uid("a"),
		outbox.Done,
		1,
		f.rec(10),
	); err != nil &&
		!errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("a second Finish = %v, want nil or ErrNotFound", err)
	}
	wantJobs(t, claimJobs(t, f, f.at(2000), "", 10))
}

func finishFailedIsFinal(t *testing.T, f QueueFixture) {
	put(t, f, job("a", testTopicEmail, 1))
	claimJobs(t, f, f.at(10), "", 10)

	if err := f.Queue.Finish(t.Context(), uid("a"), outbox.Failed, 3, f.rec(10)); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	wantJobs(t, claimJobs(t, f, f.at(1000), "", 10))
}

func queueRescheduleKeepsAttempts(t *testing.T, f QueueFixture) {
	put(t, f, job("a", testTopicEmail, 1))
	claimJobs(t, f, f.at(10), "", 10)

	if err := f.Queue.Reschedule(t.Context(), uid("a"), 1, f.at(100), f.rec(10)); err != nil {
		t.Fatalf("Reschedule: %v", err)
	}
	wantJobs(t, claimJobs(t, f, f.at(99), "", 10))

	got := claimJobs(t, f, f.at(100), "", 10)
	wantJobs(t, got, "a")
	if got[0].Attempts != 1 {
		t.Fatalf("Attempts = %d, want 1", got[0].Attempts)
	}
}

func deferDoesNotCountAnAttempt(t *testing.T, f QueueFixture) {
	put(t, f, job("a", testTopicEmail, 1))
	claimed := claimJobs(t, f, f.at(10), "", 10)[0]

	if err := f.Queue.Defer(t.Context(), uid("a"), f.at(100)); err != nil {
		t.Fatalf("Defer: %v", err)
	}
	if _, ok, _ := f.Queue.Acquire(t.Context(), uid("a"), claimed.Token, f.at(11), time.Minute); ok {
		t.Fatal("Defer must void the outstanding token")
	}
	wantJobs(t, claimJobs(t, f, f.at(99), "", 10))
	got := claimJobs(t, f, f.at(100), "", 10)
	wantJobs(t, got, "a")
	if got[0].Attempts != 0 {
		t.Fatalf("Attempts = %d, a deferral is not an attempt", got[0].Attempts)
	}
}

func queuePrune(t *testing.T, f QueueFixture) {
	if f.SkipPrune {
		t.Skip("the fixture retires settled jobs by its own retention")
	}
	put(t, f, job("old1", testTopicEmail, 1), job("old2", testTopicEmail, 2), job("fresh", testTopicEmail, 3), job("waiting", testTopicEmail, 4))
	claimJobs(t, f, f.at(10), "", 10)
	for i, id := range []string{"old1", "old2", "fresh"} {
		if err := f.Queue.Finish(
			t.Context(),
			uid(id),
			outbox.Done,
			1,
			outbox.Record{StartedAt: f.at(20 + i*100), Took: 0},
		); err != nil {
			t.Fatalf("Finish: %v", err)
		}
	}

	if n, err := f.Queue.Prune(t.Context(), f.at(150), 1); err != nil || n != 1 {
		t.Fatalf("Prune with limit 1 = %d, %v; want 1", n, err)
	}
	if n, err := f.Queue.Prune(t.Context(), f.at(150), 10); err != nil || n != 1 {
		t.Fatalf("Prune = %d, %v; want the other old one", n, err)
	}
	if n, err := f.Queue.Prune(t.Context(), f.at(150), 10); err != nil || n != 0 {
		t.Fatalf("Prune = %d, %v; want nothing left", n, err)
	}
	if n, _ := f.Queue.Prune(t.Context(), f.at(10_000), 10); n != 1 {
		t.Fatalf("Prune later = %d, want the fresh settled one; the waiting job is never pruned", n)
	}
}

func queueUnknownID(t *testing.T, f QueueFixture) {
	ctx := t.Context()
	if err := f.Queue.Finish(
		ctx,
		uid("nope"),
		outbox.Done,
		1,
		f.rec(1),
	); err != nil &&
		!errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Finish = %v, want nil or ErrNotFound", err)
	}
	if err := f.Queue.Reschedule(
		ctx,
		uid("nope"),
		1,
		f.at(1),
		f.rec(1),
	); err != nil &&
		!errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Reschedule = %v, want nil or ErrNotFound", err)
	}
	if err := f.Queue.Defer(ctx, uid("nope"), f.at(1)); err != nil && !errors.Is(err, outbox.ErrNotFound) {
		t.Fatalf("Defer = %v, want nil or ErrNotFound", err)
	}
}
