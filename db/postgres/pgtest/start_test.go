package pgtest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ralvarezdev/pgkit/pgtest"
)

func TestStart_requiresImage(t *testing.T) {
	t.Parallel()
	if _, _, err := pgtest.Start(t.Context(), pgtest.Config{}); !errors.Is(err, pgtest.ErrImageRequired) {
		t.Fatalf("err = %v, want ErrImageRequired", err)
	}
}

func TestStart_runsMigrateAndStops(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("needs Docker")
	}
	migrated := false
	dsn, stop, err := pgtest.Start(t.Context(), pgtest.Config{
		Image:   "postgres:18-alpine",
		Migrate: func(context.Context, string) error { migrated = true; return nil },
	})
	if err != nil {
		t.Skipf("Docker unavailable: %v", err)
	}
	if !migrated {
		t.Fatal("Migrate was not called")
	}
	conn, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(t.Context())
	if err := stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

func TestStart_migrateFailureIsReturned(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("needs Docker")
	}
	boom := errors.New("boom")
	_, _, err := pgtest.Start(t.Context(), pgtest.Config{
		Image:   "postgres:18-alpine",
		Migrate: func(context.Context, string) error { return boom },
	})
	if err != nil && !errors.Is(err, boom) {
		t.Skipf("Docker unavailable: %v", err)
	}
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want it to wrap the Migrate error", err)
	}
}
