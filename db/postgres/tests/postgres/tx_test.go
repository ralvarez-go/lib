package postgres_test

import (
	"context"
	"errors"
	"testing"

	postgres "go.ralva.dev/lib/db/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"go.ralva.dev/lib/db/postgres/pgtest"
)

func txPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	return pgtest.NewPool(t, pgtest.Config{
		Image: "postgres:18-alpine",
		Migrate: func(ctx context.Context, dsn string) error {
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				return err //nolint:wrapcheck // test setup
			}
			defer conn.Close(ctx)

			_, err = conn.Exec(ctx, `CREATE TABLE t (v int)`)

			return err //nolint:wrapcheck // test setup
		},
	})
}

func count(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM t`).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func TestRunInTx_commits(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	err := postgres.RunInTx(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO t VALUES (1)`)

		return err //nolint:wrapcheck // test
	})
	if err != nil || count(t, pool) != 1 {
		t.Fatalf("err=%v count=%d, want committed row", err, count(t, pool))
	}
}

func TestRunInTx_rollsBackOnError(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	boom := errors.New("boom")
	err := postgres.RunInTx(t.Context(), pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `INSERT INTO t VALUES (1)`); err != nil {
			return err //nolint:wrapcheck // test
		}

		return boom
	})
	if !errors.Is(err, boom) || count(t, pool) != 0 {
		t.Fatalf("err=%v count=%d, want the fn error and no rows", err, count(t, pool))
	}
}

func TestRunInTx_rollsBackOnPanic(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		_ = postgres.RunInTx(t.Context(), pool, func(tx pgx.Tx) error {
			_, _ = tx.Exec(t.Context(), `INSERT INTO t VALUES (1)`)
			panic("kaboom")
		})
	}()
	if count(t, pool) != 0 {
		t.Fatal("row survived a panic")
	}
}

func TestRunInTx_rollsBackWhenContextCancelled(t *testing.T) {
	t.Parallel()
	pool := txPool(t)
	ctx, cancel := context.WithCancel(t.Context())
	err := postgres.RunInTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO t VALUES (1)`); err != nil {
			return err //nolint:wrapcheck // test
		}
		cancel()

		return ctx.Err()
	})
	if err == nil {
		t.Fatal("expected the cancellation error")
	}
	if count(t, pool) != 0 {
		t.Fatal("row survived a cancelled transaction")
	}
}
