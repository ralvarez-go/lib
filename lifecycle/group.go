package lifecycle

import (
	"context"
	"errors"
	"sync"
)

// Group runs services concurrently, like an errgroup without the
// dependency. The first service to fail cancels the shared context so its
// siblings shut down gracefully, and [Group.Wait] reports the failure by
// service name. A service that returns nil does not cancel the others.
type Group struct {
	parent context.Context //nolint:containedctx // a Group is a scoped lifetime, like errgroup
	ctx    context.Context //nolint:containedctx // a Group is a scoped lifetime, like errgroup
	cancel context.CancelCauseFunc
	errs   []error
	wg     sync.WaitGroup
	mu     sync.Mutex
}

// ServiceError is the failure of one named service in a [Group].
type ServiceError struct {
	// Err is the error the service returned.
	Err error

	// Name is the name the service was registered under.
	Name string
}

// Error implements error.
func (e *ServiceError) Error() string {
	return "service " + e.Name + ": " + e.Err.Error()
}

// Unwrap returns the service's own error.
func (e *ServiceError) Unwrap() error { return e.Err }

// NewGroup returns a Group whose services share a context derived from
// parent.
func NewGroup(parent context.Context) *Group {
	ctx, cancel := context.WithCancelCause(parent)

	return &Group{parent: parent, ctx: ctx, cancel: cancel}
}

// Context returns the shared context that is canceled on the first failure
// or when the parent is canceled.
func (g *Group) Context() context.Context { return g.ctx }

// Go runs fn as the service called name. fn receives the shared context and
// should return when it is canceled. A non-nil error that is not merely the
// consequence of the shared context being canceled is recorded and cancels
// the context. Go must not be called after [Group.Wait] has returned.
func (g *Group) Go(name string, fn func(ctx context.Context) error) {
	g.wg.Go(func() {
		err := fn(g.ctx)
		if err == nil {
			return
		}
		if errors.Is(err, context.Canceled) && g.ctx.Err() != nil {
			return
		}

		g.mu.Lock()
		g.errs = append(g.errs, &ServiceError{Name: name, Err: err})
		g.mu.Unlock()
		g.cancel(err)
	})
}

// Wait blocks until every service has returned and cancels the shared
// context. It returns the recorded failures, first failure first, joined
// with [errors.Join] when there are several; each is a [*ServiceError]. With
// no failure it returns [ErrInterrupted] if the parent was canceled by a
// signal from [NotifyContext], and nil otherwise.
func (g *Group) Wait() error {
	g.wg.Wait()
	g.cancel(context.Canceled)

	g.mu.Lock()
	defer g.mu.Unlock()

	switch len(g.errs) {
	case 0:
		return Finish(g.parent, nil)
	case 1:
		return g.errs[0]
	default:
		return errors.Join(g.errs...) //nolint:wrapcheck // each error is already a ServiceError
	}
}
