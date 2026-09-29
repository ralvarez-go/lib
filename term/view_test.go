package termkit_test

import (
	"context"
	"testing"

	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
)

func TestMarkTableViewAndIsTableView(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	if termkit.IsTableView(cmd) {
		t.Fatal("unmarked command should not be a table view")
	}
	if termkit.IsTableView(nil) {
		t.Fatal("nil command should not be a table view")
	}

	termkit.MarkTableView(cmd)
	if !termkit.IsTableView(cmd) {
		t.Fatal("marked command should be a table view")
	}
}

func TestWithCaptureAndCaptureFromContext(t *testing.T) {
	t.Parallel()

	//nolint:staticcheck // deliberately exercising the documented nil-context path
	if got := termkit.CaptureFromContext(nil); got != nil {
		t.Fatalf("CaptureFromContext(nil) = %v, want nil", got)
	}

	ctx := termkit.WithCapture(t.Context(), nil)
	if got := termkit.CaptureFromContext(ctx); got != nil {
		t.Fatalf("WithCapture(ctx, nil) should leave context unchanged, got %v", got)
	}

	capture := &termkit.Capture{}
	ctx = termkit.WithCapture(t.Context(), capture)
	if got := termkit.CaptureFromContext(ctx); got != capture {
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

	termkit.ResetFlags(cmd)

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

func TestExcludeFormFlagsAccumulate(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "report"}
	cmd.Flags().String("output", "", "format")
	cmd.Flags().String("start", "", "start time")

	termkit.ExcludeFormFlags(cmd, "output")
	termkit.ExcludeFormFlags(cmd, "start", "output")

	if !termkit.FormExcluded(cmd, "output") || !termkit.FormExcluded(cmd, "start") {
		t.Fatal("both excluded flags should report as excluded")
	}
	if termkit.FormExcluded(cmd, "name") {
		t.Fatal("an unlisted flag must not report as excluded")
	}
}

// TestResetFlagsForRestoresTheContext pins that ResetFlagsFor resets a flag and
// points the command at the given context in one call, unlike ResetFlags alone.
func TestResetFlagsForRestoresTheContext(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "report"}
	cmd.Flags().String("by", "monthly", "granularity")
	if err := cmd.Flags().Set("by", "weekly"); err != nil {
		t.Fatal(err)
	}

	type runKey struct{}
	ctx := context.WithValue(context.Background(), runKey{}, "run")
	termkit.ResetFlagsFor(ctx, cmd)

	if got, _ := cmd.Flags().GetString("by"); got != "monthly" {
		t.Fatalf("--by = %q, want the default after reset", got)
	}
	if cmd.Context() != ctx {
		t.Fatal("ResetFlagsFor must restore the context")
	}
}
