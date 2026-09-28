package termkit

import (
	"context"
	"testing"

	"github.com/spf13/cobra"
)

func TestMarkTableViewAndIsTableView(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	if IsTableView(cmd) {
		t.Fatal("unmarked command should not be a table view")
	}
	if IsTableView(nil) {
		t.Fatal("nil command should not be a table view")
	}

	MarkTableView(cmd)
	if !IsTableView(cmd) {
		t.Fatal("marked command should be a table view")
	}
}

func TestWithCaptureAndCaptureFromContext(t *testing.T) {
	t.Parallel()

	//nolint:staticcheck // deliberately exercising the documented nil-context path
	if got := CaptureFromContext(nil); got != nil {
		t.Fatalf("CaptureFromContext(nil) = %v, want nil", got)
	}

	ctx := WithCapture(t.Context(), nil)
	if got := CaptureFromContext(ctx); got != nil {
		t.Fatalf("WithCapture(ctx, nil) should leave context unchanged, got %v", got)
	}

	capture := &Capture{}
	ctx = WithCapture(t.Context(), capture)
	if got := CaptureFromContext(ctx); got != capture {
		t.Fatalf("CaptureFromContext() = %v, want %v", got, capture)
	}
}

func TestResetFlags(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	cmd.Flags().String("name", "default", "")
	cmd.Flags().StringSlice("tags", nil, "")

	if err := cmd.Flags().Set("name", "changed"); err != nil {
		t.Fatalf("set name: %v", err)
	}
	if err := cmd.Flags().Set("tags", "a,b"); err != nil {
		t.Fatalf("set tags: %v", err)
	}
	cmd.SetContext(t.Context())

	ResetFlags(cmd)

	if got, _ := cmd.Flags().GetString("name"); got != "default" {
		t.Fatalf("name after ResetFlags = %q, want %q", got, "default")
	}
	if got, _ := cmd.Flags().GetStringSlice("tags"); len(got) != 0 {
		t.Fatalf("tags after ResetFlags = %v, want empty", got)
	}
	if cmd.Flags().Changed("name") {
		t.Fatal("name should no longer be marked Changed")
	}
	if cmd.Context() != context.Background() {
		t.Fatal("ResetFlags should reset the command's context to context.Background()")
	}
}
