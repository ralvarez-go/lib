package idempotency_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/ralvarezdev/restkit/idempotency"
)

// Compile-time check that memStore satisfies the Store contract.
var _ idempotency.Store[memClaim] = (*memStore)(nil)

type memClaim struct{ key string }

// memStore is a minimal in-memory Store used to exercise the contract.
type memStore struct {
	recs map[string]*idempotency.Record
}

func (s *memStore) Reserve(_ context.Context, key, owner, route, hash string) (memClaim, *idempotency.Record, error) {
	id := owner + "|" + route + "|" + key
	if r, ok := s.recs[id]; ok {
		return memClaim{}, r, nil
	}
	s.recs[id] = &idempotency.Record{Status: idempotency.StatusPending, RequestHash: hash}

	return memClaim{key: id}, nil, nil
}

func (s *memStore) Complete(_ context.Context, c memClaim, status int, ct string, body []byte) error {
	r, ok := s.recs[c.key]
	if !ok || r.Status != idempotency.StatusPending {
		return fmt.Errorf("complete: %w", idempotency.ErrLostClaim)
	}
	r.Status, r.ResponseStatus, r.ResponseContentType, r.ResponseBody = idempotency.StatusCompleted, status, ct, body

	return nil
}

func (s *memStore) Release(_ context.Context, c memClaim) error {
	r, ok := s.recs[c.key]
	if !ok || r.Status != idempotency.StatusPending {
		return fmt.Errorf("release: %w", idempotency.ErrLostClaim)
	}
	delete(s.recs, c.key)

	return nil
}

func TestStatusValues(t *testing.T) {
	t.Parallel()

	if idempotency.StatusPending != "pending" || idempotency.StatusCompleted != "completed" {
		t.Fatalf("status wire values changed: %q %q", idempotency.StatusPending, idempotency.StatusCompleted)
	}
}

func TestErrLostClaim_wrapped(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("ctx: %w", idempotency.ErrLostClaim)
	if !errors.Is(err, idempotency.ErrLostClaim) {
		t.Fatal("errors.Is must match a wrapped ErrLostClaim")
	}
}

func TestStoreContract(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := &memStore{recs: map[string]*idempotency.Record{}}

	claim, rec, err := s.Reserve(ctx, "k", "u", "POST /x", "h1")
	if err != nil || rec != nil {
		t.Fatalf("first Reserve: rec=%v err=%v, want owner", rec, err)
	}
	_, rec, _ = s.Reserve(ctx, "k", "u", "POST /x", "h1")
	if rec == nil || rec.Status != idempotency.StatusPending {
		t.Fatalf("second Reserve = %+v, want pending record", rec)
	}
	if err := s.Complete(ctx, claim, 201, "application/json", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	_, rec, _ = s.Reserve(ctx, "k", "u", "POST /x", "h1")
	if rec == nil || rec.Status != idempotency.StatusCompleted || rec.ResponseStatus != 201 ||
		string(rec.ResponseBody) != "{}" {
		t.Fatalf("replay record = %+v", rec)
	}
	if err := s.Complete(ctx, claim, 200, "", nil); !errors.Is(err, idempotency.ErrLostClaim) {
		t.Fatalf("Complete twice = %v, want ErrLostClaim", err)
	}
	if err := s.Release(ctx, claim); !errors.Is(err, idempotency.ErrLostClaim) {
		t.Fatalf("Release after complete = %v, want ErrLostClaim", err)
	}

	c2, _, _ := s.Reserve(ctx, "k2", "u", "POST /x", "h")
	if err := s.Release(ctx, c2); err != nil {
		t.Fatal(err)
	}
	if c3, rec, _ := s.Reserve(ctx, "k2", "u", "POST /x", "h"); rec != nil || c3.key == "" {
		t.Fatal("Reserve after Release must own the key again")
	}
}
