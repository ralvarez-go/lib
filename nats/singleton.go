package natskit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"sync"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

const (
	// jitterDivisor bounds the retry jitter to a fifth of the wait.
	jitterDivisor = 5
	// holderIDBytes is the size of a random holder id.
	holderIDBytes = 8
	// leaseGuardDivisor sets the margin before the lease expires at which a holder
	// that cannot renew stops its job: a sixth of the lease.
	leaseGuardDivisor = 6
)

// lockBucket is a JetStream key-value bucket whose entries expire after ttl, so a
// holder that stops renewing loses its lease.
type lockBucket struct {
	kv  jetstream.KeyValue
	ttl time.Duration
}

// SingletonConfig names one job that must run on one replica at a time.
type SingletonConfig struct {
	// Bucket is a lock bucket made with EnsureLockBucket.
	Bucket string
	// Name is the job's key in the bucket, for example "retention".
	Name string
	// Holder identifies this replica in the bucket; empty means a random id.
	Holder string
}

// lease is the state of a lease this replica holds: the revision of the key and when
// the request that last wrote it was sent. The server stamps the key after that moment,
// so started plus the TTL is a time the lease cannot expire before.
type lease struct {
	started  time.Time
	revision uint64
}

// locks is the registry of lock buckets a client has ensured.
type locks struct {
	buckets map[string]*lockBucket
	mu      sync.Mutex
}

// EnsureLockBucket creates or updates a lock bucket whose leases last ttl. It is
// idempotent and safe from every replica; call it before RunSingleton. The bucket
// lives in memory: a broker restart drops every lease, so leadership is simply
// elected again.
func (c *Client) EnsureLockBucket(ctx context.Context, bucket string, ttl time.Duration) error {
	if ttl < time.Second {
		return errors.New("natskit: a lock bucket's ttl must be at least one second")
	}
	kv, err := c.js.CreateOrUpdateKeyValue(
		ctx,
		jetstream.KeyValueConfig{ //nolint:exhaustruct // the rest is the server default
			Bucket:  bucket,
			TTL:     ttl,
			Storage: jetstream.MemoryStorage,
		},
	)
	if err != nil {
		return fmt.Errorf("natskit: ensure lock bucket %s: %w", bucket, err)
	}

	c.locks.mu.Lock()
	defer c.locks.mu.Unlock()
	if c.locks.buckets == nil {
		c.locks.buckets = make(map[string]*lockBucket)
	}
	c.locks.buckets[bucket] = &lockBucket{kv: kv, ttl: ttl}

	return nil
}

// lockBucketFor returns an ensured bucket.
func (c *Client) lockBucketFor(name string) (*lockBucket, error) {
	c.locks.mu.Lock()
	defer c.locks.mu.Unlock()

	bucket, ok := c.locks.buckets[name]
	if !ok {
		return nil, fmt.Errorf("natskit: lock bucket %s was not ensured", name)
	}

	return bucket, nil
}

// RunSingleton runs job on exactly one replica at a time and blocks until ctx ends.
//
// A replica takes the lease by creating the job's key; the others wait and try again.
// The holder renews every third of the lease. If it cannot renew, because the key was
// taken or the broker is unreachable, the job's context is canceled a sixth of the lease
// before the lease can expire (measured from before the last renewal was sent, so a slow
// round trip only makes it earlier) and the replica goes back to waiting. The job is
// therefore told to stop before another replica can take the lease; how long it takes to
// obey is the job's own wind-down time, which should be shorter than that margin. On
// shutdown the lease is released at once so another replica takes over
// without waiting it out.
//
// job must block until its context ends (a loop on a ticker, for example). A job that
// returns while ctx is live gives up the lease and the replica competes for it again
// after a pause.
func (c *Client) RunSingleton(ctx context.Context, cfg SingletonConfig, job func(ctx context.Context)) error {
	bucket, err := c.lockBucketFor(cfg.Bucket)
	if err != nil {
		return err
	}
	holder := cfg.Holder
	if holder == "" {
		holder = randomID()
	}
	step := bucket.ttl / 3

	for ctx.Err() == nil {
		started := time.Now()
		revision, err := bucket.kv.Create(ctx, cfg.Name, []byte(holder))
		if err != nil {
			c.metrics.leader.WithLabelValues(cfg.Name).Set(0)
			pause(ctx, step)

			continue
		}

		c.metrics.leader.WithLabelValues(cfg.Name).Set(1)
		c.hold(ctx, bucket, cfg, holder, lease{revision: revision, started: started}, job)
		c.metrics.leader.WithLabelValues(cfg.Name).Set(0)
		pause(ctx, step)
	}

	return nil
}

