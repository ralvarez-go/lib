package natskit

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

const leaseTTL = 1200 * time.Millisecond

// replica runs a singleton job on its own client and counts how many replicas run it at once.
type replica struct {
	client  *Client
	cancel  context.CancelFunc
	done    chan struct{}
	running atomic.Int32
}

func (r *rig) replica(running, peak *atomic.Int32) *replica {
	r.t.Helper()

	c := r.client()
	require.NoError(r.t, c.EnsureLockBucket(r.t.Context(), "locks", leaseTTL))
	rep := &replica{client: c, done: make(chan struct{})}
	ctx, cancel := context.WithCancel(r.t.Context())
	rep.cancel = cancel
	go func() {
		defer close(rep.done)
		_ = c.RunSingleton(ctx, SingletonConfig{Bucket: "locks", Name: "prune"}, func(jobCtx context.Context) {
			rep.running.Add(1)
			now := running.Add(1)
			for {
				seen := peak.Load()
				if now <= seen || peak.CompareAndSwap(seen, now) {
					break
				}
			}
			<-jobCtx.Done()
			running.Add(-1)
			rep.running.Add(-1)
		})
	}()
	r.t.Cleanup(func() {
		cancel()
		<-rep.done
	})

	return rep
}

func TestOnlyOneReplicaRunsASingleton(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	var running, peak atomic.Int32
	a, b, c := r.replica(&running, &peak), r.replica(&running, &peak), r.replica(&running, &peak)

	require.Eventually(t, func() bool { return running.Load() == 1 }, waitFor, tick)
	require.Never(t, func() bool { return running.Load() > 1 }, 2*leaseTTL, 20*time.Millisecond, "never two at once")
	require.EqualValues(t, 1, peak.Load())
	require.EqualValues(t, 1, a.running.Load()+b.running.Load()+c.running.Load())
}

func TestAStoppedHolderHandsOverAtOnce(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	var running, peak atomic.Int32
	a, b := r.replica(&running, &peak), r.replica(&running, &peak)
	require.Eventually(t, func() bool { return running.Load() == 1 }, waitFor, tick)

	holder, other := a, b
	if b.running.Load() == 1 {
		holder, other = b, a
	}
	stopped := time.Now()
	holder.cancel()
	<-holder.done

	require.Eventually(t, func() bool { return other.running.Load() == 1 }, waitFor, tick)
	require.Less(
		t,
		time.Since(stopped),
		leaseTTL,
		"a graceful stop releases the lease; the next holder does not wait it out",
	)
	require.EqualValues(t, 1, peak.Load())
}

func TestACrashedHolderIsReplacedWhenItsLeaseExpires(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	var running, peak atomic.Int32
	a, b := r.replica(&running, &peak), r.replica(&running, &peak)
	require.Eventually(t, func() bool { return running.Load() == 1 }, waitFor, tick)

	holder, other := a, b
	if b.running.Load() == 1 {
		holder, other = b, a
	}
	// A crash: the connection drops with no release. The job in the dead process is gone with it.
	holder.client.Close()

	require.Eventually(
		t,
		func() bool { return other.running.Load() == 1 },
		waitFor,
		tick,
		"the lease expires and the other replica takes over",
	)
}

func TestALostLeaseStopsTheJob(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	var running, peak atomic.Int32
	a := r.replica(&running, &peak)
	require.Eventually(t, func() bool { return a.running.Load() == 1 }, waitFor, tick)

	// Someone else's write moves the key's revision on: the holder's next renewal conflicts.
	other := r.client()
	require.NoError(t, other.EnsureLockBucket(t.Context(), "locks", leaseTTL))
	bucket, err := other.lockBucketFor("locks")
	require.NoError(t, err)
	_, err = bucket.kv.Put(t.Context(), "prune", []byte("usurper"))
	require.NoError(t, err)

	require.Eventually(
		t,
		func() bool { return a.running.Load() == 0 },
		waitFor,
		tick,
		"the job's context is canceled when the lease is lost",
	)
}

func TestASingletonNeedsAnEnsuredBucket(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()

	err := c.RunSingleton(t.Context(), SingletonConfig{Bucket: "nope", Name: "x"}, func(context.Context) {})
	require.ErrorContains(t, err, "was not ensured")
	require.ErrorContains(t, c.EnsureLockBucket(t.Context(), "short", time.Millisecond), "at least one second")
}

func TestTheLeaderGaugeShowsWhoHoldsTheLease(t *testing.T) {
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
	require.NoError(t, c.EnsureLockBucket(t.Context(), "locks", leaseTTL))

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = c.RunSingleton(
			ctx,
			SingletonConfig{Bucket: "locks", Name: "prune"},
			func(jobCtx context.Context) { <-jobCtx.Done() },
		)
	}()
	require.Eventually(
		t,
		func() bool { return testutil.ToFloat64(metrics.leader.WithLabelValues("prune")) == 1 },
		waitFor,
		tick,
	)
	cancel()
	<-done
	require.Equal(t, 0.0, testutil.ToFloat64(metrics.leader.WithLabelValues("prune")))
}

// A holder that cannot reach the broker must tell its job to stop before the lease
// can expire, or the next elected replica runs the job beside it. Before the guard
// the holder noticed only at the first renewal tick past two thirds of the lease and
// then waited out the failed request, so it stopped at or after the expiry.
func TestAHolderCutOffFromTheBrokerStopsBeforeItsLeaseCanExpire(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	const ttl = 6 * time.Second
	c := r.client()
	require.NoError(t, c.EnsureLockBucket(t.Context(), "locks", ttl))

	started := make(chan time.Time, 1)
	stopped := make(chan time.Time, 1)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() {
		cancel()
		<-done
	})

	leaseTaken := time.Now()
	go func() {
		defer close(done)
		_ = c.RunSingleton(ctx, SingletonConfig{Bucket: "locks", Name: "prune"}, func(jobCtx context.Context) {
			started <- time.Now()
			<-jobCtx.Done()
			stopped <- time.Now()
		})
	}()

	select {
	case <-started:
	case <-time.After(waitFor):
		t.Fatal("the job never started")
	}
	r.srv.Shutdown()

	select {
	case at := <-stopped:
		require.Less(t, at.Sub(leaseTaken), ttl, "the job must stop before the lease can expire")
	case <-time.After(2 * ttl):
		t.Fatal("the job was never told to stop")
	}
}
