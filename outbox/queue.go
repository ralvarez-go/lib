package outbox

import (
	"context"
	"time"
)

const (
	// Done means the work succeeded.
	Done Outcome = iota + 1
	// Failed means the work will never succeed: a permanent error, or the attempts ran out.
	Failed
)

// Job is one unit of work to be done, as opposed to an Event, which is a fact to
// announce. The kit never interprets Payload.
type Job struct {
	// ID identifies the job; putting an id that exists is a no-op.
	ID string
	// Topic is the lane the job runs in ("email", "push"). Claims can be limited to one.
	Topic string
	// Token is the lease token a claim stamps on the job, the capability Acquire
	// checks. It is empty on a job returned by Acquire.
	Token string
	// Payload is the work, already encoded by the caller.
	Payload []byte
	// Attempts is how many attempts have been settled so far.
	Attempts int
}

// Outcome is how a job ended.
type Outcome int

// String returns the stable name of o, or "unknown" for an unrecognized value.
func (o Outcome) String() string {
	switch o {
	case Done:
		return "done"
	case Failed:
		return "failed"
	default:
		return "unknown"
	}
}

// Record is what one attempt leaves behind, written in the same transaction as the
// outcome it belongs to.
type Record struct {
	// StartedAt is when the attempt began.
	StartedAt time.Time
	// Reason is a short, payload-free code for a failed attempt; empty on success.
	Reason string
	// Took is how long the attempt ran.
	Took time.Duration
}

// Queue is the consumer side of a job queue. It is safe for several workers (and
// replicas) to claim at once.
//
//nolint:interfacebloat // the workers' whole persistence port; adapters implement it as one unit
type Queue interface {
	// Claim leases up to limit due jobs for lease, oldest due first, and stamps each with
	// a fresh Token. An empty topic claims every topic.
	Claim(ctx context.Context, now time.Time, topic string, limit int, lease time.Duration) ([]Job, error)
	// Acquire swaps a claim's token for a work lease. It matches only while the token is
	// still the current one on a pending job, and consumes it, so a duplicate or stale
	// handover (a redelivered broker message) finds nothing and reports false.
	Acquire(ctx context.Context, id, token string, now time.Time, lease time.Duration) (Job, bool, error)
	// Finish settles the job as done or failed after the given number of attempts and
	// stores the attempt record. A failed job is not claimed again. A job that is unknown or
	// already settled is left as it is: an adapter reports ErrNotFound or, if it treats settling
	// twice as harmless, nil; a caller treats both as nothing to do.
	Finish(ctx context.Context, id string, outcome Outcome, attempts int, rec Record) error
	// Reschedule leaves the job for another attempt at next, with the attempts so far
	// and their record, and voids any token.
	Reschedule(ctx context.Context, id string, attempts int, next time.Time, rec Record) error
	// Defer pushes a pending job's due time out without counting an attempt (a rate
	// limit, a failed handover) and voids any token.
	Defer(ctx context.Context, id string, next time.Time) error
	// Prune deletes up to limit jobs settled before the given time, oldest first, and
	// returns how many it removed.
	Prune(ctx context.Context, before time.Time, limit int) (int, error)
}

// Producer puts jobs in the caller's transaction, so a job exists if and only if the
// state change that asked for it committed.
type Producer interface {
	// Put fails with ErrNotInTx when ctx carries no transaction. A job whose id exists
	// is left alone.
	Put(ctx context.Context, jobs ...Job) error
}
