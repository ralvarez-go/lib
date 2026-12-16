// Package memory is an in-process idempotency.Store for the gin idempotency
// middleware. It is meant for single-process servers and tests; a multi-replica
// deployment needs the Postgres store.
package memory

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	contract "go.ralva.dev/lib/http/rest/idempotency"
)

const (
	// DefaultMaxEntries bounds retained keys. Zero in Options means this value.
	DefaultMaxEntries = 1024
	// DefaultPendingTimeout is how long a pending claim blocks a retry before
	// it is considered abandoned. Zero in Options means this value.
	DefaultPendingTimeout = 2 * time.Minute
)

// Options configures a Store.
type Options struct {
	// MaxEntries bounds retained records; the oldest record is evicted when a
	// new key arrives at capacity. Zero means DefaultMaxEntries.
	MaxEntries int
	// PendingTimeout is how long a pending claim blocks other requests. Zero
	// means DefaultPendingTimeout.
	PendingTimeout time.Duration
}

// Claim proves ownership of a reserved key. Pass it to Complete or Release.
type Claim struct {
	key   string
	owner string
	route string
	token string
}

type recordKey struct {
	key   string
	owner string
	route string
}

type storedRecord struct {
	record    contract.Record
	token     string
	createdAt time.Time
}

// Store is a bounded, concurrency-safe in-memory contract.Store.
type Store struct {
	mu             sync.Mutex
	records        map[recordKey]storedRecord
	maxEntries     int
	pendingTimeout time.Duration
	now            func() time.Time
}

var _ contract.Store[Claim] = (*Store)(nil)

// New returns an empty in-memory store.
func New(opts Options) *Store {
	if opts.MaxEntries <= 0 {
		opts.MaxEntries = DefaultMaxEntries
	}
	if opts.PendingTimeout <= 0 {
		opts.PendingTimeout = DefaultPendingTimeout
	}

	return &Store{
		records:        make(map[recordKey]storedRecord),
		maxEntries:     opts.MaxEntries,
		pendingTimeout: opts.PendingTimeout,
		now:            time.Now,
	}
}

// Reserve claims (key, owner, route) for a new request and returns a Claim
// when the caller owns it, or the existing Record when another attempt holds
// it. A pending record older than PendingTimeout is taken over.
func (s *Store) Reserve(
	_ context.Context, key, owner, route, requestHash string,
) (Claim, *contract.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rk := recordKey{key: key, owner: owner, route: route}
	now := s.now()
	if existing, ok := s.records[rk]; ok {
		expiredPending := existing.record.Status == contract.StatusPending &&
			now.Sub(existing.createdAt) > s.pendingTimeout
		if !expiredPending {
			rec := cloneRecord(existing.record)

			return Claim{}, &rec, nil
		}
	} else if len(s.records) >= s.maxEntries {
		s.evictOneLocked()
	}

	claim := Claim{key: key, owner: owner, route: route, token: rand.Text()}
	s.records[rk] = storedRecord{
		record: contract.Record{
			Status:      contract.StatusPending,
			RequestHash: requestHash,
		},
		token:     claim.token,
		createdAt: now,
	}

	return claim, nil, nil
}

// Complete stores the response for claim, returning ErrLostClaim when the
// claim no longer owns its pending key.
func (s *Store) Complete(
	_ context.Context, claim Claim, status int, contentType string, body []byte,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	rk := recordKey{key: claim.key, owner: claim.owner, route: claim.route}
	existing, ok := s.records[rk]
	if !ok || existing.token != claim.token || existing.record.Status != contract.StatusPending {
		return contract.ErrLostClaim
	}
	existing.record.Status = contract.StatusCompleted
	existing.record.ResponseStatus = status
	existing.record.ResponseContentType = contentType
	existing.record.ResponseBody = append([]byte(nil), body...)
	s.records[rk] = existing

	return nil
}

// Release drops a pending claim, returning ErrLostClaim when it no longer owns
// the key.
func (s *Store) Release(_ context.Context, claim Claim) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	rk := recordKey{key: claim.key, owner: claim.owner, route: claim.route}
	existing, ok := s.records[rk]
	if !ok || existing.token != claim.token || existing.record.Status != contract.StatusPending {
		return contract.ErrLostClaim
	}
	delete(s.records, rk)

	return nil
}

// evictOneLocked removes the oldest record so the map stays bounded. The
// caller must hold s.mu.
func (s *Store) evictOneLocked() {
	var (
		oldestKey recordKey
		oldest    time.Time
		found     bool
	)
	for key, rec := range s.records {
		if !found || rec.createdAt.Before(oldest) {
			oldestKey, oldest, found = key, rec.createdAt, true
		}
	}
	if found {
		delete(s.records, oldestKey)
	}
}

func cloneRecord(rec contract.Record) contract.Record {
	rec.ResponseBody = append([]byte(nil), rec.ResponseBody...)

	return rec
}
