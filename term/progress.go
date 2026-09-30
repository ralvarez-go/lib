package termkit

import "context"

type (
	// Progress reports how far a long-running command has gotten, so a session
	// can render a progress bar instead of a bare spinner. A command reaches it
	// through the context its RunFunc is handed: ProgressFromContext(ctx)
	// returns the reporter the session installed, or nil outside a session.
	//
	// Report may be called from any goroutine, so an implementation must be
	// safe for concurrent use.
	Progress interface {
		// Report records progress: done of total units, with an optional
		// label. A non-positive total means the amount is unknown.
		Report(done, total int, label string)
	}

	// ProgressFunc adapts a function to Progress. A nil ProgressFunc is a
	// no-op, so a command can report unconditionally.
	ProgressFunc func(done, total int, label string)
)

// progressKey is the private context key under which a session carries the
// Progress to the command being run in-process.
type progressKey struct{}

// Report implements Progress.
func (f ProgressFunc) Report(done, total int, label string) {
	if f != nil {
		f(done, total, label)
	}
}

// WithProgress returns a context carrying p, so a command's own code can report
// progress. A nil p leaves the context unchanged.
func WithProgress(ctx context.Context, p Progress) context.Context {
	if p == nil {
		return ctx
	}

	return context.WithValue(ctx, progressKey{}, p)
}

// ProgressFromContext returns the progress reporter stored by WithProgress, or
// nil when none is present (a normal CLI run).
//
//nolint:ireturn // Progress is the public reporter interface; nil means none present
func ProgressFromContext(ctx context.Context) Progress {
	if ctx == nil {
		return nil
	}
	if p, ok := ctx.Value(progressKey{}).(Progress); ok {
		return p
	}

	return nil
}
