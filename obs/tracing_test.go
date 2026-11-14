package obs_test

import (
	"context"
	"testing"

	"go.ralva.dev/lib/obs"
)

func TestInitTracerDisabledWithoutEndpoint(t *testing.T) {
	t.Parallel()

	tracer, shutdown, err := obs.InitTracer(context.Background(), "test-service", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tracer == nil {
		t.Fatal("expected a tracer even when export is disabled")
	}
	if shutdown == nil {
		t.Fatal("expected a shutdown function")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
