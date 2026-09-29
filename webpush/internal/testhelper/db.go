// Package testhelper starts an ephemeral Postgres container for webpush's
// integration tests via testcontainers-go, applies webpush's schema, and
// hands back a ready-to-use connection pool. No external database or manual
// docker compose step is required to run the tests.
package testhelper

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // sql.Open("pgx", ...) driver

	"github.com/ralvarezdev/pgkit/pgtest"

	"github.com/ralvarezdev/webpush/migrate"
)

// Container wraps a running Postgres test container and its connection pool.
type Container struct {
	pool *pgxpool.Pool
	stop func(context.Context) error
}

// StartContainer launches a Postgres container, applies webpush's schema via
// migrate.Up, and returns a Container ready for tests. Call Close (typically
// from TestMain after m.Run()) to tear it down.
func StartContainer(ctx context.Context) (*Container, error) {
	dsn, stop, err := pgtest.Start(ctx, pgtest.Config{
		Image:    "postgres:18-alpine",
		Database: "webpush_test",
		User:     "testuser",
		Password: "testpass",
		Migrate:  applyMigrations,
	})
	if err != nil {
		return nil, fmt.Errorf("start postgres container: %w", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		_ = stop(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("create pool: %w", err)
	}

	return &Container{pool: pool, stop: stop}, nil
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
	if err := c.stop(ctx); err != nil {
		return fmt.Errorf("terminate container: %w", err)
	}
	return nil
}
