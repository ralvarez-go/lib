package idempotency_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ralvarezdev/pgkit/idempotency"
	"github.com/ralvarezdev/pgkit/pgtest"
)

func newStore(t *testing.T, cfg idempotency.Config) (*idempotency.Store, *pgxpool.Pool) {
	t.Helper()
	pool := pgtest.NewPool(t, pgtest.Config{
		Image: "postgres:18-alpine",
		Migrate: func(ctx context.Context, dsn string) error {
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				return err //nolint:wrapcheck // test setup
			}
			defer conn.Close(ctx)
			_, err = conn.Exec(ctx, idempotency.Schema)

			return err //nolint:wrapcheck // test setup
		},
	})

	return idempotency.New(pool, cfg), pool
}

func TestReserve_firstCallerOwnsTheKey(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{})
	claim, rec, err := s.Reserve(t.Context(), "k1", "u1", "POST /pay", "h1")
	if err != nil || rec != nil {
		t.Fatalf("first reserve: rec=%v err=%v", rec, err)
	}
	if claim.Key != "k1" {
		t.Fatalf("claim = %+v", claim)
	}
}

func TestReserve_pendingThenReplay(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{})
	ctx := t.Context()

	claim, _, err := s.Reserve(ctx, "k", "u", "r", "h")
	if err != nil {
		t.Fatal(err)
	}

	_, rec, err := s.Reserve(ctx, "k", "u", "r", "h")
	if err != nil || rec == nil || rec.Status != idempotency.StatusPending || rec.RequestHash != "h" {
		t.Fatalf("second reserve while in flight: rec=%+v err=%v", rec, err)
	}

	if err := s.Complete(ctx, claim, 201, "application/json", []byte(`{"id":1}`)); err != nil {
		t.Fatal(err)
	}

	_, rec, err = s.Reserve(ctx, "k", "u", "r", "h")
	if err != nil || rec == nil {
		t.Fatalf("replay reserve: rec=%v err=%v", rec, err)
	}
	if rec.Status != idempotency.StatusCompleted || rec.ResponseStatus != 201 ||
		rec.ResponseContentType != "application/json" || string(rec.ResponseBody) != `{"id":1}` {
		t.Fatalf("replayed record = %+v", rec)
	}
}

func TestReserve_reportsDifferentRequestHash(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{})
	if _, _, err := s.Reserve(t.Context(), "k", "u", "r", "hash-a"); err != nil {
		t.Fatal(err)
	}
	_, rec, err := s.Reserve(t.Context(), "k", "u", "r", "hash-b")
	if err != nil || rec == nil || rec.RequestHash != "hash-a" {
		t.Fatalf("rec=%+v err=%v; the stored hash must be returned so the caller can reject reuse", rec, err)
	}
}

func TestReserve_scopedByOwnerAndRoute(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{})
	for _, tc := range [][2]string{{"u1", "r1"}, {"u2", "r1"}, {"u1", "r2"}} {
		_, rec, err := s.Reserve(t.Context(), "same-key", tc[0], tc[1], "h")
		if err != nil || rec != nil {
			t.Fatalf("(%s,%s) should own its own key: rec=%v err=%v", tc[0], tc[1], rec, err)
		}
	}
}

func TestRelease_letsTheNextAttemptRunFresh(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{})
	ctx := t.Context()
	claim, _, _ := s.Reserve(ctx, "k", "u", "r", "h")
	if err := s.Release(ctx, claim); err != nil {
		t.Fatal(err)
	}
	if _, rec, err := s.Reserve(ctx, "k", "u", "r", "h"); err != nil || rec != nil {
		t.Fatalf("after release: rec=%v err=%v", rec, err)
	}
}

func TestComplete_secondCallLosesTheClaim(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{})
	ctx := t.Context()
	claim, _, _ := s.Reserve(ctx, "k", "u", "r", "h")
	if err := s.Complete(ctx, claim, 200, "text/plain", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Complete(ctx, claim, 500, "text/plain", nil); !errors.Is(err, idempotency.ErrLostClaim) {
		t.Fatalf("second Complete err = %v, want ErrLostClaim", err)
	}
	if err := s.Release(ctx, claim); !errors.Is(err, idempotency.ErrLostClaim) {
		t.Fatalf("Release after Complete err = %v, want ErrLostClaim (a completed response must not be deleted)", err)
	}
}

