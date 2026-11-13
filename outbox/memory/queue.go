package memory

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"sync"
	"time"

	"go.ralva.dev/lib/outbox"
)

var (
	_ outbox.Queue      = (*Queue)(nil)
	_ outbox.Producer   = (*Queue)(nil)
	_ outbox.Transactor = (*Queue)(nil)
)

// job is one stored job and its settlement state.
type job struct {
	nextAttempt time.Time
	finishedAt  time.Time
	token       string
	job         outbox.Job
	failed      bool
	seq         int
}

// Queue implements outbox.Queue, outbox.Producer and outbox.Transactor. Like Store it
// stages puts and commits them only when the surrounding WithinTx succeeds, and a Queue
// and a Store can share one transaction.
type Queue struct {
	byID map[string]*job
	jobs []*job
	mu   sync.Mutex
}

func (j *job) settled() bool { return !j.finishedAt.IsZero() }

// NewQueue returns an empty queue.
func NewQueue() *Queue {
	return &Queue{byID: map[string]*job{}}
}

// WithinTx runs fn with a transaction in its context; see Store.WithinTx.
func (q *Queue) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return withinTx(ctx, fn)
}

// Put stages jobs in the transaction carried by ctx.
func (q *Queue) Put(ctx context.Context, jobs ...outbox.Job) error {
	t, ok := ctx.Value(txKey{}).(*tx)
	if !ok {
		return outbox.ErrNotInTx
	}
	staged := make([]outbox.Job, len(jobs))
	for i, j := range jobs {
		staged[i] = cloneJob(j)
		staged[i].Token = ""
		staged[i].Attempts = 0
	}
	t.commit = append(t.commit, func() { q.insert(staged) })

	return nil
}

func (q *Queue) insert(jobs []outbox.Job) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range jobs {
		if _, exists := q.byID[j.ID]; exists {
			continue
		}
		stored := &job{job: j, seq: len(q.jobs)}
		q.byID[j.ID] = stored
		q.jobs = append(q.jobs, stored)
	}
}

// Claim implements outbox.Queue.
func (q *Queue) Claim(
	_ context.Context,
	now time.Time,
	topic string,
	limit int,
	lease time.Duration,
) ([]outbox.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	var due []*job
	for _, j := range q.jobs {
		if !j.settled() && !j.nextAttempt.After(now) && (topic == "" || j.job.Topic == topic) {
			due = append(due, j)
		}
	}
	slices.SortStableFunc(due, func(a, b *job) int {
		if c := a.nextAttempt.Compare(b.nextAttempt); c != 0 {
			return c
		}

		return a.seq - b.seq
	})
	if len(due) > limit {
		due = due[:limit]
	}

	claimed := make([]outbox.Job, len(due))
	for i, j := range due {
		j.nextAttempt = now.Add(lease)
		j.token = newToken()
		claimed[i] = cloneJob(j.job)
		claimed[i].Token = j.token
	}

	return claimed, nil
}

// Acquire implements outbox.Queue.
func (q *Queue) Acquire(
	_ context.Context,
	id, token string,
	now time.Time,
	lease time.Duration,
) (outbox.Job, bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	j, ok := q.byID[id]
	if !ok || j.settled() || token == "" || j.token != token {
		return outbox.Job{}, false, nil
	}
	j.token = ""
	j.nextAttempt = now.Add(lease)

	return cloneJob(j.job), true, nil
}

// Finish implements outbox.Queue.
func (q *Queue) Finish(_ context.Context, id string, outcome outbox.Outcome, attempts int, rec outbox.Record) error {
	return q.settle(id, func(j *job) {
		j.job.Attempts = attempts
		j.finishedAt = rec.StartedAt.Add(rec.Took)
		j.failed = outcome == outbox.Failed
		j.token = ""
	})
}

// Reschedule implements outbox.Queue.
func (q *Queue) Reschedule(_ context.Context, id string, attempts int, next time.Time, _ outbox.Record) error {
	return q.settle(id, func(j *job) {
		j.job.Attempts = attempts
		j.nextAttempt = next
		j.token = ""
	})
}

// Defer implements outbox.Queue.
func (q *Queue) Defer(_ context.Context, id string, next time.Time) error {
	return q.settle(id, func(j *job) {
		j.nextAttempt = next
		j.token = ""
	})
}

// Prune implements outbox.Queue.
func (q *Queue) Prune(_ context.Context, before time.Time, limit int) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	var old []*job
	for _, j := range q.jobs {
		if j.settled() && j.finishedAt.Before(before) {
			old = append(old, j)
		}
	}
	slices.SortStableFunc(old, func(a, b *job) int { return a.finishedAt.Compare(b.finishedAt) })
	if len(old) > limit {
		old = old[:limit]
	}
	for _, j := range old {
		delete(q.byID, j.job.ID)
	}
	q.jobs = slices.DeleteFunc(q.jobs, func(j *job) bool { return slices.Contains(old, j) })

	return len(old), nil
}

// settle applies change to a pending job, or reports outbox.ErrNotFound for an unknown
// or already settled one.
func (q *Queue) settle(id string, change func(*job)) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	j, ok := q.byID[id]
	if !ok || j.settled() {
		return outbox.ErrNotFound
	}
	change(j)

	return nil
}

func cloneJob(j outbox.Job) outbox.Job {
	j.Payload = bytes.Clone(j.Payload)

	return j
}

// newToken returns a random lease token.
func newToken() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand does not fail on supported platforms

	return hex.EncodeToString(b[:])
}
