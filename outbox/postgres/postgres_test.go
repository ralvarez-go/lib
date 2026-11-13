package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	pgdb "go.ralva.dev/lib/db/postgres"
	"go.ralva.dev/lib/db/postgres/migrate"
	"go.ralva.dev/lib/db/postgres/pgtest"

	"go.ralva.dev/lib/outbox"
	"go.ralva.dev/lib/outbox/postgres"
	"go.ralva.dev/lib/outbox/storetest"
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
		s := postgres.New(pgdb.NewContextDB(pool))

		return storetest.Fixture{Store: s, Writer: s, Tx: pgdb.NewTransactor(pool)}
	})
}

// Several relays claiming at once must never lease the same event twice.
func TestConcurrentClaimsNeverOverlap(t *testing.T) { //nolint:paralleltest // shares the table
	pool := newPool(t)
	store := postgres.New(pgdb.NewContextDB(pool))
	tx := pgdb.NewTransactor(pool)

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

func TestQueueConformance(t *testing.T) { //nolint:paralleltest // one shared container, cases truncate between them
	pool := newPool(t)
	storetest.RunQueue(t, func(t *testing.T) storetest.QueueFixture {
		t.Helper()
		if _, err := pool.Exec(t.Context(), "TRUNCATE outbox_jobs CASCADE"); err != nil {
			t.Fatal(err)
		}
		tx := pgdb.NewTransactor(pool)
		q := postgres.NewQueue(pgdb.NewContextDB(pool), tx)

		return storetest.QueueFixture{Queue: q, Producer: q, Tx: tx}
	})
}

// An attempt's record is written with its outcome, and the job's settlement is atomic with it.
func TestQueueWritesTheAttemptRecords(t *testing.T) { //nolint:paralleltest // shares the table
	pool := newPool(t)
	tx := pgdb.NewTransactor(pool)
	q := postgres.NewQueue(pgdb.NewContextDB(pool), tx)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	if err := tx.WithinTx(t.Context(), func(ctx context.Context) error {
		return q.Put(ctx, outbox.Job{ID: "j1", Topic: "email", Payload: []byte("p")})
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Claim(t.Context(), now, "", 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := q.Reschedule(
		t.Context(),
		"j1",
		1,
		now.Add(time.Hour),
		outbox.Record{StartedAt: now, Took: 2 * time.Second, Reason: "smtp_timeout"},
	); err != nil {
		t.Fatal(err)
	}
	if err := q.Finish(
		t.Context(),
		"j1",
		outbox.Done,
		2,
		outbox.Record{StartedAt: now, Took: time.Second},
	); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(
		t.Context(),
		"SELECT n, outcome, reason, extract(epoch FROM took) FROM outbox_job_attempts WHERE job_id = 'j1' ORDER BY n",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var (
			n               int
			outcome, reason string
			took            float64
		)
		if err := rows.Scan(&n, &outcome, &reason, &took); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d %s %q %.0fs", n, outcome, reason, took))
	}
	want := []string{`1 rescheduled "smtp_timeout" 2s`, `2 done "" 1s`}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("attempt rows = %v, want %v", got, want)
	}
}
