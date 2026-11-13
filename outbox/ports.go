package outbox

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned when an event id is unknown to the store.
var ErrNotFound = errors.New("outbox: event not found")

// Store is what the relay reads and settles. Appending is the Writer's job.
// Several relays may use one store at once.
//
//nolint:interfacebloat // the relay's whole persistence port; adapters implement it as one unit
type Store interface {
	// Claim leases up to limit due events for lease, oldest first, and returns them.
	// It returns at most one event per aggregate, and none while an earlier event of
	// that aggregate is unpublished (parked ones included), so an aggregate's events
	// stay in order. Events without an AggregateID are independent.
	Claim(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]Event, error)
	// MarkPublished records that the sink accepted the event.
	MarkPublished(ctx context.Context, id string, now time.Time) error
	// Reschedule leaves a failed publish for another try at next and counts the try.
	Reschedule(ctx context.Context, id string, next time.Time) error
	// Park takes an event the sink can never publish out of the backlog and counts
	// the try. It is not claimed again until RetryParked.
	Park(ctx context.Context, id string, at time.Time, reason string) error
	// Parked returns the parked events, oldest parking first.
	Parked(ctx context.Context, limit int) ([]ParkedEvent, error)
	// RetryParked clears a parked event, resets its tries and makes it due at now.
	// It reports whether the event was parked.
	RetryParked(ctx context.Context, id string, now time.Time) (bool, error)
	// Backlog reports what is still waiting to be published.
	Backlog(ctx context.Context) (Backlog, error)
	// Prune deletes up to limit events published before the given time, oldest
	// first, and returns how many it removed.
	Prune(ctx context.Context, before time.Time, limit int) (int, error)
}

// Writer appends events in the caller's transaction, so an event exists if and only
// if the state change it describes committed. Appending an id that already exists
// is a no-op, so a retried transaction cannot announce twice.
type Writer interface {
	// Append fails with ErrNotInTx when ctx carries no transaction, so a mis-wired
	// caller is loud and never silently non-atomic.
	Append(ctx context.Context, events ...Event) error
}

// Sink publishes one event and returns once the broker acknowledged it. Publishing
// the same event twice must be harmless; consumers dedupe on Event.ID. An error
// wrapping Permanent is parked after RelayConfig.ParkAfter tries instead of being
// retried forever.
type Sink interface {
	Publish(ctx context.Context, event Event) error
}

// Transactor runs fn inside a transaction carried by the context it hands to fn.
// It is the driver-free port of ADR 0006: postgres.Transactor satisfies it.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
