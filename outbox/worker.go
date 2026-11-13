package outbox

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"
)

const (
	defaultMaxAttempts = 6
	defaultJobBase     = 30 * time.Second
	defaultJobMax      = time.Hour
)

// Handler does the work of one job. A nil return finishes the job; DeferUntil asks for
// the job to be put off without spending an attempt; an error wrapping Permanent fails
// the job at once; any other error is retried with backoff until the attempts run out.
type Handler func(ctx context.Context, job Job) error

// Retry is the attempt budget and backoff of a Worker. Zero fields mean 6 attempts,
// 30 seconds and one hour.
type Retry struct {
	// MaxAttempts is how many attempts a job gets before it fails.
	MaxAttempts int
	// Base is the delay after the first failed attempt; it doubles each time.
	Base time.Duration
	// Max caps the delay.
	Max time.Duration
}

// WorkerConfig tunes a Worker. The zero value is usable.
type WorkerConfig struct {
	// Logger receives retry and failure logs, never a payload. Nil means slog.Default().
	Logger *slog.Logger
	// Now supplies the clock; nil means time.Now.
	Now func() time.Time
	// Rand returns a uniform value in [0, 1) for the retry jitter; nil means math/rand/v2.
	Rand func() float64
	// Reason turns a failed attempt into the short, payload-free code stored in its
	// Record. Nil means "permanent", "attempts_exhausted" or "error".
	Reason func(err error, exhausted bool) string
	// Retry is the attempt budget and backoff.
	Retry Retry
}

// Worker settles claimed jobs: it runs the Handler and records the outcome in the Queue.
// Its Handle method is a JobHandler for a Dispatcher.
type Worker struct {
	queue  Queue
	handle Handler
	cfg    WorkerConfig
}

// deferError asks the worker to put a job off without counting an attempt.
type deferError struct {
	until time.Time
}

// NewWorker returns a worker over the queue that runs handle for each job.
func NewWorker(queue Queue, handle Handler, cfg WorkerConfig) *Worker {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Rand == nil {
		cfg.Rand = rand.Float64
	}
	if cfg.Reason == nil {
		cfg.Reason = defaultReason
	}
	cfg.Retry.MaxAttempts = cmp.Or(cfg.Retry.MaxAttempts, defaultMaxAttempts)
	cfg.Retry.Base = cmp.Or(cfg.Retry.Base, defaultJobBase)
	cfg.Retry.Max = cmp.Or(cfg.Retry.Max, defaultJobMax)

	return &Worker{queue: queue, handle: handle, cfg: cfg}
}

func defaultReason(err error, exhausted bool) string {
	switch {
	case IsPermanent(err):
		return "permanent"
	case exhausted:
		return "attempts_exhausted"
	default:
		return "error"
	}
}

// Error implements error.
func (e *deferError) Error() string {
	return "outbox: job deferred until " + e.until.UTC().Format(time.RFC3339)
}

// DeferUntil is what a Handler returns to put its job off until the given time without
// spending an attempt, for a rate limit or a paused lane.
func DeferUntil(until time.Time) error {
	return &deferError{until: until}
}

// Handle is the JobHandler: it runs the handler and settles the job. It returns an error
// only when the queue could not record the outcome; the job's lease then expires and it
// is claimed again.
func (w *Worker) Handle(ctx context.Context, job Job) error {
	now := w.cfg.Now()
	attempts := job.Attempts + 1

	started := w.cfg.Now()
	err := w.handle(ctx, job)
	rec := Record{StartedAt: started, Took: w.cfg.Now().Sub(started)}

	var deferred *deferError
	switch {
	case err == nil:
		return w.queue.Finish(ctx, job.ID, Done, attempts, rec) //nolint:wrapcheck // the queue names its operation
	case errors.As(err, &deferred):
		w.cfg.Logger.InfoContext(
			ctx,
			"outbox: job deferred",
			"job",
			job.ID,
			"topic",
			job.Topic,
			"until",
			deferred.until,
		)

		return w.queue.Defer(ctx, job.ID, deferred.until) //nolint:wrapcheck // the queue names its operation
	}

	exhausted := attempts >= w.cfg.Retry.MaxAttempts
	rec.Reason = w.cfg.Reason(err, exhausted)
	if IsPermanent(err) || exhausted {
		w.cfg.Logger.WarnContext(ctx, "outbox: job failed",
			"job", job.ID, "topic", job.Topic, "attempts", attempts, "error", err)

		return w.queue.Finish(ctx, job.ID, Failed, attempts, rec) //nolint:wrapcheck // the queue names its operation
	}

	next := now.Add(Jitter(Delay(attempts, w.cfg.Retry.Base, w.cfg.Retry.Max), w.cfg.Rand))
	w.cfg.Logger.InfoContext(ctx, "outbox: job will be retried",
		"job", job.ID, "topic", job.Topic, "attempts", attempts, "retry_at", next)

	return w.queue.Reschedule(ctx, job.ID, attempts, next, rec) //nolint:wrapcheck // the queue names its operation
}
