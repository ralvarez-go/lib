package outbox

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.ralva.dev/lib/tick"
)

const (
	defaultPollInterval = 5 * time.Second
	defaultPollBatch    = 20
	defaultPollLease    = 2 * time.Minute
	defaultConcurrency  = 4
)

var _ Dispatcher = (*PollDispatcher)(nil)

// JobHandler processes one claimed job and settles it in the Queue. Worker.Handle is the
// usual one. An error means the job could not be settled (a persistence failure); its
// lease then expires and the job is claimed again.
type JobHandler func(ctx context.Context, job Job) error

// Dispatcher gets due jobs to a JobHandler and calls it, with bounded concurrency, until
// ctx ends. It owns how jobs are found and handed over (a polling loop, a broker); the
// handler owns what the work means. The queue stays the authority for job state, so
// switching dispatchers changes no stored state.
type Dispatcher interface {
	// Run dispatches jobs to handle until ctx is canceled, then lets in-flight handlers
	// finish. It returns nil on a clean stop.
	Run(ctx context.Context, handle JobHandler) error
}

// PollConfig tunes a PollDispatcher. The zero value is usable.
type PollConfig struct {
	// Logger receives failures. Nil means slog.Default().
	Logger *slog.Logger
	// Now supplies the clock; nil means time.Now.
	Now func() time.Time
	// Beat, when set, is called after every completed pass (claiming, even if nothing was
	// due), so a health check can tell a stuck dispatcher from an idle one.
	Beat func()
	// Topics are the lanes to poll, each on its own loop. Empty means one loop over every topic.
	Topics []string
	// Interval is how often each lane polls; zero means 5 seconds.
	Interval time.Duration
	// Batch is how many jobs one claim takes; zero means 20.
	Batch int
	// Lease hides a claimed job from other workers; zero means 2 minutes. It must outlast a
	// handler, or the job is claimed twice.
	Lease time.Duration
	// Concurrency bounds the handlers running at once per lane; zero means 4.
	Concurrency int
}

// PollDispatcher is a Dispatcher that polls the queue. A full batch is followed at once
// by another claim, so a backlog drains without waiting out the interval.
type PollDispatcher struct {
	queue Queue
	cfg   PollConfig
}

// NewPollDispatcher returns a dispatcher polling the queue.
func NewPollDispatcher(queue Queue, cfg PollConfig) *PollDispatcher {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Beat == nil {
		cfg.Beat = func() {}
	}
	if len(cfg.Topics) == 0 {
		cfg.Topics = []string{""}
	}
	cfg.Interval = cmp.Or(cfg.Interval, defaultPollInterval)
	cfg.Batch = cmp.Or(cfg.Batch, defaultPollBatch)
	cfg.Lease = cmp.Or(cfg.Lease, defaultPollLease)
	cfg.Concurrency = cmp.Or(cfg.Concurrency, defaultConcurrency)

	return &PollDispatcher{queue: queue, cfg: cfg}
}

// Run implements Dispatcher.
func (d *PollDispatcher) Run(ctx context.Context, handle JobHandler) error {
	var wg sync.WaitGroup
	errs := make(chan error, len(d.cfg.Topics))
	for _, topic := range d.cfg.Topics {
		wg.Go(func() {
			errs <- tick.Every(ctx, d.cfg.Interval, tick.Config{
				Name:           "outbox-poll-" + topic,
				Logger:         d.cfg.Logger,
				RunImmediately: true,
			}, func(ctx context.Context) error { return d.drain(ctx, topic, handle) })
		})
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			return fmt.Errorf("outbox: poll: %w", err)
		}
	}

	return nil
}

// RunOnce makes one pass over every topic and returns how many jobs it handled. It is
// for tests and for a caller that schedules the passes itself.
func (d *PollDispatcher) RunOnce(ctx context.Context, handle JobHandler) (int, error) {
	total := 0
	for _, topic := range d.cfg.Topics {
		n, err := d.pass(ctx, topic, handle)
		total += n
		if err != nil {
			return total, err
		}
	}

	return total, nil
}

// drain passes until one comes up short.
func (d *PollDispatcher) drain(ctx context.Context, topic string, handle JobHandler) error {
	for ctx.Err() == nil {
		n, err := d.pass(ctx, topic, handle)
		if err != nil {
			return err
		}
		if n < d.cfg.Batch {
			return nil
		}
	}

	return nil
}

// pass claims one batch for the topic and runs it with bounded concurrency. In-flight
// handlers finish even after ctx is canceled, so a stop never abandons a claimed job
// mid-send.
func (d *PollDispatcher) pass(ctx context.Context, topic string, handle JobHandler) (int, error) {
	jobs, err := d.queue.Claim(ctx, d.cfg.Now(), topic, d.cfg.Batch, d.cfg.Lease)
	if err != nil {
		return 0, fmt.Errorf("outbox: claim jobs: %w", err)
	}

	handlerCtx := context.WithoutCancel(ctx)
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	sem := make(chan struct{}, d.cfg.Concurrency)
	for _, job := range jobs {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if err := handle(handlerCtx, job); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if firstErr != nil {
		return 0, firstErr
	}
	d.cfg.Beat()

	return len(jobs), nil
}
