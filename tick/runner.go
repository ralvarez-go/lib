package tick

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Runner is a periodic job running in the background, created by [Start].
type Runner struct {
	err    error
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

// Start validates the arguments and runs [Every] in a new goroutine, returning
// a [Runner] to stop it. The runner also stops when ctx is canceled or, with
// [Config.StopOnError], after the first failed run. It returns the same
// validation errors as [Every] without starting anything.
func Start(ctx context.Context, interval time.Duration, cfg Config, fn func(context.Context) error) (*Runner, error) {
	if err := cfg.Validate(interval); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, ErrNilFunc
	}
	ctx, cancel := context.WithCancel(ctx)
	r := &Runner{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(r.done)
		defer cancel()
		r.err = Every(ctx, interval, cfg, fn)
	}()
	return r, nil
}

// Done is closed once the loop has exited and no run is in flight.
func (r *Runner) Done() <-chan struct{} { return r.done }

// Err returns the error that ended the loop (only possible with
// [Config.StopOnError]), or nil. It blocks until [Runner.Done] is closed.
func (r *Runner) Err() error {
	<-r.done
	return r.err
}

// Stop cancels the runner and waits for the in-flight run, if any, to return.
// The job sees its context canceled, so it should return promptly. If ctx
// ends before the run returns, Stop returns ctx's error wrapped; the goroutine
// keeps running until the job returns. Otherwise it returns [Runner.Err].
// Stop is safe to call several times and concurrently.
func (r *Runner) Stop(ctx context.Context) error {
	r.once.Do(r.cancel)
	select {
	case <-r.done:
		return r.err
	case <-ctx.Done():
		return fmt.Errorf("tick: waiting for in-flight run: %w", ctx.Err())
	}
}
