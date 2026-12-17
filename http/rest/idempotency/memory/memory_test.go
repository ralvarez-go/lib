package memory_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	contract "go.ralva.dev/lib/http/rest/idempotency"
	"go.ralva.dev/lib/http/rest/idempotency/memory"
)

func TestReserveCompleteReplay(t *testing.T) {
	t.Parallel()

	store := memory.New(memory.Options{})
	ctx := context.Background()
	claim, existing, err := store.Reserve(ctx, "k1", "owner", "PUT /x", "hash1")
	if err != nil || existing != nil {
		t.Fatalf("Reserve() = (%v, %v), want new claim", existing, err)
	}

	pending, existing, err := store.Reserve(ctx, "k1", "owner", "PUT /x", "hash1")
	if err != nil || pending != (memory.Claim{}) || existing == nil || existing.Status != contract.StatusPending ||
		existing.RequestHash != "hash1" {
		t.Fatalf("pending reserve = (%+v, %+v, %v)", pending, existing, err)
	}

	if err := store.Complete(ctx, claim, 200, "application/json", []byte("ok")); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	_, existing, err = store.Reserve(ctx, "k1", "owner", "PUT /x", "hash1")
	if err != nil || existing == nil || existing.Status != contract.StatusCompleted ||
		existing.ResponseStatus != 200 || string(existing.ResponseBody) != "ok" {
		t.Fatalf("completed reserve = (%+v, %v)", existing, err)
	}
	if err := store.Complete(ctx, claim, 200, "application/json", []byte("again")); !errors.Is(err, contract.ErrLostClaim) {
		t.Fatalf("second Complete err = %v, want ErrLostClaim", err)
	}
}

func TestReleaseAndPendingTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		store := memory.New(memory.Options{PendingTimeout: time.Nanosecond})
		claim, _, err := store.Reserve(ctx, "k1", "owner", "PUT /x", "h")
		if err != nil {
			t.Fatalf("Reserve: %v", err)
		}
		if err := store.Release(ctx, claim); err != nil {
			t.Fatalf("Release: %v", err)
		}
		if err := store.Release(ctx, claim); !errors.Is(err, contract.ErrLostClaim) {
			t.Fatalf("second Release err = %v, want ErrLostClaim", err)
		}

		_, _, err = store.Reserve(ctx, "k2", "owner", "PUT /x", "h")
		if err != nil {
			t.Fatalf("Reserve k2: %v", err)
		}
		// The store reads the clock through time.Now, which synctest fakes:
		// the sleep advances the pending window without waiting on the wall
		// clock.
		time.Sleep(2 * time.Nanosecond)
		newClaim, existing, err := store.Reserve(ctx, "k2", "owner", "PUT /x", "h")
		if err != nil || existing != nil || newClaim == (memory.Claim{}) {
			t.Fatalf("expired pending reserve = (%+v, %+v, %v)", newClaim, existing, err)
		}
	})
}
