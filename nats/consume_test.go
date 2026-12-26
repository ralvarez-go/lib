package nats

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

// start runs a consume loop for the test and returns a stop function that waits
// for it to return.
func start(t *testing.T, c *Client, consumer jetstream.Consumer, concurrency int, handler Handler) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Consume(
			ctx,
			context.WithoutCancel(ctx),
			ConsumeConfig{Consumer: consumer, Handler: handler, Lane: "a", Concurrency: concurrency},
		)
	}()
	stop := func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)

	return stop
}

func TestPublishDeduplicatesOnTheMessageID(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()
	consumer := r.workQueue(c, time.Minute, 5)

	for range 3 {
		require.NoError(
			t,
			c.Publish(t.Context(), Message{Subject: "jobs.a", ID: "job-1", Lane: "a", Data: []byte("x")}),
		)
	}

	require.Eventually(t, func() bool {
		info, err := consumerInfo(t.Context(), c, consumer)

		return err == nil && info.NumPending == 1
	}, waitFor, tick, "three publishes with one id must store one message")
}

func TestConsumeAcksAHandledMessage(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()
	consumer := r.workQueue(c, time.Minute, 5)

	var got atomic.Value
	start(t, c, consumer, 1, func(_ context.Context, msg jetstream.Msg) Disposition {
		got.Store(string(msg.Data()))

		return Ack()
	})
	require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("hello")}))

	require.Eventually(t, func() bool {
		info, err := consumerInfo(t.Context(), c, consumer)

		return got.Load() == "hello" && err == nil && info.NumAckPending == 0 && info.NumPending == 0
	}, waitFor, tick)
}

func TestConsumeNakRedeliversAndTermDoesNot(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()
	consumer := r.workQueue(c, time.Minute, 5)

	var naks, terms atomic.Int32
	start(t, c, consumer, 1, func(_ context.Context, msg jetstream.Msg) Disposition {
		if string(msg.Data()) == "retry" {
			if naks.Add(1) < 3 {
				return Nak(10 * time.Millisecond)
			}

			return Ack()
		}
		terms.Add(1)

		return Term()
	})
	require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("retry")}))
	require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("bad")}))

	require.Eventually(t, func() bool { return naks.Load() == 3 }, waitFor, tick, "a nak'd message is delivered again")
	require.Never(
		t,
		func() bool { return terms.Load() > 1 },
		300*time.Millisecond,
		tick,
		"a terminated message is never redelivered",
	)
}

func TestConsumeBoundsConcurrency(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()
	consumer := r.workQueue(c, time.Minute, 5)

	const concurrency, total = 2, 6
	var running, peak, done atomic.Int32
	hold := make(chan struct{})
	var releaseHold sync.Once
	release := func() { releaseHold.Do(func() { close(hold) }) }
	start(t, c, consumer, concurrency, func(_ context.Context, _ jetstream.Msg) Disposition {
		now := running.Add(1)
		for {
			seen := peak.Load()
			if now <= seen || peak.CompareAndSwap(seen, now) {
				break
			}
		}
		<-hold
		running.Add(-1)
		done.Add(1)

		return Ack()
	})
	// If the gate below never passes, the cleanup must still free the parked
	// handlers; registered after start's cleanup, so it runs before stop.
	t.Cleanup(release)
	for range total {
		require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("x")}))
	}

	// Wait until every worker lane is busy so the overlap is real, then let
	// the handlers finish; a broken limiter shows up in peak, not in timing.
	require.Eventually(t, func() bool { return running.Load() >= concurrency }, waitFor, tick)
	release()
	require.Eventually(t, func() bool { return done.Load() == total }, waitFor, tick)
	require.LessOrEqual(t, peak.Load(), int32(concurrency))
}

func TestRunLetsInFlightHandlersFinishWithinTheDrain(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()
	consumer := r.workQueue(c, time.Minute, 5)

	started := make(chan struct{})
	release := make(chan struct{})
	var finished atomic.Bool
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		c.Run(ctx, 5*time.Second, func(ctx, handlerCtx context.Context) {
			c.Consume(
				ctx,
				handlerCtx,
				ConsumeConfig{
					Consumer:    consumer,
					Lane:        "a",
					Concurrency: 1,
					Handler: func(_ context.Context, _ jetstream.Msg) Disposition {
						close(started)
						<-release
						finished.Store(true)

						return Ack()
					},
				},
			)
		})
	}()
	require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("x")}))
	<-started
	cancel()

	// The drain must hold Run open while the handler is still in flight
	// instead of returning at once; the handler is released only after that
	// window, so a premature return fails here rather than in finished.
	require.Never(t, func() bool {
		select {
		case <-ran:
			return true
		default:
			return false
		}
	}, 300*time.Millisecond, tick, "Run returned while a handler was in flight")

	close(release)
	<-ran

	require.True(t, finished.Load(), "the drain must wait for the handler to finish")
	require.Eventually(t, func() bool {
		info, err := consumerInfo(t.Context(), c, consumer)

		return err == nil && info.NumAckPending == 0 && info.NumPending == 0
	}, waitFor, tick, "a handler that finished in the drain is acked")
}

