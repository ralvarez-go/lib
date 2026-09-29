// Package valkeytest starts throwaway Valkey containers for integration tests.
// It is a separate package so consumers that never test do not import
// testcontainers.
//
// Valkey has no equivalent to a rolled-back Postgres transaction, so tests that
// share one container must use unique keys (for example uuid-derived ones).
package valkeytest

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/testcontainers/testcontainers-go/modules/valkey"
	valkeygo "github.com/valkey-io/valkey-go"
)

const (
	defaultImage          = "valkey/valkey:8-alpine"
	defaultStartupTimeout = 30 * time.Second
)

// Config configures a test Valkey container. The zero value is usable.
type Config struct {
	// Image is the container image. Defaults to "valkey/valkey:8-alpine".
	Image string
	// StartupTimeout bounds the wait for readiness. Defaults to 30s.
	StartupTimeout time.Duration
}

// withDefaults returns a copy of c with empty fields filled in.
func (c Config) withDefaults() Config {
	if c.Image == "" {
		c.Image = defaultImage
	}
	if c.StartupTimeout <= 0 {
		c.StartupTimeout = defaultStartupTimeout
	}

	return c
}

// Start starts a Valkey container and returns its host:port address with a stop
// function that terminates it. It needs no *testing.T, so a package can start
// one container in TestMain and share it across its tests. It never skips: the
// caller decides what an error means (for example, exit 0 when Docker is
// missing).
func Start(ctx context.Context, cfg Config) (addr string, stop func(context.Context) error, err error) {
	cfg = cfg.withDefaults()

	ctx, cancel := context.WithTimeout(ctx, cfg.StartupTimeout)
	defer cancel()

	container, err := valkey.Run(ctx, cfg.Image)
	if err != nil {
		if container != nil {
			_ = container.Terminate(context.WithoutCancel(ctx))
		}

		return "", nil, fmt.Errorf("valkeytest: start valkey container: %w", err)
	}
	stop = func(c context.Context) error { return container.Terminate(c) }

	connStr, err := container.ConnectionString(ctx)
	if err != nil {
		_ = stop(context.WithoutCancel(ctx))

		return "", nil, fmt.Errorf("valkeytest: connection string: %w", err)
	}
	u, err := url.Parse(connStr)
	if err != nil {
		_ = stop(context.WithoutCancel(ctx))

		return "", nil, fmt.Errorf("valkeytest: parse connection string: %w", err)
	}

	return u.Host, stop, nil
}

// StartClient is Start plus a connected client. The returned cleanup closes the
// client and terminates the container; call it once, typically from TestMain
// after m.Run().
func StartClient( //nolint:ireturn // valkey-go exposes no concrete Client type
	ctx context.Context,
	cfg Config,
) (client valkeygo.Client, cleanup func(), err error) {
	addr, stop, err := Start(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}

	client, err = valkeygo.NewClient(valkeygo.ClientOption{InitAddress: []string{addr}})
	if err != nil {
		_ = stop(context.WithoutCancel(ctx))

		return nil, nil, fmt.Errorf("valkeytest: create client: %w", err)
	}

	cleanup = func() {
		client.Close()
		_ = stop(context.WithoutCancel(ctx))
	}

	return client, cleanup, nil
}
