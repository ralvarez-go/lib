package lifecycle_test

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"testing"
	"time"

	"go.ralva.dev/lib/lifecycle"
)

func TestExitCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		err  error
		name string
		want int
	}{
		{nil, "clean", 0},
		{errors.New("boom"), "failure", 1},
		{lifecycle.ErrInterrupted, "interrupted", 130},
		{fmt.Errorf("wrapped: %w", lifecycle.ErrInterrupted), "wrapped interrupt", 130},
		{&lifecycle.ServiceError{Name: "x", Err: errors.New("e")}, "service error", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := lifecycle.ExitCode(tc.err); got != tc.want {
				t.Fatalf("ExitCode(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

func TestNotifyContextSignal(t *testing.T) {
	t.Parallel()
	ctx, stop := lifecycle.NotifyContext(t.Context(), syscall.SIGUSR2)
	defer stop()

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGUSR2); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("context not canceled by signal")
	}
	if !errors.Is(context.Cause(ctx), lifecycle.ErrInterrupted) {
		t.Fatalf("cause = %v", context.Cause(ctx))
	}
	if err := lifecycle.Finish(ctx, nil); !errors.Is(err, lifecycle.ErrInterrupted) {
		t.Fatalf("Finish = %v", err)
	}
}

func TestNotifyContextStopAndParent(t *testing.T) {
	t.Parallel()
	ctx, stop := lifecycle.NotifyContext(t.Context())
	stop()
	<-ctx.Done()
	if err := lifecycle.Finish(ctx, nil); err != nil {
		t.Fatalf("Finish after stop = %v, want nil", err)
	}

	parent, cancel := context.WithCancel(t.Context())
	ctx2, stop2 := lifecycle.NotifyContext(parent)
	defer stop2()
	cancel()
	<-ctx2.Done()
	if err := lifecycle.Finish(ctx2, nil); err != nil {
		t.Fatalf("Finish after parent cancel = %v", err)
	}
}

func TestFinishKeepsFailure(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(lifecycle.ErrInterrupted)
	boom := errors.New("boom")
	if err := lifecycle.Finish(ctx, boom); !errors.Is(err, boom) || errors.Is(err, lifecycle.ErrInterrupted) {
		t.Fatalf("Finish = %v", err)
	}
}
