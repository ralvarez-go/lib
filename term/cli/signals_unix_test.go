//go:build unix

package cli_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"

	"github.com/spf13/cobra"

	"go.ralva.dev/lib/lifecycle"
	"go.ralva.dev/lib/term/cli"
)

// signalSelf delivers sig to this process and returns the context error once
// the command's context, which WithSignals cancels, is done.
func signalSelf(sig syscall.Signal, unwound error) *cobra.Command {
	return &cobra.Command{
		Use: "wait",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := syscall.Kill(syscall.Getpid(), sig); err != nil {
				return fmt.Errorf("signal self: %w", err)
			}
			<-cmd.Context().Done()
			if unwound != nil {
				return unwound
			}
			return cmd.Context().Err()
		},
	}
}

func TestRunWithSignals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		unwound error
		name    string
	}{
		{name: "the command returns the context error"},
		{name: "the command returns an unrelated error", unwound: errors.New("cleanup failed")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out, errb strings.Builder
			root := newRoot(signalSelf(syscall.SIGUSR2, tt.unwound))
			code := cli.Run(root, []string{"wait"}, &out, &errb, cli.WithSignals(syscall.SIGUSR2))
			if code != cli.ExitInterrupt {
				t.Fatalf("code = %d, want %d", code, cli.ExitInterrupt)
			}
			if errb.Len() != 0 {
				t.Errorf("stderr = %q, want empty after a signal", errb.String())
			}
		})
	}
}

func TestRunWithSignalsLeavesFailuresAlone(t *testing.T) {
	t.Parallel()
	var out, errb strings.Builder
	root := newRoot(command("fail", errors.New("boom")))
	code := cli.Run(root, []string{"fail"}, &out, &errb, cli.WithSignals(syscall.SIGUSR1))
	if code != cli.ExitError {
		t.Fatalf("code = %d, want %d", code, cli.ExitError)
	}
	if got := errb.String(); got != "x: boom\n" {
		t.Errorf("stderr = %q, want the error once", got)
	}
}

func TestErrInterruptedIsTheLifecycleSentinel(t *testing.T) {
	t.Parallel()
	if !errors.Is(lifecycle.ErrInterrupted, cli.ErrInterrupted) {
		t.Fatal("cli.ErrInterrupted must be lifecycle.ErrInterrupted")
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(lifecycle.ErrInterrupted)
	if got := cli.ExitCode(context.Cause(ctx)); got != cli.ExitInterrupt {
		t.Errorf("ExitCode(cause) = %d, want %d", got, cli.ExitInterrupt)
	}
}