// hold runs the job while renewing the lease, and releases it when the job ends, the
// lease is lost or ctx ends. When a renewal cannot be confirmed in time it cancels the
// job a guard interval before the lease could expire, so the job is told to stop before
// another replica can be elected.
func (c *Client) hold(
	ctx context.Context, bucket *lockBucket, cfg SingletonConfig, holder string, held lease,
	job func(ctx context.Context),
) {
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		job(jobCtx)
	}()

	guard := bucket.ttl / leaseGuardDivisor
	// stopAt is when the job must be told to stop if the lease has not been renewed.
	stopAt := func() time.Time { return held.started.Add(bucket.ttl - guard) }
	fence := time.NewTimer(time.Until(stopAt()))
	defer fence.Stop()

	ticker := time.NewTicker(bucket.ttl / 3)
	defer ticker.Stop()
	owned := true

loop:
	for {
		select {
		case <-finished:
			break loop
		case <-ctx.Done():
			break loop
		case <-fence.C:
			owned = false
			c.metrics.leaseLost.WithLabelValues(cfg.Name).Inc()
			c.cfg.Logger.Warn("singleton lease could not be renewed in time; stopping the job", "job", cfg.Name)
			break loop
		case <-ticker.C:
			sent := time.Now()
			// A renewal that outlasts the fence is useless: the job is stopped by then.
			renewCtx, stopRenew := context.WithDeadline(ctx, stopAt())
			next, err := bucket.kv.Update(renewCtx, cfg.Name, []byte(holder), held.revision)
			stopRenew()
			switch {
			case err == nil:
				held = lease{revision: next, started: sent}
				fence.Reset(time.Until(stopAt()))
			case isConflict(err):
				owned = false
				c.metrics.leaseLost.WithLabelValues(cfg.Name).Inc()
				c.cfg.Logger.Warn("singleton lease taken by another replica", "job", cfg.Name)
				break loop
			default:
				// Keep the job running and try again on the next tick; the fence stops it if
				// the lease can no longer be renewed in time.
				c.cfg.Logger.Warn("singleton lease renewal failed", "job", cfg.Name, "error", err)
			}
		}
	}

	cancel()
	<-finished
	if owned {
		// Release even when ctx is canceled (shutdown), so the next holder does not wait it out.
		releaseCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), c.cfg.PublishTimeout)
		defer stop()
		_ = bucket.kv.Delete(releaseCtx, cfg.Name, jetstream.LastRevision(held.revision))
	}
}

// isConflict reports whether the update failed because the key's revision moved on or the
// key is gone: the lease is no longer ours.
func isConflict(err error) bool {
	return errors.Is(err, jetstream.ErrKeyExists) || errors.Is(err, jetstream.ErrKeyNotFound) ||
		errors.Is(err, jetstream.ErrKeyDeleted)
}

// pause waits for d, plus a little jitter so replicas do not retry in step, or until ctx ends.
func pause(ctx context.Context, d time.Duration) {
	jitter := time.Duration(mrand.Int64N(int64(d/jitterDivisor) + 1))
	select {
	case <-ctx.Done():
	case <-time.After(d + jitter):
	}
}

// randomID is a short random holder id.
func randomID() string {
	raw := make([]byte, holderIDBytes)
	_, _ = rand.Read(raw)

	return hex.EncodeToString(raw)
}
