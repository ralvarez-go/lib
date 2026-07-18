// Package testhelper starts an ephemeral Valkey container for ratelimit's
// integration tests via testcontainers-go and hands back a ready-to-use
// client. No external Valkey instance or manual docker compose step is
// required to run the tests.
package testhelper

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/testcontainers/testcontainers-go/modules/valkey"
	valkeygo "github.com/valkey-io/valkey-go"
)

const (
	valkeyImage    = "valkey/valkey:8-alpine"
	startupTimeout = 30 * time.Second
)

// StartValkey launches an ephemeral Valkey container and returns a client
// connected to it plus a teardown func.
//
// Call this once from a package's TestMain rather than per-test: the
// container is shared across that package's tests. Callers must use unique
// keys per test (e.g. via uuid) instead of relying on isolation, since
// Valkey has no equivalent to Postgres transaction rollback.
func StartValkey() (valkeygo.Client, func(), error) { //nolint:ireturn // valkey-go exposes no concrete Client type
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	container, err := valkey.Run(ctx, valkeyImage)
	if err != nil {
		return nil, nil, fmt.Errorf("testhelper: start valkey container: %w", err)
	}

	connStr, err := container.ConnectionString(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("testhelper: build valkey connection string: %w", err)
	}

	addr, err := url.Parse(connStr)
	if err != nil {
		return nil, nil, fmt.Errorf("testhelper: parse valkey connection string: %w", err)
	}

	client, err := valkeygo.NewClient(valkeygo.ClientOption{InitAddress: []string{addr.Host}})
	if err != nil {
		return nil, nil, fmt.Errorf("testhelper: create valkey client: %w", err)
	}

	cleanup := func() {
		client.Close()
		_ = container.Terminate(context.Background())
	}

	return client, cleanup, nil
}
