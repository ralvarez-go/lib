package migrate_test

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // sql.Open("pgx", ...) driver
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/ralvarezdev/webpush/migrate"
)

const (
	containerImage    = "postgres:17-alpine"
	containerUser     = "testuser"
	containerPassword = "testpass"
	containerDatabase = "migrate_test"
)

// startDB launches a fresh, unmigrated Postgres container and returns an open
// *sql.DB against it. Unlike internal/testhelper, it does not apply webpush's
// schema up front — these tests exercise Up/Down/Version/Status themselves.
func startDB(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx,
		containerImage,
		tcpostgres.WithDatabase(containerDatabase),
		tcpostgres.WithUsername(containerUser),
		tcpostgres.WithPassword(containerPassword),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		if terminateErr := pgContainer.Terminate(context.Background()); terminateErr != nil {
			t.Errorf("terminate container: %v", terminateErr)
		}
	})

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("get connection string: %v", err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})

	return db
}

func tableExists(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()

	var exists bool
	err := db.QueryRowContext(
		t.Context(),
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)",
		table,
	).Scan(&exists)
	if err != nil {
		t.Fatalf("check table exists: %v", err)
	}
	return exists
}

func TestUpAppliesSchema(t *testing.T) {
	t.Parallel()
	db := startDB(t)
	ctx := context.Background()

	if err := migrate.Up(ctx, db); err != nil {
		t.Fatalf("Up: %v", err)
	}

	if !tableExists(t, db, "push_subscriptions") {
		t.Error("expected push_subscriptions table to exist after Up")
	}
}

func TestUpIsIdempotent(t *testing.T) {
	t.Parallel()
	db := startDB(t)
	ctx := context.Background()

	if err := migrate.Up(ctx, db); err != nil {
		t.Fatalf("first Up: %v", err)
	}
	firstVersion, err := migrate.Version(ctx, db)
	if err != nil {
		t.Fatalf("Version after first Up: %v", err)
	}

	if err = migrate.Up(ctx, db); err != nil {
		t.Fatalf("second Up: %v", err)
	}
	secondVersion, err := migrate.Version(ctx, db)
	if err != nil {
		t.Fatalf("Version after second Up: %v", err)
	}

	if firstVersion != secondVersion {
		t.Errorf("expected version to stay at %d after re-running Up, got %d", firstVersion, secondVersion)
	}
	if firstVersion == 0 {
		t.Error("expected non-zero version after Up")
	}
}

func TestDownRollsBackSchema(t *testing.T) {
	t.Parallel()
	db := startDB(t)
	ctx := context.Background()

	if err := migrate.Up(ctx, db); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if !tableExists(t, db, "push_subscriptions") {
		t.Fatal("expected push_subscriptions table to exist after Up")
	}

	if err := migrate.Down(ctx, db); err != nil {
		t.Fatalf("Down: %v", err)
	}

	if tableExists(t, db, "push_subscriptions") {
		t.Error("expected push_subscriptions table to be gone after Down")
	}

	version, err := migrate.Version(ctx, db)
	if err != nil {
		t.Fatalf("Version after Down: %v", err)
	}
	if version != 0 {
		t.Errorf("expected version 0 after rolling back the only migration, got %d", version)
	}
}

func TestVersionBeforeUp(t *testing.T) {
	t.Parallel()
	db := startDB(t)
	ctx := context.Background()

	version, err := migrate.Version(ctx, db)
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if version != 0 {
		t.Errorf("expected version 0 before any migration, got %d", version)
	}
}

func TestStatusReflectsAppliedState(t *testing.T) {
	t.Parallel()
	db := startDB(t)
	ctx := context.Background()

	before, err := migrate.Status(ctx, db)
	if err != nil {
		t.Fatalf("Status before Up: %v", err)
	}
	if len(before) == 0 {
		t.Fatal("expected at least one migration in status")
	}
	for _, m := range before {
		if !m.AppliedAt.IsZero() {
			t.Errorf("expected migration %s to be pending before Up, got applied at %v", m.Source.Path, m.AppliedAt)
		}
	}

	if err = migrate.Up(ctx, db); err != nil {
		t.Fatalf("Up: %v", err)
	}

	after, err := migrate.Status(ctx, db)
	if err != nil {
		t.Fatalf("Status after Up: %v", err)
	}
	for _, m := range after {
		if m.AppliedAt.IsZero() {
			t.Errorf("expected migration %s to be applied after Up", m.Source.Path)
		}
	}
}
