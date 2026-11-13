package lifecycle

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
)

const (
	// ExitOK is the exit code of a clean run.
	ExitOK = 0

	// ExitFailure is the exit code of a failed run.
	ExitFailure = 1

	// ExitInterrupted is the conventional 128+SIGINT exit code of a process
	// that shut down cleanly after being interrupted.
	ExitInterrupted = 130
)

// ErrInterrupted marks a clean shutdown initiated by a caught signal. It is
// the [context.Cause] of a context from [NotifyContext] once a signal
// arrives, and [ExitCode] maps it to [ExitInterrupted].
var ErrInterrupted = errors.New("interrupted")

// NotifyContext returns a copy of parent that is canceled when one of
// signals arrives (os.Interrupt and SIGTERM when none are given), with
// [ErrInterrupted] as its cause. The returned stop function releases the
// signal registration and must be called, typically with defer.
func NotifyContext(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc) {
	if len(signals) == 0 {
		signals = []os.Signal{os.Interrupt, syscall.SIGTERM}
	}

	ctx, cancel := context.WithCancelCause(parent)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, signals...)

	go func() {
		defer signal.Stop(ch)
		select {
		case <-ch:
			cancel(ErrInterrupted)
		case <-ctx.Done():
		}
	}()

	return ctx, func() { cancel(context.Canceled) }
}

// Finish folds the way ctx ended into err: when err is nil and ctx was
// canceled by a signal caught by [NotifyContext], it returns
// [ErrInterrupted]; otherwise it returns err unchanged. Call it on the
// result of [Serve] so the process exits with [ExitInterrupted] after a
// signal-driven clean shutdown.
func Finish(ctx context.Context, err error) error {
	if err == nil && errors.Is(context.Cause(ctx), ErrInterrupted) {
		return ErrInterrupted
	}

	return err
}

// ExitCode maps the final error of a run to a process exit code: 0 for nil,
// 130 when err is or wraps [ErrInterrupted], and 1 for any other failure.
// [Finish] and [Group.Wait] only produce ErrInterrupted when nothing failed,
// so a failure is never masked as an interrupt.
func ExitCode(err error) int {
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, ErrInterrupted):
		return ExitInterrupted
	default:
		return ExitFailure
	}
}
