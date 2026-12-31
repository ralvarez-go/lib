package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrReplicaLagUnknown reports that the replica has not replayed a transaction
// yet, so its lag cannot be measured. Read falls back to the primary when a lag
// hook returns it.
var ErrReplicaLagUnknown = errors.New("postgres: replica lag unknown")

// LagFunc measures how far a replica lags behind its primary. [ReadPool.Read]
// uses the replica only while the returned lag is within MaxLag and err is nil.
type LagFunc func(ctx context.Context, replica *pgxpool.Pool) (time.Duration, error)

// ReadPoolConfig configures [OpenReadPool].
type ReadPoolConfig struct {
	// Lag measures replica lag. Nil uses [ReplicaLag]; it is only called when
	// MaxLag is greater than zero.
	Lag LagFunc
	// Primary is the required primary pool. OpenReadPool never closes it.
	Primary *pgxpool.Pool
	// Replica configures the optional replica pool. An empty DSN opens no
	// replica pool and every Read returns Primary.
	Replica PoolConfig
	// MaxLag is the maximum replica lag Read tolerates before falling back to
	// Primary. Zero disables the lag check; negative is an error.
	MaxLag time.Duration
}

// ReadPool routes reads to an optional replica and falls back to the primary
// when the replica is absent, unreachable, or lags past MaxLag. Writes always
// use Primary; a read-after-write path must call Primary explicitly.
type ReadPool struct {
	primary *pgxpool.Pool
	replica *pgxpool.Pool
	lag     LagFunc
	maxLag  time.Duration
}

// OpenReadPool opens the optional replica pool from cfg.Replica and returns a
// ReadPool over cfg.Primary. The replica pool is pinged like [OpenPool]. Close
// the ReadPool to release the replica pool.
func OpenReadPool(ctx context.Context, cfg ReadPoolConfig) (*ReadPool, error) {
	if cfg.Primary == nil {
		return nil, errors.New("postgres: open read pool: primary pool is nil")
	}
	if cfg.MaxLag < 0 {
		return nil, fmt.Errorf("postgres: open read pool: negative max lag %s", cfg.MaxLag)
	}
	lag := cfg.Lag
	if lag == nil {
		lag = ReplicaLag
	}

	pool := &ReadPool{primary: cfg.Primary, maxLag: cfg.MaxLag, lag: lag}
	if cfg.Replica.DSN == "" {
		return pool, nil
	}

	replica, err := OpenPool(ctx, cfg.Replica)
	if err != nil {
		return nil, fmt.Errorf("postgres: open replica pool: %w", err)
	}
	pool.replica = replica

	return pool, nil
}

// Primary returns the primary pool.
func (p *ReadPool) Primary() *pgxpool.Pool {
	return p.primary
}

// Replica returns the replica pool, or nil when none is configured.
func (p *ReadPool) Replica() *pgxpool.Pool {
	return p.replica
}

// Read returns the replica pool while one is configured and within the lag
// budget, otherwise the primary pool. It is safe for concurrent use.
func (p *ReadPool) Read(ctx context.Context) *pgxpool.Pool {
	if p.replica == nil {
		return p.primary
	}
	if p.maxLag > 0 {
		lag, err := p.lag(ctx, p.replica)
		if err != nil || lag > p.maxLag {
			return p.primary
		}
	}

	return p.replica
}

// Close closes the replica pool opened by [OpenReadPool]. The primary pool is
// owned by the caller and stays open.
func (p *ReadPool) Close() {
	if p.replica != nil {
		p.replica.Close()
	}
}

// ReplicaLag returns the time since the last transaction replayed on replica,
// measured on the replica's own clock. It returns [ErrReplicaLagUnknown] when
// no transaction has been replayed yet.
func ReplicaLag(ctx context.Context, replica *pgxpool.Pool) (time.Duration, error) {
	var seconds pgtype.Float8
	err := replica.QueryRow(
		ctx,
		`SELECT EXTRACT(EPOCH FROM (clock_timestamp() - pg_last_xact_replay_timestamp()))::double precision`,
	).Scan(&seconds)
	if err != nil {
		return 0, fmt.Errorf("postgres: read replica lag: %w", err)
	}
	if !seconds.Valid {
		return 0, ErrReplicaLagUnknown
	}

	return time.Duration(seconds.Float64 * float64(time.Second)), nil
}
