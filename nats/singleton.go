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
// taken or the broker is unreachable for most of the lease, the job's context is
// canceled and the replica goes back to waiting, so two replicas never run the job for
// long at once. On shutdown the lease is released at once so another replica takes over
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
		revision, err := bucket.kv.Create(ctx, cfg.Name, []byte(holder))
		if err != nil {
			c.metrics.leader.WithLabelValues(cfg.Name).Set(0)
			pause(ctx, step)

			continue
		}

		c.metrics.leader.WithLabelValues(cfg.Name).Set(1)
		c.hold(ctx, bucket, cfg, holder, revision, job)
		c.metrics.leader.WithLabelValues(cfg.Name).Set(0)
		pause(ctx, step)
	}

	return nil
}

// hold runs the job while renewing the lease, and releases it when the job ends, the
// lease is lost or ctx ends.
func (c *Client) hold(
	ctx context.Context, bucket *lockBucket, cfg SingletonConfig, holder string, revision uint64,
	job func(ctx context.Context),
) {
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		job(jobCtx)
	}()

	ticker := time.NewTicker(bucket.ttl / 3)
	defer ticker.Stop()
	renewedAt := time.Now()
	owned := true

loop:
	for {
		select {
		case <-finished:
			break loop
		case <-ctx.Done():
			break loop
		case <-ticker.C:
			next, err := bucket.kv.Update(ctx, cfg.Name, []byte(holder), revision)
			switch {
			case err == nil:
				revision, renewedAt = next, time.Now()
			case isConflict(err):
				owned = false
				c.metrics.leaseLost.WithLabelValues(cfg.Name).Inc()
				c.cfg.Logger.Warn("singleton lease taken by another replica", "job", cfg.Name)
				break loop
			case time.Since(renewedAt) > bucket.ttl*2/3:
				// The broker has been out of reach for most of the lease: stop before
				// another replica takes over and both run the job.
				owned = false
				c.metrics.leaseLost.WithLabelValues(cfg.Name).Inc()
				c.cfg.Logger.Warn("singleton lease could not be renewed; stopping the job", "job", cfg.Name, "error", err)
				break loop
			}
		}
	}

	cancel()
	<-finished
	if owned {
		// Release even when ctx is canceled (shutdown), so the next holder does not wait it out.
		releaseCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), c.cfg.PublishTimeout)
		defer stop()
		_ = bucket.kv.Delete(releaseCtx, cfg.Name, jetstream.LastRevision(revision))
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