func TestReserve_abandonedPendingClaimIsTakenOver(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{PendingTimeout: 200 * time.Millisecond})
	ctx := t.Context()

	stale, _, _ := s.Reserve(ctx, "k", "u", "r", "h")

	if _, rec, _ := s.Reserve(ctx, "k", "u", "r", "h"); rec == nil {
		t.Fatal("a fresh pending claim must still block")
	}

	time.Sleep(400 * time.Millisecond)

	fresh, rec, err := s.Reserve(ctx, "k", "u", "r", "h")
	if err != nil || rec != nil {
		t.Fatalf("abandoned claim was not taken over: rec=%+v err=%v", rec, err)
	}

	// The slow original must not clobber the request that replaced it.
	if err := s.Complete(ctx, stale, 500, "text/plain", []byte("stale")); !errors.Is(err, idempotency.ErrLostClaim) {
		t.Fatalf("stale Complete err = %v, want ErrLostClaim", err)
	}
	if err := s.Complete(ctx, fresh, 200, "text/plain", []byte("fresh")); err != nil {
		t.Fatalf("fresh Complete: %v", err)
	}
	_, rec, _ = s.Reserve(ctx, "k", "u", "r", "h")
	if rec == nil || string(rec.ResponseBody) != "fresh" {
		t.Fatalf("stored record = %+v", rec)
	}
}

func TestReserve_completedRecordIsNeverTakenOver(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{PendingTimeout: 50 * time.Millisecond})
	claim, _, _ := s.Reserve(t.Context(), "k", "u", "r", "h")
	if err := s.Complete(t.Context(), claim, 200, "text/plain", []byte("done")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if _, rec, err := s.Reserve(
		t.Context(),
		"k",
		"u",
		"r",
		"h",
	); err != nil || rec == nil ||
		rec.Status != idempotency.StatusCompleted {
		t.Fatalf("completed record must survive the pending timeout: rec=%+v err=%v", rec, err)
	}
}

func TestReserve_concurrentCallersHaveOneOwner(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t, idempotency.Config{})
	const callers = 40

	var (
		owners atomic.Int32
		wg     sync.WaitGroup
	)
	for range callers {
		wg.Go(func() {
			_, rec, err := s.Reserve(t.Context(), "race", "u", "r", "h")
			if err != nil {
				t.Errorf("reserve: %v", err)

				return
			}
			if rec == nil {
				owners.Add(1)
			}
		})
	}
	wg.Wait()

	if got := owners.Load(); got != 1 {
		t.Fatalf("%d callers own the key, want exactly 1", got)
	}
}

func TestPruneExpired(t *testing.T) {
	t.Parallel()
	s, pool := newStore(t, idempotency.Config{})
	ctx := t.Context()
	_, _, _ = s.Reserve(ctx, "old", "u", "r", "h")
	_, _, _ = s.Reserve(ctx, "new", "u", "r", "h")
	if _, err := pool.Exec(
		ctx,
		`UPDATE idempotency_keys SET created_at = now() - interval '3 days' WHERE idempotency_key = 'old'`,
	); err != nil {
		t.Fatal(err)
	}

	n, err := s.PruneExpired(ctx, time.Now().Add(-48*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("pruned %d, err %v; want exactly the old record", n, err)
	}
	if _, rec, _ := s.Reserve(ctx, "new", "u", "r", "h"); rec == nil {
		t.Fatal("the recent record was pruned")
	}
}

func TestRunCleanup_prunesUntilCanceled(t *testing.T) {
	t.Parallel()
	s, pool := newStore(t, idempotency.Config{})
	ctx := t.Context()
	_, _, _ = s.Reserve(ctx, "old", "u", "r", "h")
	if _, err := pool.Exec(
		ctx,
		`UPDATE idempotency_keys SET created_at = now() - interval '3 days' WHERE idempotency_key = 'old'`,
	); err != nil {
		t.Fatal(err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.RunCleanup(runCtx, idempotency.CleanupConfig{TTL: 48 * time.Hour, Interval: 10 * time.Millisecond})
	}()

	deadline := time.After(10 * time.Second)
	for {
		var n int
		if err := pool.QueryRow(
			ctx, `SELECT count(*) FROM idempotency_keys WHERE idempotency_key = 'old'`,
		).Scan(&n); err != nil {
			cancel()
			<-done
			t.Fatalf("count: %v", err)
		}
		if n == 0 {
			break
		}
		select {
		case <-deadline:
			cancel()
			<-done
			t.Fatal("RunCleanup did not prune the expired record")
		case <-time.After(10 * time.Millisecond):
		}
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunCleanup did not stop after the context was canceled")
	}
}
