package valkey_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/valkey-io/valkey-go"

	"go.ralva.dev/lib/ratelimit"
	"go.ralva.dev/lib/ratelimit/valkeytest"
)

// testClient is shared by every test in this package: TestMain starts one
// Valkey container for the whole run. Each test uses uuid-derived keys to
// avoid colliding with other tests sharing the same container.
var testClient valkey.Client //nolint:gochecknoglobals // shared across this package's tests via TestMain, same pattern as identity/auth/cache/valkey

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		// Container-backed package: the unit tier (-short) runs without Docker.
		fmt.Fprintln(os.Stderr, "skipping: container-backed tests need -short off")
		os.Exit(0)
	}
	client, cleanup, err := valkeytest.StartClient(context.Background(), valkeytest.Config{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testClient = client

	code := m.Run()
	cleanup()
	os.Exit(code)
}

// awaitRefill polls Allow until the key is allowed again or the deadline
// passes. The refill window is the Valkey server's clock, so a test can only
// observe it elapsing, not force it; a denied call does not consume the slot
// and refill accrues at the same rate with or without the poll, so polling
// is safe.
func awaitRefill(ctx context.Context, limiter ratelimit.Limiter, key string) (ratelimit.Result, error) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		result, err := limiter.Allow(ctx, key)
		if err != nil {
			return result, fmt.Errorf("refill: %w", err)
		}
		if result.Allowed || !time.Now().Before(deadline) {
			return result, nil
		}

		time.Sleep(10 * time.Millisecond)
	}
}