func TestRunCancelsHandlersAfterTheDrainAndLeavesTheMessage(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()
	consumer := r.workQueue(c, 500*time.Millisecond, 5)

	started := make(chan struct{})
	var sawCancel atomic.Bool
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		c.Run(ctx, 100*time.Millisecond, func(ctx, handlerCtx context.Context) {
			c.Consume(
				ctx,
				handlerCtx,
				ConsumeConfig{
					Consumer:    consumer,
					Lane:        "a",
					Concurrency: 1,
					Handler: func(hctx context.Context, _ jetstream.Msg) Disposition {
						close(started)
						<-hctx.Done()
						sawCancel.Store(true)

						return Ack() // ignored: the handler context is canceled
					},
				},
			)
		})
	}()
	require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("x")}))
	<-started
	cancel()
	<-ran

	require.True(t, sawCancel.Load())
	info, err := consumerInfo(t.Context(), c, consumer)
	require.NoError(t, err)
	require.EqualValues(t, 1, uint64(max(info.NumAckPending, 0))+info.NumPending, "the message stays for redelivery")
}

func TestWatchMaxDeliverCountsTheAdvisory(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	reg := prometheus.NewRegistry()
	metrics, err := NewMetrics("svc", reg)
	require.NoError(t, err)
	cfg := r.config()
	cfg.Metrics = metrics
	c, err := Dial(cfg)
	require.NoError(t, err)
	t.Cleanup(c.Close)
	consumer := r.workQueue(c, 100*time.Millisecond, 2)

	var mu sync.Mutex
	var advised []string
	c.WatchMaxDeliver(t.Context(), "JOBS", func(name string) {
		mu.Lock()
		defer mu.Unlock()
		advised = append(advised, name)
	})
	require.NoError(t, c.Conn().Flush())

	// Never ack: the message reaches MaxDeliver and the server raises the advisory.
	start(t, c, consumer, 1, func(_ context.Context, _ jetstream.Msg) Disposition { return Leave() })
	require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("x")}))

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()

		return len(advised) > 0 && advised[0] == "jobs-a"
	}, waitFor, tick)
	require.Equal(t, 1.0, testutil.ToFloat64(metrics.maxDeliver.WithLabelValues("jobs-a")))
}

func TestPendingReportsTheBacklogAndSetsTheGauges(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	reg := prometheus.NewRegistry()
	metrics, err := NewMetrics("svc", reg)
	require.NoError(t, err)
	cfg := r.config()
	cfg.Metrics = metrics
	c, err := Dial(cfg)
	require.NoError(t, err)
	t.Cleanup(c.Close)
	consumer := r.workQueue(c, time.Minute, 5)

	for range 3 {
		require.NoError(t, c.Publish(t.Context(), Message{Subject: "jobs.a", Lane: "a", Data: []byte("x")}))
	}

	// The server updates a consumer's pending count a moment after the publish
	// is acknowledged, so the first read can see two of the three.
	require.Eventually(t, func() bool {
		pending, err := c.Pending(t.Context(), consumer, "a")

		return err == nil && pending == 3
	}, waitFor, tick)
	require.Equal(t, 3.0, testutil.ToFloat64(metrics.pending.WithLabelValues("a")))
	require.Equal(t, 3.0, testutil.ToFloat64(metrics.published.WithLabelValues("a")))
}

func TestNewMetricsRejectsADuplicateRegistration(t *testing.T) {
	t.Parallel()

	reg := prometheus.NewRegistry()
	_, err := NewMetrics("svc", reg)
	require.NoError(t, err)
	_, err = NewMetrics("svc", reg)
	require.ErrorContains(t, err, "register metrics")
}

// Pending runs beside Consume, which reopens its iterator on the same consumer
// handle. The vendor handle caches its info without a lock, so reading the
// backlog through that handle raced with Messages (go test -race).
func TestPendingDoesNotRaceWithAnIteratorOpeningOnTheSameConsumer(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()
	consumer := r.workQueue(c, time.Minute, 5)

	const rounds = 25
	var wg sync.WaitGroup
	for range rounds {
		wg.Go(func() {
			_, err := c.Pending(t.Context(), consumer, "a")
			require.NoError(t, err)
		})

		iter, err := consumer.Messages(jetstream.PullMaxMessages(1))
		require.NoError(t, err)
		iter.Stop()
	}
	wg.Wait()
}
