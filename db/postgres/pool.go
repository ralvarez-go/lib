package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Default pool bounds used by [OpenPool] when a [PoolConfig] field is zero.
const (
	DefaultMaxConns        int32 = 25
	DefaultMinConns        int32 = 5
	DefaultMaxConnLifetime       = 5 * time.Minute
	DefaultMaxConnIdleTime       = time.Minute
)

// PoolConfig configures [OpenPool] and [OpenReadPool]. Zero-valued bounds take
// the defaults above.
type PoolConfig struct {
	DSN             string
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	MaxConns        int32
	MinConns        int32
	// QueryExecMode overrides pgx's default query execution mode. The zero
	// value keeps pgx's default (pgx.QueryExecModeCacheStatement). Behind a
	// transaction-mode pooler such as PgBouncer, set pgx.QueryExecModeExec to
	// skip the prepared-statement cache unless the pooler supports prepared
	// statements itself.
	QueryExecMode pgx.QueryExecMode
	// StatementCacheCapacity overrides pgx's per-connection statement cache
	// size. The zero value keeps pgx's default (512). It has no effect with
	// pgx.QueryExecModeExec or pgx.QueryExecModeSimpleProtocol.
	StatementCacheCapacity int
}

// OpenPool parses cfg.DSN, applies explicit pool bounds (defaulting zero
// fields to the package defaults), opens the pool, and pings Postgres.
func OpenPool(ctx context.Context, cfg PoolConfig) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse dsn: %w", err)
	}
	poolCfg.MaxConns = defaultInt32(cfg.MaxConns, DefaultMaxConns)
	poolCfg.MinConns = defaultInt32(cfg.MinConns, DefaultMinConns)
	poolCfg.MaxConnLifetime = defaultDuration(cfg.MaxConnLifetime, DefaultMaxConnLifetime)
	poolCfg.MaxConnIdleTime = defaultDuration(cfg.MaxConnIdleTime, DefaultMaxConnIdleTime)
	if cfg.QueryExecMode != 0 {
		poolCfg.ConnConfig.DefaultQueryExecMode = cfg.QueryExecMode
	}
	if cfg.StatementCacheCapacity > 0 {
		poolCfg.ConnConfig.StatementCacheCapacity = cfg.StatementCacheCapacity
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("postgres: ping pool: %w", err)
	}

	return pool, nil
}

func defaultInt32(v, fallback int32) int32 {
	if v > 0 {
		return v
	}

	return fallback
}

func defaultDuration(v, fallback time.Duration) time.Duration {
	if v > 0 {
		return v
	}

	return fallback
}
