// Package testhelper starts an ephemeral Postgres container for webpush's
// integration tests via testcontainers-go, applies webpush's schema, and
// hands back a ready-to-use connection pool. No external database or manual
// docker compose step is required to run the tests.
package testhelper

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // sql.Open("pgx", ...) driver
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/ralvarezdev/webpush/migrate"
)

const (
	// DBOperationTimeout is the maximum time to wait for database operations (truncate, acquire).
	DBOperationTimeout = 5 * time.Second

	containerImage    = "postgres:17-alpine"
	containerUser     = "testuser"
	containerPassword = "testpass"
	containerDatabase = "webpush_test"
)

// Container wraps a running Postgres test container and its connection pool.
type Container struct {
	pool      *pgxpool.Pool
	container *tcpostgres.PostgresContainer
}

// StartContainer launches a Postgres container, applies webpush's schema via
// migrate.Up, and returns a Container ready for tests. Call Close (typically
// from TestMain after m.Run()) to tear it down.
func StartContainer(ctx context.Context) (*Container, error) {
	pgContainer, err := tcpostgres.Run(ctx,
		containerImage,
		tcpostgres.WithDatabase(containerDatabase),
		tcpostgres.WithUsername(containerUser),
		tcpostgres.WithPassword(containerPassword),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, fmt.Errorf("start postgres container: %w", err)
	}

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, fmt.Errorf("get connection string: %w", err)
	}

	if migrateErr := applyMigrations(ctx, dsn); migrateErr != nil {
		return nil, migrateErr
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	return &Container{pool: pool, container: pgContainer}, nil
}

func applyMigrations(ctx context.Context, dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer db.Close()

	if err := migrate.Up(ctx, db); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// Pool returns the connection pool for the running container.
func (c *Container) Pool() *pgxpool.Pool {
	return c.pool
}

// Close closes the connection pool and terminates the container.
func (c *Container) Close(ctx context.Context) error {
	c.pool.Close()
	if err := c.container.Terminate(ctx); err != nil {
		return fmt.Errorf("terminate container: %w", err)
	}
	return nil
}

// TruncateTables removes all data from tables but keeps schema intact
func TruncateTables(t *testing.T, pool *pgxpool.Pool, tables []string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), DBOperationTimeout)
	defer cancel()

	for _, table := range tables {
		if _, err := pool.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE %s CASCADE", table)); err != nil {
			t.Fatalf("failed to truncate table %s: %v", table, err)
		}
	}
}
