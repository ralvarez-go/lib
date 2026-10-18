package natskit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

const (
	testUser     = "svc"
	testPassword = "correct-horse"
	waitFor      = 15 * time.Second
	tick         = 10 * time.Millisecond
)

// rig is an in-process JetStream server and a password file for it.
type rig struct {
	t        *testing.T
	srv      *server.Server
	url      string
	passFile string
}

// newRig starts an authenticated server that is shut down with the test.
func newRig(t *testing.T) *rig {
	t.Helper()

	srv, err := server.NewServer(&server.Options{ //nolint:exhaustruct // only what the test needs
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(),
		NoLog: true, NoSigs: true, Username: testUser, Password: testPassword,
	})
	require.NoError(t, err)
	go srv.Start()
	require.True(t, srv.ReadyForConnections(waitFor), "the in-process nats server did not start")
	t.Cleanup(func() {
		srv.Shutdown()
		srv.WaitForShutdown()
	})

	passFile := filepath.Join(t.TempDir(), "nats-password")
	require.NoError(t, os.WriteFile(passFile, []byte(testPassword+"\n"), 0o600))

	return &rig{t: t, srv: srv, url: srv.ClientURL(), passFile: passFile}
}

// config is a client config aimed at the rig's server.
func (r *rig) config() Config {
	return Config{ //nolint:exhaustruct // defaults for the rest
		URL: r.url, User: testUser, PasswordFile: r.passFile, Name: "natskit-test",
		ConnectTimeout: 2 * time.Second,
	}
}

// client dials the rig's server and closes the client with the test.
func (r *rig) client() *Client {
	r.t.Helper()

	c, err := Dial(r.config())
	require.NoError(r.t, err)
	r.t.Cleanup(c.Close)

	return c
}

// workQueue ensures a work-queue stream "JOBS" on "jobs.*" with a durable
// consumer "jobs-a" and returns the consumer.
func (r *rig) workQueue( //nolint:ireturn // the vendor interface is the point
	c *Client,
	ackWait time.Duration,
	maxDeliver int,
) jetstream.Consumer {
	r.t.Helper()

	require.NoError(
		r.t,
		c.EnsureStream(r.t.Context(), jetstream.StreamConfig{ //nolint:exhaustruct // the rest is the server default
			Name: "JOBS", Subjects: []string{"jobs.*"}, Retention: jetstream.WorkQueuePolicy,
			Storage: jetstream.FileStorage, Duplicates: time.Minute,
		}),
	)
	consumer, err := c.EnsureConsumer(
		r.t.Context(),
		"JOBS",
		jetstream.ConsumerConfig{ //nolint:exhaustruct // the rest is the server default
			Durable: "jobs-a", FilterSubject: "jobs.a", AckPolicy: jetstream.AckExplicitPolicy,
			AckWait: ackWait, MaxDeliver: maxDeliver,
		},
	)
	require.NoError(r.t, err)

	return consumer
}

// consumerInfo reads a consumer's live info through a fresh handle. The vendor
// handle's own Info writes a cached field that Messages reads without a lock, so
// a test that polls Info on the handle a Consume loop uses would race with it.
func consumerInfo(ctx context.Context, c *Client, consumer jetstream.Consumer) (*jetstream.ConsumerInfo, error) {
	named := consumer.CachedInfo()
	fresh, err := c.js.Consumer(ctx, named.Stream, named.Name)
	if err != nil {
		return nil, err //nolint:wrapcheck // a test helper
	}

	return fresh.CachedInfo(), nil
}
