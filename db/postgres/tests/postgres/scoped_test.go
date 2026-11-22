package postgres_test

import (
	"context"
	"errors"
	"testing"

	postgres "go.ralva.dev/lib/db/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type poolKey struct{}

// noBatch exposes only the DBTX methods of its pool, hiding SendBatch.
type noBatch struct{ postgres.DBTX }

func withPool(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, poolKey{}, id)
}

func poolSetting(ctx context.Context) (name, value string, ok bool) {
	id, ok := ctx.Value(poolKey{}).(string)

	return "app.pool_id", id, ok
}

// rlsPool returns a pool whose connections run as a role that row-level security
// applies to (the container's login role is a superuser, which it never does),
// over a table with a policy on current_setting('app.pool_id').
func rlsPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin := txPool(t)
	for _, stmt := range []string{
		`CREATE ROLE rls_app NOLOGIN`,
		`CREATE TABLE docs (pool_id text NOT NULL, body text NOT NULL)`,
		`ALTER TABLE docs ENABLE ROW LEVEL SECURITY`,
		`CREATE POLICY by_pool ON docs USING (pool_id = current_setting('app.pool_id', true))
		   WITH CHECK (pool_id = current_setting('app.pool_id', true))`,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON docs TO rls_app`,
	} {
		if _, err := admin.Exec(t.Context(), stmt); err != nil {
			t.Fatalf("%.40s: %v", stmt, err)
		}
	}
	cfg := admin.Config().Copy()
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, `SET ROLE rls_app`)

		return err //nolint:wrapcheck // test setup
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	return pool
}

func bodies(ctx context.Context, t *testing.T, db postgres.DBTX) []string {
	t.Helper()
	rows, err := db.Query(ctx, `SELECT body FROM docs ORDER BY body`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return out
}

func TestContextDB_settingScopesACallOutsideATransaction(t *testing.T) {
	t.Parallel()
	pool := rlsPool(t)
	db := postgres.NewContextDB(pool, poolSetting)
	a, b := withPool(t.Context(), "a"), withPool(t.Context(), "b")

	for ctx, body := range map[context.Context]string{a: "from-a", b: "from-b"} {
		if _, err := db.Exec(ctx, `INSERT INTO docs VALUES ($1, $2)`, ctx.Value(poolKey{}), body); err != nil {
			t.Fatalf("insert %s: %v", body, err)
		}
	}
	if got := bodies(a, t, db); len(got) != 1 || got[0] != "from-a" {
		t.Errorf("pool a sees %v, want [from-a]", got)
	}
	if got := bodies(t.Context(), t, db); len(got) != 0 {
		t.Errorf("a call with no pool sees %v, want nothing (the policy fails closed)", got)
	}
	var body string
	if err := db.QueryRow(b, `SELECT body FROM docs`).Scan(&body); err != nil || body != "from-b" {
		t.Errorf("QueryRow in pool b = %q, %v; want from-b", body, err)
	}
	if err := db.QueryRow(a, `SELECT body FROM docs WHERE body = 'from-b'`).
		Scan(&body); !errors.Is(
		err,
		pgx.ErrNoRows,
	) {
		t.Errorf("QueryRow for another pool's row = %v, want pgx.ErrNoRows", err)
	}
	if _, err := db.Exec(a, `INSERT INTO docs VALUES ('b', 'forged')`); err == nil {
		t.Error("pool a inserted a row for pool b, want the WITH CHECK to refuse it")
	}
}

func TestContextDB_settingDoesNotLeakToThePool(t *testing.T) {
	t.Parallel()
	pool := rlsPool(t)
	db := postgres.NewContextDB(pool, poolSetting)
	if _, err := db.Exec(withPool(t.Context(), "a"), `INSERT INTO docs VALUES ('a', 'x')`); err != nil {
		t.Fatal(err)
	}
	for range 5 { // several acquires, so a leaked session value would be seen
		var v string
		if err := pool.QueryRow(t.Context(), `SELECT coalesce(current_setting('app.pool_id', true), '')`).
			Scan(&v); err != nil ||
			v != "" {
			t.Fatalf("a bare pool query sees app.pool_id=%q (%v), want it unset", v, err)
		}
	}
}

func TestTransactor_settingAppliesToEveryStatementInTheTransaction(t *testing.T) {
	t.Parallel()
	pool := rlsPool(t)
	db := postgres.NewContextDB(pool, poolSetting)
	tr := postgres.NewTransactor(pool, poolSetting)
	a := withPool(t.Context(), "a")

	err := tr.WithinTx(a, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `INSERT INTO docs VALUES ('a', 'one')`); err != nil {
			return err //nolint:wrapcheck // test
		}
		if got := bodies(ctx, t, db); len(got) != 1 {
			t.Errorf("inside the transaction pool a sees %v, want [one]", got)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := bodies(a, t, db); len(got) != 1 || got[0] != "one" {
		t.Errorf("after commit pool a sees %v, want [one]", got)
	}
}

func TestContextDB_settingNeedsABatchSender(t *testing.T) {
	t.Parallel()
	db := postgres.NewContextDB(noBatch{rlsPool(t)}, poolSetting)

	if _, err := db.Exec(withPool(t.Context(), "a"), `SELECT 1`); !errors.Is(err, postgres.ErrNoBatchSender) {
		t.Errorf("Exec = %v, want postgres.ErrNoBatchSender", err)
	}
}
