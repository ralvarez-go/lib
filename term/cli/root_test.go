package cli_test

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.ralva.dev/lib/errkind"
	"go.ralva.dev/lib/term/cli"
)

// newRoot builds a root with the given subcommands and no output of its own.
func newRoot(subs ...*cobra.Command) *cobra.Command {
	root := cli.NewRoot(cli.RootConfig{Use: "x", Short: "test"})
	root.AddCommand(subs...)
	return root
}

// command builds a subcommand whose RunE returns err.
func command(name string, err error) *cobra.Command {
	return &cobra.Command{
		Use: name,
		RunE: func(*cobra.Command, []string) error {
			return err
		},
	}
}

// codedError names its own exit code, the way a command maps a failure the
// kind table does not cover.
type codedError struct{}

func (codedError) Error() string { return "coded" }

func (codedError) ExitCode() int { return 42 }

func TestRunSuccess(t *testing.T) {
	t.Parallel()
	var out, errb strings.Builder
	if code := cli.Run(newRoot(command("ok", nil)), []string{"ok"}, &out, &errb); code != cli.ExitOK {
		t.Fatalf("code = %d, want %d", code, cli.ExitOK)
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errb.String())
	}
}

func TestRunRuntimeError(t *testing.T) {
	t.Parallel()
	var out, errb strings.Builder
	code := cli.Run(newRoot(command("fail", errors.New("boom"))), []string{"fail"}, &out, &errb)
	if code != cli.ExitError {
		t.Fatalf("code = %d, want %d", code, cli.ExitError)
	}
	if got := errb.String(); got != "x: boom\n" {
		t.Errorf("stderr = %q, want the error once, without a usage hint", got)
	}
}

func TestRunFlagErrorIsUsage(t *testing.T) {
	t.Parallel()
	sub := &cobra.Command{Use: "count", RunE: func(*cobra.Command, []string) error { return nil }}
	sub.Flags().Int("n", 0, "count")
	root := newRoot(sub)
	var out, errb strings.Builder
	code := cli.Run(root, []string{"count", "--n", "not-a-number"}, &out, &errb)
	if code != cli.ExitUsage {
		t.Fatalf("code = %d, want %d", code, cli.ExitUsage)
	}
	if got := errb.String(); !strings.Contains(got, "Run 'x --help' for usage.") {
		t.Errorf("stderr = %q, want the usage hint", got)
	}
}

func TestRunUnknownCommandIsUsage(t *testing.T) {
	t.Parallel()
	var out, errb strings.Builder
	code := cli.Run(newRoot(command("ok", nil)), []string{"bogus"}, &out, &errb)
	if code != cli.ExitUsage {
		t.Fatalf("code = %d, want %d (stderr %q)", code, cli.ExitUsage, errb.String())
	}
	if got := errb.String(); !strings.Contains(got, "unknown command") {
		t.Errorf("stderr = %q, want the cobra error", got)
	}
}

func TestRunInterrupted(t *testing.T) {
	t.Parallel()
	var out, errb strings.Builder
	code := cli.Run(newRoot(command("serve", cli.ErrInterrupted)), []string{"serve"}, &out, &errb)
	if code != cli.ExitInterrupt {
		t.Fatalf("code = %d, want %d", code, cli.ExitInterrupt)
	}
}

func TestRunWithClassifier(t *testing.T) {
	t.Parallel()
	var out, errb strings.Builder
	err := cli.Run(
		newRoot(command("fail", errors.New("domain failure"))),
		[]string{"fail"}, &out, &errb,
		cli.WithClassifier(func(err error) error {
			return &errkind.Error{Kind: errkind.KindConflict, Err: err}
		}),
	)
	if err != cli.ExitConflict {
		t.Fatalf("code = %d, want %d", err, cli.ExitConflict)
	}
	if got := errb.String(); !strings.Contains(got, "domain failure") {
		t.Errorf("stderr = %q, want the classified error's message", got)
	}
}

func TestExitCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		err  error
		name string
		want int
	}{
		{name: "nil", err: nil, want: cli.ExitOK},
		{name: "usage", err: cli.NewUsageError("bad %s", "flag"), want: cli.ExitUsage},
		{name: "interrupted", err: cli.ErrInterrupted, want: cli.ExitInterrupt},
		{name: "invalid", err: fmt.Errorf("add: %w", errkind.ErrInvalid), want: cli.ExitInvalid},
		{name: "not found", err: fmt.Errorf("get: %w", errkind.ErrNotFound), want: cli.ExitNotFound},
		{name: "conflict", err: fmt.Errorf("rename: %w", errkind.ErrConflict), want: cli.ExitConflict},
		{name: "precondition", err: fmt.Errorf("update: %w", errkind.ErrPrecondition), want: cli.ExitConflict},
		{name: "unavailable", err: fmt.Errorf("dial: %w", errkind.ErrUnavailable), want: cli.ExitUnavailable},
		{name: "forbidden", err: fmt.Errorf("write: %w", errkind.ErrForbidden), want: cli.ExitUnavailable},
		{name: "unclassified", err: errors.New("boom"), want: cli.ExitError},
		{name: "exit coder wins", err: codedError{}, want: 42},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := cli.ExitCode(tt.err); got != tt.want {
				t.Errorf("ExitCode = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestExitCodeWithOverride(t *testing.T) {
	t.Parallel()
	codes := cli.DefaultExitCodes()
	codes.Invalid = 7
	if got := cli.ExitCodeWith(errkind.ErrInvalid, codes); got != 7 {
		t.Errorf("ExitCodeWith = %d, want 7", got)
	}
}

func TestVersionString(t *testing.T) {
	t.Parallel()
	got := cli.VersionString()
	if !strings.Contains(got, runtime.Version()) {
		t.Errorf("VersionString = %q, want the Go runtime %q", got, runtime.Version())
	}
	if !strings.Contains(got, "commit ") || !strings.Contains(got, "built ") {
		t.Errorf("VersionString = %q, want the commit and build fields", got)
	}
}

func TestSetupVersion(t *testing.T) {
	t.Parallel()
	root := cli.NewRoot(cli.RootConfig{Use: "x", Version: true})
	var out, errb strings.Builder
	if code := cli.Run(root, []string{"--version"}, &out, &errb); code != cli.ExitOK {
		t.Fatalf("code = %d, want 0 (stderr %q)", code, errb.String())
	}
	if got := out.String(); !strings.HasPrefix(got, "x ") {
		t.Errorf("stdout = %q, want it to start with the command name", got)
	}
}
