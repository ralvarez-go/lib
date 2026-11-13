package outbox

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"go.ralva.dev/lib/tick"
)

const (
	defaultInterval    = time.Second
	defaultBatch       = 100
	defaultLease       = time.Minute
	defaultRetention   = 7 * 24 * time.Hour
	defaultPruneEvery  = time.Hour
	defaultParkAfter   = 3
	defaultBackoffBase = time.Second
	defaultBackoffMax  = time.Minute
	defaultMaxReason   = 1024
	pruneBatch         = 500
)

// RelayPass is what one relay pass did, for metrics.
type RelayPass struct {
	// Backlog is what remained after the pass; zero if it could not be read.
	Backlog Backlog
	// Published is how many events the sink accepted and the store settled.
	Published int
	// Failed counts the publishes that failed, transient or permanent.
	Failed int
	// Parked counts the events this pass gave up on for now.
	Parked int
}

// RelayConfig tunes a Relay. The zero value is usable.
type RelayConfig struct {
	// Logger receives failures, never an event's payload. Nil means slog.Default().
	Logger *slog.Logger
	// Now supplies the clock; nil means time.Now.
	Now func() time.Time
	// Rand returns a uniform value in [0, 1) for the retry jitter; nil means
	// math/rand/v2. A test pins it to pin the delay.
	Rand func() float64
	// OnPass, when set, is called after every pass (metrics).
	OnPass func(RelayPass)
	// Interval is how often Run passes; zero means one second.
	Interval time.Duration
	// Batch is how many events one pass claims; zero means 100.
	Batch int
	// Lease hides a claimed event from other relays; zero means one minute.
	Lease time.Duration
	// Retention is how long published events are kept; zero means 7 days.
	Retention time.Duration
	// PruneEvery is how often Run purges; zero means hourly.
	PruneEvery time.Duration
	// ParkAfter is how many failed publishes of a permanently unpublishable event are
	// retried before it is parked; zero means 3.
	ParkAfter int
	// BackoffBase and BackoffMax bound the delay between publish tries; zero means
	// one second and one minute.
	BackoffBase time.Duration
	BackoffMax  time.Duration
	// MaxReason bounds the failure reason stored when parking; zero means 1024 bytes.
	MaxReason int
}

// Relay publishes the events a Store holds, oldest first, and purges the published
// ones: at least once, in order per aggregate, with the Sink deduplicating on the
// event id.
type Relay struct {
	store Store
	sink  Sink
	cfg   RelayConfig
}

// NewRelay returns a relay over the store and sink.
func NewRelay(store Store, sink Sink, cfg RelayConfig) *Relay {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Rand == nil {
		cfg.Rand = rand.Float64
	}
	if cfg.Interval == 0 {
		cfg.Interval = defaultInterval
	}
	if cfg.PruneEvery == 0 {
		cfg.PruneEvery = defaultPruneEvery
	}
	cfg.Batch = cmp.Or(cfg.Batch, defaultBatch)
	cfg.Lease = cmp.Or(cfg.Lease, defaultLease)
	cfg.Retention = cmp.Or(cfg.Retention, defaultRetention)
	cfg.ParkAfter = cmp.Or(cfg.ParkAfter, defaultParkAfter)
	cfg.BackoffBase = cmp.Or(cfg.BackoffBase, defaultBackoffBase)
	cfg.BackoffMax = cmp.Or(cfg.BackoffMax, defaultBackoffMax)
	cfg.MaxReason = cmp.Or(cfg.MaxReason, defaultMaxReason)

	return &Relay{store: store, sink: sink, cfg: cfg}
}

// Run passes every Interval (and straight away again after a full batch) and prunes every PruneEvery until ctx is
// canceled, then
// returns nil. It returns an error at once if the configuration is invalid.
func (r *Relay) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	job := func(name string, every time.Duration, fn func(context.Context) error) error {
		return tick.Every(ctx, every, tick.Config{
			Name:           name,
			Logger:         r.cfg.Logger,
			Rand:           r.cfg.Rand,
			RunImmediately: true,
		}, fn)
	}
	done := make(chan error, 2)
	go func() {
		done <- job("outbox-relay", r.cfg.Interval, r.drain)
	}()
	go func() { done <- job("outbox-prune", r.cfg.PruneEvery, r.prune) }()

	first := <-done
	cancel()

	if err := errors.Join(first, <-done); err != nil {
		return fmt.Errorf("outbox: relay: %w", err)
	}

	return nil
}

// drain passes until a pass comes up short, so a backlog is worked off at once and
// not one batch per interval.
func (r *Relay) drain(ctx context.Context) error {
	for ctx.Err() == nil {
		pass, err := r.Pass(ctx)
		if err != nil {
			return err
		}
		if pass.Published < r.cfg.Batch {
			return nil
		}
	}

	return nil
}

