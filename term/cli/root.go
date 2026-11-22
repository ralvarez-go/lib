package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"go.ralva.dev/lib/lifecycle"
)

// RootConfig describes a root command. The zero value is not a usable root:
// Use must name the binary as the user types it.
type RootConfig struct {
	// Use is the command name, e.g. "rdk".
	Use string
	// Short is the one-line description cobra shows in a parent's help.
	Short string
	// Long is the description `--help` prints.
	Long string
	// Version adds the --version flag, filled from [VersionString].
	Version bool
}

// NewRoot builds a root command with the shared error handling: errors are
// silenced (printed once, by [Run], instead of once by cobra and once by the
// caller), the usage block is suppressed on runtime errors, and flag-parsing
// failures become a [UsageError] so they exit with [ExitUsage]. Callers add
// their own subcommands, flags and groups.
func NewRoot(cfg RootConfig) *cobra.Command {
	root := &cobra.Command{
		Use:           cfg.Use,
		Short:         cfg.Short,
		Long:          cfg.Long,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return NewUsageError("%w", err)
	})
	if cfg.Version {
		SetupVersion(root, root.Name())
	}
	return root
}

// RunOption configures [Run].
type RunOption func(*runConfig)

// runConfig is the resolved set of Run options.
type runConfig struct {
	classify func(error) error
	signals  []os.Signal
	notify   bool
}

// WithClassifier wraps the error a command returns before it is printed and
// mapped, so an app's own sentinels reach [ExitCode] as [errkind.Error]s. A
// library that classifies its domain (errkind.Classifier over its sentinels)
// passes its Classify function here instead of keeping a second switch.
func WithClassifier(classify func(error) error) RunOption {
	return func(c *runConfig) {
		c.classify = classify
	}
}

// WithSignals runs the command tree under a context canceled by the given
// signals (os.Interrupt and SIGTERM when none are given), so a command that
// honors cmd.Context() stops cleanly on Ctrl+C. When a signal ended the run the
// process exits with [ExitInterrupt] and prints nothing, whatever the command
// returned while it unwound.
func WithSignals(signals ...os.Signal) RunOption {
	return func(c *runConfig) {
		c.notify = true
		c.signals = signals
	}
}

// Run executes root with args and returns the process exit code. It prints the
// failure once, to stderr, prefixed with the command name, and a usage hint
// when the code says the invocation was wrong.
func Run(root *cobra.Command, args []string, stdout, stderr io.Writer, opts ...RunOption) int {
	var cfg runConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	ctx := context.Background()
	if cfg.notify {
		var stop context.CancelFunc
		ctx, stop = lifecycle.NotifyContext(ctx, cfg.signals...)
		defer stop()
	}

	err := root.ExecuteContext(ctx)
	if errors.Is(context.Cause(ctx), ErrInterrupted) {
		return ExitInterrupt
	}
	if err == nil {
		return ExitOK
	}
	// Cobra reports an unknown subcommand as a bare error, not through the flag
	// error function; it is a bad invocation, so it exits as a usage error.
	if strings.HasPrefix(err.Error(), "unknown command ") {
		err = NewUsageError("%v", err)
	}
	if cfg.classify != nil {
		err = cfg.classify(err)
	}
	fmt.Fprintln(stderr, root.Name()+":", err)
	if errors.Is(err, ErrInterrupted) {
		return ExitInterrupt
	}
	code := ExitCode(err)
	if code == ExitUsage {
		fmt.Fprintf(stderr, "Run '%s --help' for usage.\n", root.CommandPath())
	}
	return code
}

// Main runs root over os.Args and exits the process with [Run]'s code. A
// binary's main is expected to be this call and nothing else.
func Main(root *cobra.Command) {
	os.Exit(Run(root, os.Args[1:], os.Stdout, os.Stderr))
}
