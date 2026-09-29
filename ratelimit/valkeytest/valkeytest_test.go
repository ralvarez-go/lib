package valkeytest_test

import (
	"context"
	"testing"

	"github.com/ralvarezdev/ratelimit/valkeytest"
)

func TestStartClient_RoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	if testing.Short() {
		t.Skip("skipping container test in -short mode")
	}

	client, cleanup, err := valkeytest.StartClient(ctx, valkeytest.Config{})
	if err != nil {
		t.Fatalf("StartClient: %v", err)
	}
	t.Cleanup(cleanup)

	if setErr := client.Do(ctx, client.B().Set().Key("k").Value("v").Build()).Error(); setErr != nil {
		t.Fatalf("SET: %v", setErr)
	}
	got, err := client.Do(ctx, client.B().Get().Key("k").Build()).ToString()
	if err != nil || got != "v" {
		t.Fatalf("GET = (%q, %v), want (\"v\", nil)", got, err)
	}
}
