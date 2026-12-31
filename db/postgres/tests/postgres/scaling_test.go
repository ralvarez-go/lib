package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	postgres "go.ralva.dev/lib/db/postgres"
	"go.ralva.dev/lib/db/postgres/pgtest"
)

func scalingPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	return pgtest.NewPool(t, pgtest.Config{Image: "postgres:18-alpine"})
}

func TestOpenPool_appliesQueryExecModeAndCache(t *testing.T) {
	t.Parallel()
	base := scalingPool(t)
	dsn := base.Config().ConnString()

	pool, err := postgres.OpenPool(t.Context(), postgres.PoolConfig{
		DSN:                    dsn,
		MaxConns:               3,
		QueryExecMode:          pgx.QueryExecModeExec,
		StatementCacheCapacity: 64,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	got := pool.Config()
	if got.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeExec {
		t.Errorf("DefaultQueryExecMode = %v, want %v", got.ConnConfig.DefaultQueryExecMode, pgx.QueryExecModeExec)
	}
	if got.ConnConfig.StatementCacheCapacity != 64 {
		t.Errorf("StatementCacheCapacity = %d, want 64", got.ConnConfig.StatementCacheCapacity)
	}
	if got.MaxConns != 3 {
		t.Errorf("MaxConns = %d, want 3", got.MaxConns)
	}

	defaults, err := postgres.OpenPool(t.Context(), postgres.PoolConfig{DSN: dsn})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(defaults.Close)
	if gotDefault := defaults.Config().ConnConfig.DefaultQueryExecMode; gotDefault != pgx.QueryExecModeCacheStatement {
		t.Errorf("default DefaultQueryExecMode = %v, want %v", gotDefault, pgx.QueryExecModeCacheStatement)
	}
}

func TestCopyRows_batchesAndCounts(t *testing.T) {
	t.Parallel()
	pool := scalingPool(t)
	if _, err := pool.Exec(t.Context(), `CREATE TABLE copy_rows (id int, name text)`); err != nil {
		t.Fatal(err)
	}

	type row struct {
		ID   int
		Name string
	}
	rows := make([]row, 2500)
	for i := range rows {
		rows[i] = row{ID: i, Name: "row"}
	}
	values := func(r row) ([]any, error) {
		return []any{r.ID, r.Name}, nil
	}

	n, err := postgres.CopyRows(
		t.Context(),
		pool,
		pgx.Identifier{"copy_rows"},
		[]string{"id", "name"},
		rows,
		1000,
		values,
	)
	if err != nil {
		t.Fatal(err)
	}
	if n != int64(len(rows)) {
		t.Errorf("CopyRows = %d, want %d", n, len(rows))
	}
	var count int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM copy_rows`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != len(rows) {
		t.Errorf("row count = %d, want %d", count, len(rows))
	}

	if n, err := postgres.CopyRows(
		t.Context(),
		pool,
		pgx.Identifier{"copy_rows"},
		[]string{"id", "name"},
		[]row{},
		0,
		values,
	); err != nil ||
		n != 0 {
		t.Errorf("empty CopyRows = (%d, %v), want (0, nil)", n, err)
	}
	if _, err := postgres.CopyRows(
		t.Context(),
		pool,
		pgx.Identifier{"copy_rows"},
		[]string{"id", "name"},
		rows[:1],
		-1,
		values,
	); err == nil {
		t.Error("negative batch size returned nil error")
	}
}

func TestOpenReadPool_routesAndFallsBack(t *testing.T) {
	t.Parallel()
	primary := scalingPool(t)
	dsn := primary.Config().ConnString()

	noReplica, err := postgres.OpenReadPool(t.Context(), postgres.ReadPoolConfig{Primary: primary})
	if err != nil {
		t.Fatal(err)
	}
	if noReplica.Read(t.Context()) != primary || noReplica.Replica() != nil {
		t.Error("ReadPool without a replica did not route to the primary")
	}

	lag := time.Second
	pool, err := postgres.OpenReadPool(t.Context(), postgres.ReadPoolConfig{
		Primary: primary,
		Replica: postgres.PoolConfig{DSN: dsn, MaxConns: 2},
		MaxLag:  2 * time.Second,
		Lag: func(context.Context, *pgxpool.Pool) (time.Duration, error) {
			return lag, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if pool.Replica() == nil || pool.Replica() == primary {
		t.Fatal("replica pool was not opened separately")
	}
	if pool.Read(t.Context()) != pool.Replica() {
		t.Error("Read did not use the replica while within MaxLag")
	}

	lag = 3 * time.Second
	if pool.Read(t.Context()) != primary {
		t.Error("Read did not fall back to the primary when lag exceeded MaxLag")
	}

	failing, err := postgres.OpenReadPool(t.Context(), postgres.ReadPoolConfig{
		Primary: primary,
		Replica: postgres.PoolConfig{DSN: dsn},
		MaxLag:  time.Second,
		Lag: func(context.Context, *pgxpool.Pool) (time.Duration, error) {
			return 0, errors.New("lag query failed")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(failing.Close)
	if failing.Read(t.Context()) != primary {
		t.Error("Read did not fall back to the primary when the lag hook failed")
	}

	defaultLag, err := postgres.OpenReadPool(t.Context(), postgres.ReadPoolConfig{
		Primary: primary,
		Replica: postgres.PoolConfig{DSN: dsn},
		MaxLag:  time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(defaultLag.Close)
	if defaultLag.Read(t.Context()) != primary {
		t.Error("Read did not fall back on an unknown default replica lag")
	}

	if _, err := postgres.OpenReadPool(t.Context(), postgres.ReadPoolConfig{}); err == nil {
		t.Error("OpenReadPool accepted a nil primary")
	}
	if _, err := postgres.OpenReadPool(
		t.Context(),
		postgres.ReadPoolConfig{Primary: primary, MaxLag: -time.Second},
	); err == nil {
		t.Error("OpenReadPool accepted a negative MaxLag")
	}
}

func TestReplicaLag_unknownOnPrimary(t *testing.T) {
	t.Parallel()
	pool := scalingPool(t)

	if _, err := postgres.ReplicaLag(t.Context(), pool); !errors.Is(err, postgres.ErrReplicaLagUnknown) {
		t.Errorf("ReplicaLag on a non-replica = %v, want %v", err, postgres.ErrReplicaLagUnknown)
	}
}
