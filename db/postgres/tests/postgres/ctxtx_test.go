package postgres_test

import (
	"context"
	"errors"
	"testing"

	postgres "go.ralva.dev/lib/db/postgres"
)

func insert(ctx context.Context, t *testing.T, db postgres.DBTX, v int) {
	t.Helper()
	if _, err := db.Exec(ctx, `INSERT INTO t VALUES ($1)`, v); err != nil {
		t.Fatal(err)
	}
}

func TestTransactor_commitsWritesOfEveryStoreOverContextDB(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	db := postgres.NewContextDB(pool)
	tr := postgres.NewTransactor(pool)

	err := tr.WithinTx(t.Context(), func(ctx context.Context) error {
		insert(ctx, t, db, 1)
		insert(ctx, t, db, 2)            // a second "store" over the same ContextDB joins the transaction
		if n := count(t, pool); n != 0 { //nolint:contextcheck // reads on the pool on purpose, outside the transaction
			t.Errorf("rows visible before commit = %d, want 0", n)
		}

		return nil
	})
	if err != nil || count(t, pool) != 2 {
		t.Fatalf("err=%v count=%d, want 2 committed rows", err, count(t, pool))
	}
}

func TestTransactor_rollsBackEveryWriteOnError(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	db := postgres.NewContextDB(pool)
	tr := postgres.NewTransactor(pool)
	boom := errors.New("boom")

	err := tr.WithinTx(t.Context(), func(ctx context.Context) error {
		insert(ctx, t, db, 1)
		insert(ctx, t, db, 2)

		return boom
	})
	if !errors.Is(err, boom) || count(t, pool) != 0 {
		t.Fatalf("err=%v count=%d, want boom and nothing committed", err, count(t, pool))
	}
}

func TestTransactor_nestedCallJoinsTheOuterTransaction(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	db := postgres.NewContextDB(pool)
	tr := postgres.NewTransactor(pool)
	boom := errors.New("boom")

	err := tr.WithinTx(t.Context(), func(ctx context.Context) error {
		if err := tr.WithinTx(ctx, func(ctx context.Context) error {
			insert(ctx, t, db, 1)

			return nil
		}); err != nil {
			return err //nolint:wrapcheck // test
		}

		return boom // the outer rolls back what the inner "committed"
	})
	if !errors.Is(err, boom) || count(t, pool) != 0 {
		t.Fatalf("err=%v count=%d, want the inner write rolled back with the outer", err, count(t, pool))
	}
}

func TestContextDB_usesThePoolOutsideATransaction(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	db := postgres.NewContextDB(pool)

	insert(t.Context(), t, db, 1)
	if n := count(t, pool); n != 1 {
		t.Fatalf("count = %d, want the write committed on the pool", n)
	}
	if _, ok := postgres.TxFromContext(t.Context()); ok {
		t.Error("a bare context carries a transaction")
	}
}

func TestTransactor_rollsBackOnPanic(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	db := postgres.NewContextDB(pool)
	tr := postgres.NewTransactor(pool)

	func() {
		defer func() { _ = recover() }()
		_ = tr.WithinTx(t.Context(), func(ctx context.Context) error {
			insert(ctx, t, db, 1)
			panic("boom")
		})
	}()
	if n := count(t, pool); n != 0 {
		t.Fatalf("count = %d after a panic, want 0", n)
	}
}
