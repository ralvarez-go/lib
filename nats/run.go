package natskit

import (
	"context"
	"sync"
	"time"
)

// Worker is one long-running loop of a service: a relay, a consume loop. It must
// return when ctx ends. handlerCtx outlives ctx for the drain.
type Worker func(ctx, handlerCtx context.Context)

// Run starts the workers and blocks until ctx ends and they have returned. After
// ctx ends the workers get drainTimeout to finish in-flight handlers; then
// handlerCtx is canceled, which makes handlers leave their messages for
// redelivery, and Run waits for the workers to return.
func (c *Client) Run(ctx context.Context, drainTimeout time.Duration, workers ...Worker) {
	handlerCtx, cancelHandlers := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelHandlers()

	var wg sync.WaitGroup
	for _, worker := range workers {
		wg.Go(func() { worker(ctx, handlerCtx) })
	}

	<-ctx.Done()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(drainTimeout):
		c.cfg.Logger.Warn("nats drain timed out; canceling in-flight handlers")
		cancelHandlers()
		<-done
	}
}
