package termkit

import (
	"context"
	"testing"
)

func TestInCapture(t *testing.T) {
	t.Parallel()

	if InCapture(context.Background()) {
		t.Fatal("InCapture(background) = true, want false")
	}
	ctx := WithCapture(context.Background(), &Capture{})
	if !InCapture(ctx) {
		t.Fatal("InCapture(with a capture) = false, want true")
	}
}
