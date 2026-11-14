package nats

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

// testLogger discards the retry records.
func testLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestKVRoundTrip(t *testing.T) {
	t.Parallel()

	rig := newRig(t)
	client := rig.client()
	ctx := context.Background()

	bucket, err := client.JetStream().CreateKeyValue(ctx, jetstream.KeyValueConfig{Bucket: "kv-test"})
	require.NoError(t, err)

	kv := NewKV(bucket, KVConfig{Logger: testLogger()})

	require.NoError(t, kv.Put(ctx, "device-1", []byte("payload")))

	got, err := kv.Get(ctx, "device-1")
	require.NoError(t, err)
	require.Equal(t, "payload", string(got))

	keys, err := kv.Keys(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"device-1"}, keys)

	require.NoError(t, kv.Delete(ctx, "device-1"))

	_, err = kv.Get(ctx, "device-1")
	require.ErrorIs(t, err, jetstream.ErrKeyNotFound)
}

// fakeEntry stands in for a bucket entry; only Value is read.
type fakeEntry struct {
	jetstream.KeyValueEntry
	value []byte
}

func (e fakeEntry) Value() []byte { return e.value }

// flakyKV fails the first failures Get calls with err; the embedded nil
// interface satisfies the rest of jetstream.KeyValue.
type flakyKV struct {
	jetstream.KeyValue
	err      error
	failures int
	calls    int
}

//nolint:ireturn // the vendor interface is the point
func (f *flakyKV) Get(context.Context, string) (jetstream.KeyValueEntry, error) {
	f.calls++
	if f.calls <= f.failures {
		return nil, f.err
	}

	return fakeEntry{value: []byte("v")}, nil
}

func TestKVRetriesTransientErrors(t *testing.T) {
	t.Parallel()

	fake := &flakyKV{err: nats.ErrTimeout, failures: 2, calls: 0}
	kv := NewKV(fake, KVConfig{
		Logger: testLogger(), Retries: 3, BackoffMin: time.Millisecond, BackoffMax: 2 * time.Millisecond,
	})

	got, err := kv.Get(context.Background(), "key")
	require.NoError(t, err)
	require.Equal(t, "v", string(got))
	require.Equal(t, 3, fake.calls, "two retries plus the successful attempt")
}

func TestKVDoesNotRetryPermanentErrors(t *testing.T) {
	t.Parallel()

	fake := &flakyKV{err: jetstream.ErrKeyNotFound, failures: 5, calls: 0}
	kv := NewKV(fake, KVConfig{
		Logger: testLogger(), Retries: 3, BackoffMin: time.Millisecond, BackoffMax: 2 * time.Millisecond,
	})

	_, err := kv.Get(context.Background(), "key")
	require.ErrorIs(t, err, jetstream.ErrKeyNotFound)
	require.Equal(t, 1, fake.calls, "a missing key is not retried")
}

func TestKVStopsAfterRetries(t *testing.T) {
	t.Parallel()

	fake := &flakyKV{err: nats.ErrTimeout, failures: 5, calls: 0}
	kv := NewKV(fake, KVConfig{
		Logger: testLogger(), Retries: 1, BackoffMin: time.Millisecond, BackoffMax: 2 * time.Millisecond,
	})

	_, err := kv.Get(context.Background(), "key")
	require.ErrorIs(t, err, nats.ErrTimeout)
	require.Equal(t, 2, fake.calls, "the first attempt and one retry")
}
