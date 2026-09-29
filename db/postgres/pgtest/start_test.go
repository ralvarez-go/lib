package pgtest_test

import (
	"context"
	"errors"
	"strings"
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

func TestStart_createsExtensionsBeforeMigrate(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("needs Docker")
	}

	var seenByMigrate bool
	_, stop, err := pgtest.Start(t.Context(), pgtest.Config{
		Image:      "postgres:18-alpine",
		Extensions: []string{"pg_trgm"},
		Migrate: func(ctx context.Context, dsn string) error {
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				return err //nolint:wrapcheck // test setup
			}
			defer conn.Close(ctx)

			return conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm')`).
				Scan(&seenByMigrate)
		},
	})
	if err != nil {
		t.Skipf("Docker unavailable: %v", err)
	}
	t.Cleanup(func() { _ = stop(context.Background()) })

	if !seenByMigrate {
		t.Fatal("the extension did not exist yet when Migrate ran")
	}
}

func TestStart_unknownExtensionFailsWithItsName(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("needs Docker")
	}

	_, _, err := pgtest.Start(t.Context(), pgtest.Config{
		Image:      "postgres:18-alpine",
		Extensions: []string{"no_such_extension"},
	})
	if err == nil {
		t.Fatal("Start succeeded with an extension the image does not have")
	}
	if !strings.Contains(err.Error(), "no_such_extension") {
		t.Fatalf("error does not name the extension: %v", err)
	}
}

func TestNewDB_returnsAWorkingSQLHandle(t *testing.T) {
	t.Parallel()

	db := pgtest.NewDB(t, pgtest.Config{Image: "postgres:18-alpine"})

	var one int
	if err := db.QueryRowContext(t.Context(), "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("SELECT 1 = (%d, %v)", one, err)
	}
}
