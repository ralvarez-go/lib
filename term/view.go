package termkit

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// captureKey is the private context key under which a session carries the
// Capture to the command being run in-process.
type captureKey struct{}

// viewAnnotation marks a command as safe to render inside a TUI.
const viewAnnotation = "termkit:view"

// destructiveAnnotation marks a command as changing state.
const destructiveAnnotation = "termkit:destructive"

// MarkTableView flags cmd as safe to render inside a TUI: read-only and
// non-interactive, so a session can run it in-process and render its
// captured table(s)/messages natively instead of handing it the terminal.
func MarkTableView(cmd *cobra.Command) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[viewAnnotation] = "table"
}

// IsTableView reports whether cmd was marked with MarkTableView.
func IsTableView(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Annotations[viewAnnotation] == "table"
}

// MarkDestructive flags cmd as changing or deleting data, so a session asks
// for confirmation before running it (unless the flags already carry --yes).
func MarkDestructive(cmd *cobra.Command) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[destructiveAnnotation] = "true"
}

// IsDestructive reports whether cmd was marked with MarkDestructive.
func IsDestructive(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Annotations[destructiveAnnotation] == "true"
}

// WithCapture returns a context carrying c, so a command's own print helpers
// can record into it instead of rendering to stdout. A nil c leaves the
// context unchanged.
func WithCapture(ctx context.Context, c *Capture) context.Context {
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, captureKey{}, c)
}

// CaptureFromContext returns the capture stored by WithCapture, or nil when
// none is present (a normal CLI run).
func CaptureFromContext(ctx context.Context) *Capture {
	if ctx == nil {
		return nil
	}
	c, ok := ctx.Value(captureKey{}).(*Capture)
	if !ok {
		return nil
	}
	return c
}

// ResetFlags puts cmd's own flags back to their defaults. cobra keeps flag
// values between Execute calls in one process, so without this a second
// in-process run of the same command would silently reuse the first run's
// values (or stay stuck printing help after a --help run).
func ResetFlags(cmd *cobra.Command) {
	// Reset a context left by a previous run so the current context (with or
	// without a capture) applies to this command again.
	cmd.SetContext(context.Background())
	cmd.NonInheritedFlags().VisitAll(func(flag *pflag.Flag) {
		if slice, ok := flag.Value.(pflag.SliceValue); ok {
			//nolint:errcheck // replacing with an empty slice cannot fail
			slice.Replace(nil)
		} else {
			//nolint:errcheck // re-parsing the flag's own default cannot fail
			flag.Value.Set(flag.DefValue)
		}
		flag.Changed = false
	})
}
