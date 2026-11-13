package outbox_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.ralva.dev/lib/outbox"
	"go.ralva.dev/lib/outbox/memory"
)

type queueHarness struct {
	queue *memory.Queue
	now   time.Time
}

type recordingQueue struct {
	outbox.Queue
	records []outbox.Record
	mu      sync.Mutex
}

func newQueueHarness(t *testing.T, ids ...string) *queueHarness {
	t.Helper()

	h := &queueHarness{queue: memory.NewQueue(), now: t0}
	for _, id := range ids {
		err := h.queue.WithinTx(t.Context(), func(ctx context.Context) error {
			return h.queue.Put(ctx, outbox.Job{ID: id, Topic: "email", Payload: []byte(id)})
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	return h
}

func (h *queueHarness) worker(handle outbox.Handler, retry outbox.Retry) *outbox.Worker {
	return outbox.NewWorker(h.queue, handle, outbox.WorkerConfig{
		Now:   func() time.Time { return h.now },
		Rand:  func() float64 { return 1 },
		Retry: retry,
	})
}

func (h *queueHarness) claim(t *testing.T, at time.Time) []outbox.Job {
	t.Helper()

	jobs, err := h.queue.Claim(t.Context(), at, "", 10, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	return jobs
}

func TestWorkerFinishesASuccessfulJob(t *testing.T) {
	t.Parallel()

	h := newQueueHarness(t, "a")
	w := h.worker(func(context.Context, outbox.Job) error { return nil }, outbox.Retry{})
	job := h.claim(t, h.now)[0]

	if err := w.Handle(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if got := h.claim(t, h.now.Add(24*time.Hour)); len(got) != 0 {
		t.Fatalf("a done job was claimed again: %v", got)
	}
}

func TestWorkerRetriesATransientFailureWithBackoffAndFailsAtTheLimit(t *testing.T) {
	t.Parallel()

	h := newQueueHarness(t, "a")
	w := h.worker(func(context.Context, outbox.Job) error { return errors.New("smtp down") },
		outbox.Retry{MaxAttempts: 3, Base: time.Second, Max: time.Minute})

	job := h.claim(t, h.now)[0]
	if err := w.Handle(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if got := h.claim(t, h.now.Add(time.Second-time.Nanosecond)); len(got) != 0 {
		t.Fatalf("the retry came back before its backoff: %v", got)
	}
	job = h.claim(t, h.now.Add(time.Second))[0]
	if job.Attempts != 1 {
		t.Fatalf("Attempts = %d, want 1", job.Attempts)
	}

	h.now = h.now.Add(time.Second)
	if err := w.Handle(t.Context(), job); err != nil { // attempt 2: delay 2s
		t.Fatal(err)
	}
	h.now = h.now.Add(2 * time.Second)
	job = h.claim(t, h.now)[0]
	if err := w.Handle(t.Context(), job); err != nil { // attempt 3 = MaxAttempts: failed for good
		t.Fatal(err)
	}
	if got := h.claim(t, h.now.Add(24*time.Hour)); len(got) != 0 {
		t.Fatalf("an exhausted job was claimed again: %v", got)
	}
}

func TestWorkerFailsAPermanentErrorAtOnce(t *testing.T) {
	t.Parallel()

	h := newQueueHarness(t, "a")
	w := h.worker(func(context.Context, outbox.Job) error { return outbox.Permanent(errors.New("bad address")) },
		outbox.Retry{MaxAttempts: 5})

	if err := w.Handle(t.Context(), h.claim(t, h.now)[0]); err != nil {
		t.Fatal(err)
	}
	if got := h.claim(t, h.now.Add(24*time.Hour)); len(got) != 0 {
		t.Fatalf("a permanent failure was retried: %v", got)
	}
}

func TestWorkerDefersWithoutCountingAnAttempt(t *testing.T) {
	t.Parallel()

	h := newQueueHarness(t, "a")
	until := h.now.Add(time.Hour)
	w := h.worker(
		func(context.Context, outbox.Job) error { return outbox.DeferUntil(until) },
		outbox.Retry{MaxAttempts: 1},
	)

	if err := w.Handle(t.Context(), h.claim(t, h.now)[0]); err != nil {
		t.Fatal(err)
	}
	if got := h.claim(t, until.Add(-time.Second)); len(got) != 0 {
		t.Fatalf("a deferred job came back early: %v", got)
	}
	got := h.claim(t, until)
	if len(got) != 1 || got[0].Attempts != 0 {
		t.Fatalf("after the deferral got %+v, want the job with no attempts", got)
	}
}

func (q *recordingQueue) Finish(ctx context.Context, id string, o outbox.Outcome, n int, rec outbox.Record) error {
	q.mu.Lock()
	q.records = append(q.records, rec)
	q.mu.Unlock()

	return q.Queue.Finish(ctx, id, o, n, rec) //nolint:wrapcheck // a test decorator
}

func TestWorkerRecordsAReasonWithoutThePayload(t *testing.T) {
	t.Parallel()

	h := newQueueHarness(t, "a")
	rq := &recordingQueue{Queue: h.queue}
	w := outbox.NewWorker(
		rq,
		func(context.Context, outbox.Job) error { return outbox.Permanent(errors.New("secret@example.com")) },
		outbox.WorkerConfig{Now: func() time.Time { return h.now }},
	)

	if err := w.Handle(t.Context(), h.claim(t, h.now)[0]); err != nil {
		t.Fatal(err)
	}
	if len(rq.records) != 1 || rq.records[0].Reason != "permanent" {
		t.Fatalf("records = %+v, want a short reason that carries no error text", rq.records)
	}
}

func TestPollDispatcherRunsDueJobsOnEachTopicAndDrainsABacklog(t *testing.T) {
	t.Parallel()

	q := memory.NewQueue()
	for i := range 5 {
		id := string(rune('a' + i))
		topic := "email"
		if i%2 == 1 {
			topic = "push"
		}
		_ = q.WithinTx(t.Context(), func(ctx context.Context) error {
			return q.Put(ctx, outbox.Job{ID: id, Topic: topic})
		})
	}
	var handled atomic.Int32
	var beats atomic.Int32
	d := outbox.NewPollDispatcher(q, outbox.PollConfig{
		Topics: []string{"email", "push"}, Interval: time.Hour, Batch: 1, Concurrency: 2,
		Beat: func() { beats.Add(1) },
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- d.Run(ctx, func(ctx context.Context, job outbox.Job) error {
			handled.Add(1)

			return q.Finish(ctx, job.ID, outbox.Done, 1, outbox.Record{StartedAt: t0})
		})
	}()

	deadline := time.After(5 * time.Second)
	for handled.Load() < 5 {
		select {
		case <-deadline:
			t.Fatalf("handled %d of 5 jobs: a full batch must be followed by another pass", handled.Load())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run on cancel = %v, want nil", err)
	}
	if beats.Load() == 0 {
		t.Fatal("Beat must be called after a pass")
	}
}

func TestPollDispatcherRunOnceReturnsHandlerErrors(t *testing.T) {
	t.Parallel()

	q := memory.NewQueue()
	_ = q.WithinTx(t.Context(), func(ctx context.Context) error { return q.Put(ctx, outbox.Job{ID: "a", Topic: "t"}) })
	d := outbox.NewPollDispatcher(q, outbox.PollConfig{Topics: []string{"t"}})

	boom := errors.New("db down")
	n, err := d.RunOnce(t.Context(), func(context.Context, outbox.Job) error { return boom })
	if !errors.Is(err, boom) || n != 0 {
		t.Fatalf("RunOnce = %d, %v; want 0 and the handler's error", n, err)
	}
}
