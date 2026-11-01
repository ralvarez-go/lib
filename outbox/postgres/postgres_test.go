package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"go.ralvarez.dev/pgkit"
	"go.ralvarez.dev/pgkit/migrate"
	"go.ralvarez.dev/pgkit/pgtest"

	"go.ralvarez.dev/outbox"
	"go.ralvarez.dev/outbox/postgres"
	"go.ralvarez.dev/outbox/storetest"
)

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	return pgtest.NewPool(t, pgtest.Config{
		Migrate: func(ctx context.Context, dsn string) error {
			return migrate.UpDSN(ctx, dsn, migrate.Config{
				FS: postgres.Migrations, Dir: postgres.MigrationsDir, TableName: postgres.SchemaVersionTable,
			})
		},
	})
}

func truncate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	if _, err := pool.Exec(t.Context(), "TRUNCATE outbox_events"); err != nil {
		t.Fatal(err)
	}
}

func TestConformance(t *testing.T) { //nolint:paralleltest // one shared container, cases truncate between them
	pool := newPool(t)
	storetest.Run(t, func(t *testing.T) storetest.Fixture {
		t.Helper()

		truncate(t, pool)
		s := postgres.New(pgkit.NewContextDB(pool))

		return storetest.Fixture{Store: s, Writer: s, Tx: pgkit.NewTransactor(pool)}
	})
}

// Several relays claiming at once must never lease the same event twice.
func TestConcurrentClaimsNeverOverlap(t *testing.T) { //nolint:paralleltest // shares the table
	pool := newPool(t)
	store := postgres.New(pgkit.NewContextDB(pool))
	tx := pgkit.NewTransactor(pool)

	const total = 60
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for i := range total {
		e, err := outbox.NewEvent("t", fmt.Sprintf("agg-%d", i), nil, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.WithinTx(
			t.Context(),
			func(ctx context.Context) error { return store.Append(ctx, e) },
		); err != nil {
			t.Fatal(err)
		}
	}

	var (
		mu   sync.Mutex
		seen = map[string]int{}
		wg   sync.WaitGroup
	)
	for range 6 {
		wg.Go(func() {
			for {
				got, err := store.Claim(t.Context(), now, 7, time.Minute)
				if err != nil {
					t.Error(err)

					return
				}
				if len(got) == 0 {
					return
				}
				mu.Lock()
				for _, e := range got {
					seen[e.ID]++
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	if len(seen) != total {
		t.Fatalf("claimed %d distinct events, want %d", len(seen), total)
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("event %s was leased %d times", id, n)
		}
	}
}
