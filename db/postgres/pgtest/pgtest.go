// Package pgtest starts throwaway Postgres containers for integration tests.
// It works with any Postgres-compatible image supplied by the caller and
// contains no schema or seed knowledge. It is a separate package so consumers
// that never test do not import testcontainers.
package pgtest

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	defaultCredential     = "test"
	defaultStartupTimeout = 30 * time.Second
)

// Config configures a test Postgres container.
type Config struct {
	// Migrate, if set, is run with the container DSN after startup.
	Migrate func(ctx context.Context, dsn string) error
	// Image is the container image, e.g. "postgres:18-alpine". Required.
	Image string
	// Database is the database name. Defaults to "test".
	Database string
	// User is the superuser name. Defaults to "test".
	User string
	// Password is the superuser password. Defaults to "test".
	Password string
	// StartupTimeout bounds the wait for readiness. Defaults to 30s.
	StartupTimeout time.Duration
}

// withDefaults returns a copy of c with empty optional fields filled in.
func (c Config) withDefaults() Config {
	if c.Database == "" {
		c.Database = defaultCredential
	}
	if c.User == "" {
		c.User = defaultCredential
	}
	if c.Password == "" {
		c.Password = defaultCredential
	}
	if c.StartupTimeout <= 0 {
		c.StartupTimeout = defaultStartupTimeout
	}

	return c
}

// StartContainer starts a Postgres container from cfg.Image, runs cfg.Migrate
// if set, and returns the connection DSN. The container is torn down
// automatically via tb.Cleanup. It skips the test in -short mode or if Docker
// is unavailable, and fails it if Image is empty or Migrate returns an error.
// Accepts testing.TB so it can also be called from benchmarks.
func StartContainer(tb testing.TB, cfg Config) string {
	tb.Helper()

	if cfg.Image == "" {
		tb.Fatal("pgtest: Config.Image is required")
	}
	if testing.Short() {
		tb.Skip("skipping Postgres-container integration test in -short mode")
	}
	cfg = cfg.withDefaults()

	ctx := context.Background()

	container, err := tcpostgres.Run(ctx, cfg.Image,
		tcpostgres.WithDatabase(cfg.Database),
		tcpostgres.WithUsername(cfg.User),
		tcpostgres.WithPassword(cfg.Password),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(cfg.StartupTimeout),
		),
	)
	if container != nil {
		tb.Cleanup(func() {
			if err := container.Terminate(context.Background()); err != nil {
				tb.Logf("terminate postgres container: %v", err)
			}
		})
	}
	if err != nil {
		tb.Skipf("skipping: could not start postgres container (is Docker running?): %v", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		tb.Fatalf("connection string: %v", err)
	}

	if cfg.Migrate != nil {
		if err := cfg.Migrate(ctx, dsn); err != nil {
			tb.Fatalf("migrate: %v", err)
		}
	}

	return dsn
}

// NewPool calls StartContainer and returns a pgxpool.Pool connected to the
// container. The pool is closed automatically via tb.Cleanup.
func NewPool(tb testing.TB, cfg Config) *pgxpool.Pool {
	tb.Helper()

	dsn := StartContainer(tb, cfg)

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		tb.Fatalf("open pgxpool: %v", err)
	}
	tb.Cleanup(pool.Close)

	return pool
}
