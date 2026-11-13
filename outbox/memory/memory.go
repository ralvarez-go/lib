// Package memory is the in-memory outbox adapter, for tests and single-process use.
//
// Unlike a real database it also behaves transactionally: WithinTx stages appends
// and commits them only when the callback succeeds, so the rollback guarantee holds
// in a consumer's tests too. State is lost when the process ends.
package memory

import (
	"bytes"
	"context"
	"slices"
	"sync"
	"time"

	"go.ralva.dev/lib/outbox"
)

var (
	_ outbox.Store      = (*Store)(nil)
	_ outbox.Writer     = (*Store)(nil)
	_ outbox.Transactor = (*Store)(nil)
)

type txKey struct{}

// tx stages what is written inside one WithinTx as functions run on commit, so a Store
// and a Queue can share one transaction.
type tx struct {
	commit []func()
}

// row is one stored event and its settlement state.
type row struct {
	nextAttempt time.Time
	publishedAt time.Time
	parkedAt    time.Time
	reason      string
	event       outbox.Event
}

// Store implements outbox.Store, outbox.Writer and outbox.Transactor.
type Store struct {
	byID map[string]*row
	rows []*row
	mu   sync.Mutex
}

func (r *row) published() bool { return !r.publishedAt.IsZero() }
func (r *row) parked() bool    { return !r.parkedAt.IsZero() }

// New returns an empty store.
func New() *Store {
	return &Store{byID: map[string]*row{}}
}

// WithinTx runs fn with a transaction in its context. Appends made inside become
// visible when fn returns nil and are discarded when it returns an error. A nested
// call joins the outer transaction.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return withinTx(ctx, fn)
}

// withinTx opens the transaction, or joins the one in ctx.
func withinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*tx); ok {
		return fn(ctx)
	}

	t := &tx{}
	if err := fn(context.WithValue(ctx, txKey{}, t)); err != nil {
		return err
	}
	for _, apply := range t.commit {
		apply()
	}

	return nil
}

// Append stages events in the transaction carried by ctx.
func (s *Store) Append(ctx context.Context, events ...outbox.Event) error {
	t, ok := ctx.Value(txKey{}).(*tx)
	if !ok {
		return outbox.ErrNotInTx
	}
	staged := make([]outbox.Event, len(events))
	for i, e := range events {
		staged[i] = clone(e)
	}
	t.commit = append(t.commit, func() { s.insert(staged) })

	return nil
}

// insert stores committed events, skipping ids that exist.
func (s *Store) insert(events []outbox.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range events {
		if _, exists := s.byID[e.ID]; exists {
			continue
		}
		r := &row{event: e}
		s.byID[e.ID] = r
		s.rows = append(s.rows, r)
	}
}

// Claim implements outbox.Store.
func (s *Store) Claim(_ context.Context, now time.Time, limit int, lease time.Duration) ([]outbox.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var claimed []outbox.Event
	headSeen := map[string]bool{}
	for _, r := range s.rows {
		if len(claimed) >= limit {
			break
		}
		if r.published() {
			continue
		}
		if agg := r.event.AggregateID; agg != "" {
			if headSeen[agg] {
				continue
			}
			headSeen[agg] = true
		}
		if r.parked() || r.nextAttempt.After(now) {
			continue
		}
		r.nextAttempt = now.Add(lease)
		claimed = append(claimed, clone(r.event))
	}

	return claimed, nil
}

// MarkPublished implements outbox.Store.
func (s *Store) MarkPublished(_ context.Context, id string, now time.Time) error {
	return s.settle(id, func(r *row) { r.publishedAt = now })
}

// Reschedule implements outbox.Store.
func (s *Store) Reschedule(_ context.Context, id string, next time.Time) error {
	return s.settle(id, func(r *row) {
		r.nextAttempt = next
		r.event.Tries++
	})
}

// Park implements outbox.Store.
func (s *Store) Park(_ context.Context, id string, at time.Time, reason string) error {
	return s.settle(id, func(r *row) {
		r.parkedAt = at
		r.reason = reason
		r.event.Tries++
	})
}

// Parked implements outbox.Store.
func (s *Store) Parked(_ context.Context, limit int) ([]outbox.ParkedEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var parked []outbox.ParkedEvent
	for _, r := range s.rows {
		if r.parked() && !r.published() {
			parked = append(parked, outbox.ParkedEvent{ParkedAt: r.parkedAt, Reason: r.reason, Event: clone(r.event)})
		}
	}
	slices.SortStableFunc(parked, func(a, b outbox.ParkedEvent) int { return a.ParkedAt.Compare(b.ParkedAt) })
	if len(parked) > limit {
		parked = parked[:limit]
	}

	return parked, nil
}

// RetryParked implements outbox.Store.
func (s *Store) RetryParked(_ context.Context, id string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.byID[id]
	if !ok || !r.parked() {
		return false, nil
	}
	r.parkedAt = time.Time{}
	r.reason = ""
	r.event.Tries = 0
	r.nextAttempt = now

	return true, nil
}

// Backlog implements outbox.Store.
func (s *Store) Backlog(_ context.Context) (outbox.Backlog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var b outbox.Backlog
	for _, r := range s.rows {
		switch {
		case r.published():
		case r.parked():
			b.Parked++
		default:
			b.Unpublished++
			if b.Oldest.IsZero() || r.event.OccurredAt.Before(b.Oldest) {
				b.Oldest = r.event.OccurredAt
			}
		}
	}

	return b, nil
}

// Prune implements outbox.Store.
func (s *Store) Prune(_ context.Context, before time.Time, limit int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var old []*row
	for _, r := range s.rows {
		if r.published() && r.publishedAt.Before(before) {
			old = append(old, r)
		}
	}
	slices.SortStableFunc(old, func(a, b *row) int { return a.publishedAt.Compare(b.publishedAt) })
	if len(old) > limit {
		old = old[:limit]
	}
	for _, r := range old {
		delete(s.byID, r.event.ID)
	}
	s.rows = slices.DeleteFunc(s.rows, func(r *row) bool { return slices.Contains(old, r) })

	return len(old), nil
}

// settle applies change to the event, or reports outbox.ErrNotFound.
func (s *Store) settle(id string, change func(*row)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.byID[id]
	if !ok {
		return outbox.ErrNotFound
	}
	change(r)

	return nil
}

func clone(e outbox.Event) outbox.Event {
	e.Payload = bytes.Clone(e.Payload)

	return e
}
