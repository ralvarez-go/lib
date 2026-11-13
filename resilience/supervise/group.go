package supervise

import (
	"context"
	"sync"
)

// Group supervises several functions concurrently, with errgroup-like
// semantics and no dependency on it. The first supervised function whose
// [Run] gives up (returns a non-nil error) cancels the group's context, which
// stops the others; [Group.Wait] returns that first error.
type Group struct {
	cancel  context.CancelCauseFunc
	err     error
	ctx     context.Context //nolint:containedctx // the group owns the derived context for its goroutines
	cfg     Config
	wg      sync.WaitGroup
	errOnce sync.Once
}

// NewGroup returns a Group and the context derived from ctx that its
// functions receive. The context is canceled when a function gives up or
// Wait returns. cfg is the default configuration of [Group.Go].
func NewGroup(ctx context.Context, cfg Config) (*Group, context.Context) {
	ctx, cancel := context.WithCancelCause(ctx)
	return &Group{cancel: cancel, ctx: ctx, cfg: cfg}, ctx
}

// Go supervises run under the group's default configuration.
func (g *Group) Go(name string, run func(ctx context.Context) error) {
	g.GoWith(name, g.cfg, run)
}

// GoWith supervises run under cfg instead of the group's default.
func (g *Group) GoWith(name string, cfg Config, run func(ctx context.Context) error) {
	g.wg.Go(func() {
		if err := Run(g.ctx, name, run, cfg); err != nil {
			g.errOnce.Do(func() {
				g.err = err
				g.cancel(err)
			})
		}
	})
}

// Wait blocks until every supervised function has returned, cancels the
// group's context and returns the first give-up error, or nil.
func (g *Group) Wait() error {
	g.wg.Wait()
	g.cancel(nil)
	return g.err
}
