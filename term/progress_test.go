package termkit_test

import (
	"context"
	"testing"

	"github.com/ralvarezdev/termkit"
)

func TestProgressContextRoundTrip(t *testing.T) {
	t.Parallel()

	if termkit.ProgressFromContext(context.Background()) != nil {
		t.Fatal("a bare context should carry no progress")
	}
	if termkit.ProgressFromContext(nil) != nil { //nolint:staticcheck // SA1012: a nil context is the case under test
		t.Fatal("a nil context should carry no progress")
	}

	var got struct {
		label string
		done  int
		total int
	}
	var reporter termkit.Progress = termkit.ProgressFunc(func(done, total int, label string) {
		got.done, got.total, got.label = done, total, label
	})
	ctx := termkit.WithProgress(context.Background(), reporter)

	stored := termkit.ProgressFromContext(ctx)
	if stored == nil {
		t.Fatal("WithProgress should store the reporter")
	}
	stored.Report(3, 10, "scanning")
	if got.done != 3 || got.total != 10 || got.label != "scanning" {
		t.Fatalf("Report = %d/%d %q, want 3/10 \"scanning\"", got.done, got.total, got.label)
	}

	if termkit.WithProgress(ctx, nil) != ctx {
		t.Fatal("WithProgress(ctx, nil) should return ctx unchanged")
	}
}

func TestNilProgressFuncIsNoop(t *testing.T) {
	t.Parallel()

	var f termkit.ProgressFunc
	f.Report(1, 2, "x") // must not panic
}
