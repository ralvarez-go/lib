package termkit

import (
	"context"
	"slices"
	"sort"
	"strings"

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

// formExcludeAnnotation lists a command's flags that a session form omits,
// while leaving them available on the command line and in --help.
const formExcludeAnnotation = "termkit:form-excluded"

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

// ExcludeFormFlags marks cmd's named flags as omitted from a form built for
// it — a flag a form cannot express (e.g. --output, or a time like --start),
// without hiding it from the command line or --help. It is safe to call more
// than once; names accumulate.
func ExcludeFormFlags(cmd *cobra.Command, names ...string) {
	if cmd == nil || len(names) == 0 {
		return
	}
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	set := map[string]bool{}
	for n := range strings.FieldsSeq(cmd.Annotations[formExcludeAnnotation]) {
		set[n] = true
	}
	for _, n := range names {
		if n != "" {
			set[n] = true
		}
	}
	ordered := make([]string, 0, len(set))
	for n := range set {
		ordered = append(ordered, n)
	}
	sort.Strings(ordered)
	cmd.Annotations[formExcludeAnnotation] = strings.Join(ordered, " ")
}

// FormExcluded reports whether cmd's flag name was marked with
// ExcludeFormFlags.
func FormExcluded(cmd *cobra.Command, name string) bool {
	if cmd == nil || name == "" {
		return false
	}
	return slices.Contains(strings.Fields(cmd.Annotations[formExcludeAnnotation]), name)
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

// InCapture reports whether ctx carries a capture — i.e. the command is running
// inside an interactive session rather than on a normal terminal. It is the
// predicate a command uses to skip prompts and route diagnostics to stderr.
func InCapture(ctx context.Context) bool {
	return CaptureFromContext(ctx) != nil
}

// ResetFlagsFor resets cmd's flags and points it at ctx, so an in-process run
// starts from a clean slate with the caller's capture and progress context.
// ResetFlags alone clears the command's context, so a caller that forgets to
// restore one silently drops a session's capture; prefer this helper.
func ResetFlagsFor(ctx context.Context, cmd *cobra.Command) {
	//nolint:contextcheck // ResetFlags clears the context on purpose; ctx is restored below
	ResetFlags(cmd)
	if ctx != nil {
		cmd.SetContext(ctx)
	}
}

// ResetFlags puts cmd's own flags back to their defaults. cobra keeps flag
// values between Execute calls in one process, so without this a second
// in-process run of the same command would silently reuse the first run's
// values (or stay stuck printing help after a --help run). It also clears the
// command's context; use ResetFlagsFor to restore one in the same call.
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
