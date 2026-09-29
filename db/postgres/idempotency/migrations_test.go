package idempotency_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"github.com/ralvarezdev/pgkit/idempotency"
	"github.com/ralvarezdev/pgkit/migrate"
	"github.com/ralvarezdev/pgkit/pgtest"
)

func migrationConfig() migrate.Config {
	return migrate.Config{
		FS:        idempotency.Migrations,
		Dir:       idempotency.MigrationsDir,
		TableName: idempotency.MigrationsTable,
	}
}

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := pgtest.StartContainer(t, pgtest.Config{Image: "postgres:18-alpine"})
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func tableExists(t *testing.T, db *sql.DB) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(t.Context(),
		`SELECT to_regclass('public.idempotency_keys') IS NOT NULL`).Scan(&exists); err != nil {
		t.Fatal(err)
	}

	return exists
}

func TestSchema_isTheMigrationsUpSection(t *testing.T) {
	t.Parallel()
	if strings.Contains(idempotency.Schema, "goose") || strings.Contains(idempotency.Schema, "DROP") {
		t.Fatalf("Schema leaks migration annotations or the Down step:\n%s", idempotency.Schema)
	}
	if !strings.Contains(idempotency.Schema, "CREATE TABLE IF NOT EXISTS idempotency_keys") ||
		!strings.Contains(idempotency.Schema, "idempotency_keys_created_idx") {
		t.Fatalf("Schema is missing the table or its index:\n%s", idempotency.Schema)
	}
}

func TestMigrations_upCreatesTheTableAndIsRepeatable(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()

	if err := migrate.Up(ctx, db, migrationConfig()); err != nil {
		t.Fatalf("up: %v", err)
	}
	if !tableExists(t, db) {
		t.Fatal("idempotency_keys missing after Up")
	}
	if err := migrate.Up(ctx, db, migrationConfig()); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if v, err := migrate.Version(ctx, db, migrationConfig()); err != nil || v != 1 {
		t.Fatalf("version = (%d, %v), want (1, nil)", v, err)
	}
}

func TestMigrations_upOverATableCreatedFromSchema(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, idempotency.Schema); err != nil {
		t.Fatalf("apply Schema: %v", err)
	}
	if err := migrate.Up(ctx, db, migrationConfig()); err != nil {
		t.Fatalf("up over an existing table: %v", err)
	}
	if !tableExists(t, db) {
		t.Fatal("table vanished")
	}
}

func TestMigrations_downDropsTheTable(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()

	if err := migrate.Up(ctx, db, migrationConfig()); err != nil {
		t.Fatalf("up: %v", err)
	}
	if err := migrate.Down(ctx, db, migrationConfig()); err != nil {
		t.Fatalf("down: %v", err)
	}
	if tableExists(t, db) {
		t.Fatal("idempotency_keys still present after Down")
	}
}
