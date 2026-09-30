// Package pgtest starts throwaway Postgres containers for integration tests.
// It works with any Postgres-compatible image supplied by the caller and
// contains no schema or seed knowledge. It is a separate package so consumers
// that never test do not import testcontainers.
package pgtest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver for NewDB
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	defaultImage          = "postgres:18-alpine"
	defaultCredential     = "test"
	defaultStartupTimeout = 30 * time.Second
)

// ErrImageRequired was returned by Start when Config.Image was empty.
//
// Deprecated: Image now defaults to postgres:18-alpine, so nothing returns
// this error. It is kept so existing errors.Is checks still compile.
var ErrImageRequired = errors.New("pgtest: Config.Image is required")

// Config configures a test Postgres container.
type Config struct {
	// Migrate, if set, is run with the container DSN after startup.
	Migrate func(ctx context.Context, dsn string) error
	// Image is the container image, e.g. "postgres:18-alpine". Defaults to that. Any
	// reference the container runtime accepts works, including one pinned by
	// digest ("timescale/timescaledb:2.28.2-pg18@sha256:...") so a test run
	// cannot drift onto a different build of the same tag.
	Image string
	// Database is the database name. Defaults to "test".
	Database string
	// User is the superuser name. Defaults to "test".
	User string
	// Password is the superuser password. Defaults to "test".
	Password string
	// Extensions are created with CREATE EXTENSION IF NOT EXISTS ... CASCADE
	// after the container is ready and before Migrate runs, for images that
	// ship them, such as "timescaledb" or "postgis". The image must provide each.
	Extensions []string
	// StartupTimeout bounds the wait for readiness. Defaults to 30s.
	StartupTimeout time.Duration
}

// withDefaults returns a copy of c with empty optional fields filled in.
func (c Config) withDefaults() Config {
	if c.Image == "" {
		c.Image = defaultImage
	}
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

// Start starts a Postgres container from cfg.Image, runs cfg.Migrate if set,
// and returns the connection DSN with a stop function that terminates the
// container. Unlike StartContainer it needs no *testing.T, so a package can
// start one container in TestMain and share it across its tests. It never
// skips: the caller decides what an error means (for example, exit 0 when
// Docker is missing).
func Start(ctx context.Context, cfg Config) (dsn string, stop func(context.Context) error, err error) {
	cfg = cfg.withDefaults()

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
	if err != nil {
		if container != nil {
			_ = container.Terminate(context.WithoutCancel(ctx))
		}

		return "", nil, fmt.Errorf("pgtest: start postgres container: %w", err)
	}
	stop = func(c context.Context) error { return container.Terminate(c) }

	dsn, err = container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = stop(context.WithoutCancel(ctx))
		return "", nil, fmt.Errorf("pgtest: connection string: %w", err)
	}
	if err := createExtensions(ctx, dsn, cfg.Extensions); err != nil {
		_ = stop(context.WithoutCancel(ctx))

		return "", nil, err
	}
	if cfg.Migrate != nil {
		if err := cfg.Migrate(ctx, dsn); err != nil {
			_ = stop(context.WithoutCancel(ctx))

			return "", nil, fmt.Errorf("pgtest: migrate: %w", err)
		}
	}

	return dsn, stop, nil
}

// createExtensions runs CREATE EXTENSION IF NOT EXISTS for each name over one
// short-lived connection. The names come from test code, and are quoted anyway.
func createExtensions(ctx context.Context, dsn string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("pgtest: connect to create extensions: %w", err)
	}
	defer conn.Close(context.WithoutCancel(ctx))

	for _, name := range names {
		if _, err := conn.Exec(
			ctx,
			"CREATE EXTENSION IF NOT EXISTS "+pgx.Identifier{name}.Sanitize()+" CASCADE",
		); err != nil {
			return fmt.Errorf("pgtest: create extension %q: %w", name, err)
		}
	}

	return nil
}

// StartContainer is Start for a single test: the container is torn down via
// tb.Cleanup. It skips the test in -short mode or if the container cannot
// start (Docker unavailable), and fails it if Migrate
// returns an error. Accepts testing.TB so it can also be called from
// benchmarks.
func StartContainer(tb testing.TB, cfg Config) string {
	tb.Helper()

	if testing.Short() {
		tb.Skip("skipping Postgres-container integration test in -short mode")
	}

	ctx := context.Background()
	migrate := cfg.Migrate
	cfg.Migrate = nil // run below, so a migrate failure fails and does not skip

	dsn, stop, err := Start(ctx, cfg)
	if err != nil {
		tb.Skipf("skipping: could not start postgres container (is Docker running?): %v", err)
	}
	tb.Cleanup(func() {
		if err := stop(context.Background()); err != nil {
			tb.Logf("terminate postgres container: %v", err)
		}
	})

	if migrate != nil {
		if err := migrate(ctx, dsn); err != nil {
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

// NewDB calls StartContainer and returns a database/sql handle connected to the
// container through the pgx driver, for code that takes a *sql.DB, such as a
// store built on database/sql or a goose provider. The handle is closed
// automatically via tb.Cleanup.
func NewDB(tb testing.TB, cfg Config) *sql.DB {
	tb.Helper()

	dsn := StartContainer(tb, cfg)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		tb.Fatalf("open sql.DB: %v", err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	if err := db.PingContext(context.Background()); err != nil {
		tb.Fatalf("ping sql.DB: %v", err)
	}

	return db
}