// Pass claims one batch and publishes it in order. A transient failure stops the
// batch: the failed event is rescheduled with backoff and the rest keep their lease,
// so no event overtakes an earlier one. A permanent failure is retried at the normal
// backoff until ParkAfter tries, then parked; the batch carries on, since it holds
// one event per aggregate.
func (r *Relay) Pass(ctx context.Context) (RelayPass, error) {
	now := r.cfg.Now()
	events, err := r.store.Claim(ctx, now, r.cfg.Batch, r.cfg.Lease)
	if err != nil {
		return RelayPass{}, fmt.Errorf("outbox: claim: %w", err)
	}

	var pass RelayPass
	for _, event := range events {
		if !r.publish(ctx, event, now, &pass) {
			break
		}
	}

	if backlog, err := r.store.Backlog(ctx); err != nil {
		r.cfg.Logger.ErrorContext(ctx, "outbox: backlog not read", "error", err)
	} else {
		pass.Backlog = backlog
	}
	if r.cfg.OnPass != nil {
		r.cfg.OnPass(pass)
	}

	return pass, nil
}

// publish sends one event and settles it. It reports whether the batch may go on.
func (r *Relay) publish(ctx context.Context, event Event, now time.Time, pass *RelayPass) bool {
	publishErr := r.sink.Publish(ctx, event)
	switch {
	case publishErr == nil:
		if err := r.store.MarkPublished(ctx, event.ID, r.cfg.Now()); err != nil {
			// The sink has it; a publish after the lease dedupes on the id.
			r.cfg.Logger.ErrorContext(ctx, "outbox: published but not marked",
				"event", event.ID, "type", event.Type, "error", err)

			return false
		}
		pass.Published++

		return true
	case ctx.Err() != nil:
		return false // shutting down: the lease expires and the event is tried again
	}

	pass.Failed++
	if IsPermanent(publishErr) {
		if r.parkOrRetry(ctx, event, publishErr, now) {
			pass.Parked++
		}

		return true
	}
	r.cfg.Logger.WarnContext(ctx, "outbox: publish failed",
		"event", event.ID, "type", event.Type, "tries", event.Tries, "error", publishErr)
	r.reschedule(ctx, event, now)

	return false
}

// parkOrRetry handles an event the sink reports as permanently unpublishable. It
// reports whether the event is now parked.
func (r *Relay) parkOrRetry(ctx context.Context, event Event, cause error, now time.Time) bool {
	if event.Tries+1 < r.cfg.ParkAfter {
		r.cfg.Logger.WarnContext(ctx, "outbox: publish failed permanently, will retry",
			"event", event.ID, "type", event.Type, "tries", event.Tries+1, "error", cause)
		r.reschedule(ctx, event, now)

		return false
	}

	r.cfg.Logger.ErrorContext(ctx, "outbox: event parked, it cannot be published and needs a fix",
		"event", event.ID, "type", event.Type, "aggregate", event.AggregateID, "tries", event.Tries+1, "error", cause)
	if err := r.store.Park(ctx, event.ID, now, r.reason(cause)); err != nil {
		r.cfg.Logger.ErrorContext(ctx, "outbox: park failed", "event", event.ID, "error", err)

		return false
	}

	return true
}

// reschedule leaves the event for another try after a jittered backoff.
func (r *Relay) reschedule(ctx context.Context, event Event, now time.Time) {
	delay := Backoff(event.Tries+1, r.cfg.BackoffBase, r.cfg.BackoffMax, r.cfg.Rand)
	if err := r.store.Reschedule(ctx, event.ID, now.Add(delay)); err != nil {
		r.cfg.Logger.ErrorContext(ctx, "outbox: reschedule failed", "event", event.ID, "error", err)
	}
}

// reason is the sink's refusal, valid UTF-8 and bounded.
func (r *Relay) reason(cause error) string {
	reason := strings.ReplaceAll(strings.ToValidUTF8(cause.Error(), ""), "\x00", "") // Postgres text rejects NUL
	if len(reason) <= r.cfg.MaxReason {
		return reason
	}

	return strings.ToValidUTF8(reason[:r.cfg.MaxReason], "")
}

// Prune removes the published events older than Retention, a batch at a time, and
// returns how many it removed. Run calls it every PruneEvery.
func (r *Relay) Prune(ctx context.Context) (int, error) {
	before := r.cfg.Now().Add(-r.cfg.Retention)
	total := 0
	for {
		n, err := r.store.Prune(ctx, before, pruneBatch)
		total += n
		if err != nil {
			return total, fmt.Errorf("outbox: prune: %w", err)
		}
		if n < pruneBatch {
			return total, nil
		}
	}
}

// prune is Prune as a tick job, logging what it removed.
func (r *Relay) prune(ctx context.Context) error {
	removed, err := r.Prune(ctx)
	if removed > 0 {
		r.cfg.Logger.InfoContext(ctx, "outbox: purged published events", "removed", removed)
	}

	return err
}
