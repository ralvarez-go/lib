package sections

import (
	"errors"
	"fmt"
	"time"
)

// Default PostgreSQL pool bounds shared across services.
const (
	DefaultDBMaxConns        = 25
	DefaultDBMinConns        = 5
	DefaultDBMaxConnLifetime = 5 * time.Minute
	DefaultDBMaxConnIdleTime = time.Minute
)

// PostgresPool holds connection-pool tuning shared by pgxpool services.
type PostgresPool struct {
	MaxConns        int           `mapstructure:"max_conns"`
	MinConns        int           `mapstructure:"min_conns"`
	MaxConnLifetime time.Duration `mapstructure:"max_conn_lifetime"`
	MaxConnIdleTime time.Duration `mapstructure:"max_conn_idle_time"`
}

// WithDefaults fills non-positive pool fields with the shared defaults.
func (c PostgresPool) WithDefaults() PostgresPool {
	if c.MaxConns <= 0 {
		c.MaxConns = DefaultDBMaxConns
	}
	if c.MinConns <= 0 {
		c.MinConns = DefaultDBMinConns
	}
	if c.MaxConnLifetime <= 0 {
		c.MaxConnLifetime = DefaultDBMaxConnLifetime
	}
	if c.MaxConnIdleTime <= 0 {
		c.MaxConnIdleTime = DefaultDBMaxConnIdleTime
	}

	return c
}

// Validate checks that pool bounds are non-negative and consistent.
func (c PostgresPool) Validate() error {
	var errs []error
	if c.MaxConns < 0 {
		errs = append(errs, errors.New("db.max_conns must not be negative"))
	}
	if c.MinConns < 0 {
		errs = append(errs, errors.New("db.min_conns must not be negative"))
	}
	if c.MaxConns > 0 && c.MinConns > c.MaxConns {
		errs = append(errs, fmt.Errorf("db.min_conns (%d) must not exceed db.max_conns (%d)", c.MinConns, c.MaxConns))
	}
	if c.MaxConnLifetime < 0 {
		errs = append(errs, errors.New("db.max_conn_lifetime must not be negative"))
	}
	if c.MaxConnIdleTime < 0 {
		errs = append(errs, errors.New("db.max_conn_idle_time must not be negative"))
	}

	return errors.Join(errs...)
}
