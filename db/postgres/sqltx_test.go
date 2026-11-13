package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	postgres "go.ralva.dev/lib/db/postgres"

	"go.ralva.dev/lib/db/postgres/pgtest"
)

func sqlTxDB(t *testing.T) *sql.DB {
	t.Helper()
	db := pgtest.NewDB(t, pgtest.Config{})
	if _, err := db.ExecContext(t.Context(), `CREATE TABLE t (v int)`); err != nil {
		t.Fatal(err)
	}

	return db
}

func sqlCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM t`).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func TestRunInSQLTx_commits(t *testing.T) {
	t.Parallel()
	db := sqlTxDB(t)
	err := postgres.RunInSQLTx(t.Context(), db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO t VALUES (1)`)

		return err //nolint:wrapcheck // test
	})
	if n := sqlCount(t, db); err != nil || n != 1 {
		t.Fatalf("err=%v count=%d, want committed row", err, n)
	}
}

func TestRunInSQLTx_rollsBackOnError(t *testing.T) {
	t.Parallel()
	db := sqlTxDB(t)
	boom := errors.New("boom")
	err := postgres.RunInSQLTx(t.Context(), db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(t.Context(), `INSERT INTO t VALUES (1)`); err != nil {
			return err //nolint:wrapcheck // test
		}

		return boom
	})
	if n := sqlCount(t, db); !errors.Is(err, boom) || n != 0 {
		t.Fatalf("err=%v count=%d, want the fn error and no rows", err, n)
	}
}

func TestRunInSQLTx_rollsBackOnPanic(t *testing.T) {
	t.Parallel()
	db := sqlTxDB(t)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		_ = postgres.RunInSQLTx(t.Context(), db, func(tx *sql.Tx) error {
			_, _ = tx.ExecContext(t.Context(), `INSERT INTO t VALUES (1)`)
			panic("kaboom")
		})
	}()
	if sqlCount(t, db) != 0 {
		t.Fatal("row survived a panic")
	}
}

func TestRunInSQLTx_rollsBackWhenContextCancelled(t *testing.T) {
	t.Parallel()
	db := sqlTxDB(t)
	ctx, cancel := context.WithCancel(t.Context())
	err := postgres.RunInSQLTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO t VALUES (1)`); err != nil {
			return err //nolint:wrapcheck // test
		}
		cancel()

		return ctx.Err()
	})
	if err == nil {
		t.Fatal("expected the cancellation error")
	}
	if sqlCount(t, db) != 0 {
		t.Fatal("row survived a cancelled transaction")
	}
}
