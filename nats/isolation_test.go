package nats

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

// The permission model a per-app NATS user runs under (homelab/nats/services.tsv, R80): one app may
// publish only its own subjects, create exactly one consumer bound to its own filter on a stream
// another service owns, and subscribe only to its own reply inbox. These tests build the same
// allow-lists on an in-process server and prove an app cannot reach past them. The homelab
// renderer must produce these grants and no others.

const (
	eventsStream = "EVENTS"
	appFinance   = "finance"
	appGym       = "ralvagym"
	denied       = 1500 * time.Millisecond
)

// isolationRig is a server with an owner (full access, owns EVENTS) and two apps.
type isolationRig struct {
	t   *testing.T
	url string
	dir string
}

// appGrants is the allow-list of an app that reads its own filtered consumer of EVENTS.
func appGrants(app string) *server.Permissions {
	consumer := app + "-events"
	filter := "ralvarez.notifier.event.v1." + app + ".>"

	return &server.Permissions{ //nolint:exhaustruct // the response permission is not used
		Publish: &server.SubjectPermission{Allow: []string{ //nolint:exhaustruct // no deny list
			"ralvarez." + app + ".>",
			"$JS.API.CONSUMER.CREATE." + eventsStream + "." + consumer + "." + filter,
			"$JS.API.CONSUMER.INFO." + eventsStream + "." + consumer,
			"$JS.API.CONSUMER.MSG.NEXT." + eventsStream + "." + consumer,
			"$JS.ACK." + eventsStream + "." + consumer + ".>",
		}},
		Subscribe: &server.SubjectPermission{
			Allow: []string{"_INBOX." + app + ".>"},
		}, //nolint:exhaustruct // no deny list
	}
}

func newIsolationRig(t *testing.T) *isolationRig {
	t.Helper()

	users := make([]*server.User, 0, 3)
	//nolint:exhaustruct,gosec // test server fixture, no limits
	users = append(users, &server.User{Username: "notifier", Password: "pw-notifier"})
	for _, app := range []string{appFinance, appGym} {
		users = append(
			users,
			&server.User{Username: app, Password: "pw-" + app, Permissions: appGrants(app)},
		) //nolint:exhaustruct // no limits
	}
	srv, err := server.NewServer(&server.Options{ //nolint:exhaustruct // only what the test needs
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(),
		NoLog: true, NoSigs: true, Users: users,
	})
	require.NoError(t, err)
	go srv.Start()
	require.True(t, srv.ReadyForConnections(waitFor), "the in-process nats server did not start")
	t.Cleanup(func() {
		srv.Shutdown()
		srv.WaitForShutdown()
	})

	return &isolationRig{t: t, url: srv.ClientURL(), dir: t.TempDir()}
}

// dial connects as user with its own metrics, so a test can read the violation counter.
func (r *isolationRig) dial(user string) (*Client, *Metrics) {
	r.t.Helper()

	passFile := filepath.Join(r.dir, user+".pw")
	require.NoError(r.t, os.WriteFile(passFile, []byte("pw-"+user+"\n"), 0o600))
	metrics, err := NewMetrics("test_"+user, prometheus.NewRegistry())
	require.NoError(r.t, err)
	c, err := Dial(Config{ //nolint:exhaustruct // defaults for the rest
		URL: r.url, User: user, PasswordFile: passFile, Name: user, Metrics: metrics,
		ConnectTimeout: 2 * time.Second, PublishTimeout: denied,
	})
	require.NoError(r.t, err)
	r.t.Cleanup(c.Close)

	return c, metrics
}

// seed creates EVENTS as its owner and publishes two events for each app.
func (r *isolationRig) seed() {
	r.t.Helper()

	owner, _ := r.dial("notifier")
	require.NoError(
		r.t,
		owner.EnsureStream(r.t.Context(), jetstream.StreamConfig{ //nolint:exhaustruct // the rest is the server default
			Name: eventsStream, Subjects: []string{"ralvarez.notifier.event.v1.>"}, Storage: jetstream.FileStorage,
		}),
	)
	for _, app := range []string{appFinance, appGym} {
		for _, kind := range []string{"failed", "sent"} {
			require.NoError(r.t, owner.Publish(r.t.Context(), Message{
				Subject: "ralvarez.notifier.event.v1." + app + ".delivery." + kind, Lane: "events", Data: []byte(app),
			}))
		}
	}
}

func shortCtx(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), denied)
	t.Cleanup(cancel)

	return ctx
}

func violations(t *testing.T, m *Metrics) float64 {
	t.Helper()

	return testutil.ToFloat64(m.permissionViolations)
}

func TestAppUserSeesOnlyItsOwnEvents(t *testing.T) {
	t.Parallel()

	rig := newIsolationRig(t)
	rig.seed()
	finance, _ := rig.dial(appFinance)

	consumer, err := finance.EnsureConsumer(
		shortCtx(t),
		eventsStream,
		jetstream.ConsumerConfig{ //nolint:exhaustruct // the rest is the server default
			Durable:       "finance-events",
			FilterSubject: "ralvarez.notifier.event.v1.finance.>",
			AckPolicy:     jetstream.AckExplicitPolicy,
		},
	)
	require.NoError(t, err)

	batch, err := consumer.FetchNoWait(10)
	require.NoError(t, err)
	var got []string
	for msg := range batch.Messages() {
		got = append(got, msg.Subject())
		require.NoError(t, msg.Ack())
	}
	require.ElementsMatch(t, []string{
		"ralvarez.notifier.event.v1.finance.delivery.failed",
		"ralvarez.notifier.event.v1.finance.delivery.sent",
	}, got, "an app must receive its own events and nobody else's")
}

func TestAppUserCannotReachPastItsGrants(t *testing.T) {
	t.Parallel()

	rig := newIsolationRig(t)
	rig.seed()
	finance, fm := rig.dial(appFinance)
	gym, _ := rig.dial(appGym)

	// One real consumer for ralvagym, so finance has something to try to read.
	_, err := gym.EnsureConsumer(
		shortCtx(t),
		eventsStream,
		jetstream.ConsumerConfig{ //nolint:exhaustruct // the rest is the server default
			Durable:       "ralvagym-events",
			FilterSubject: "ralvarez.notifier.event.v1.ralvagym.>",
			AckPolicy:     jetstream.AckExplicitPolicy,
		},
	)
	require.NoError(t, err)

	tests := []struct {
		attempt func() error
		name    string
	}{
		{name: "the other app's filter", attempt: func() error {
			_, err := finance.EnsureConsumer(
				shortCtx(t),
				eventsStream,
				jetstream.ConsumerConfig{ //nolint:exhaustruct // the rest is the server default
					Durable:       "finance-events",
					FilterSubject: "ralvarez.notifier.event.v1.ralvagym.>",
					AckPolicy:     jetstream.AckExplicitPolicy,
				},
			)

			return err
		}},
		{name: "no filter at all", attempt: func() error {
			_, err := finance.EnsureConsumer(
				shortCtx(t),
				eventsStream,
				jetstream.ConsumerConfig{ //nolint:exhaustruct // the rest is the server default
					Durable: "finance-events", AckPolicy: jetstream.AckExplicitPolicy,
				},
			)

			return err
		}},
		{name: "another consumer name", attempt: func() error {
			_, err := finance.EnsureConsumer(
				shortCtx(t),
				eventsStream,
				jetstream.ConsumerConfig{ //nolint:exhaustruct // the rest is the server default
					Durable:       "snoop",
					FilterSubject: "ralvarez.notifier.event.v1.finance.>",
					AckPolicy:     jetstream.AckExplicitPolicy,
				},
			)

			return err
		}},
		{name: "the other app's consumer", attempt: func() error {
			_, err := finance.JetStream().Consumer(shortCtx(t), eventsStream, "ralvagym-events")
			if err != nil {
				return fmt.Errorf("consumer info: %w", err)
			}

			return nil
		}},
		{name: "the other app's subject", attempt: func() error {
			return finance.Publish(t.Context(), Message{
				Subject: "ralvarez.ralvagym.app-audit.v1.event", Lane: "forged", Data: []byte("forged"),
			})
		}},
		{name: "the notifier's subject", attempt: func() error {
			return finance.Publish(t.Context(), Message{
				Subject: "ralvarez.notifier.event.v1.finance.delivery.sent", Lane: "forged", Data: []byte("forged"),
			})
		}},
	}
	for _, tc := range tests {
		before := violations(t, fm)
		require.Error(t, tc.attempt(), tc.name)
		require.Eventually(t, func() bool { return violations(t, fm) > before }, waitFor, tick,
			"%s: the refusal must be counted, a refused call only times out", tc.name)
	}
}

func TestAppUserCannotListenOnTheSharedInbox(t *testing.T) {
	t.Parallel()

	rig := newIsolationRig(t)
	gym, gm := rig.dial(appGym)

	_, err := gym.Conn().SubscribeSync("_INBOX.>")
	require.NoError(t, err, "the server refuses it asynchronously, not at the call")
	require.NoError(t, gym.Conn().Flush())
	require.Eventually(t, func() bool { return violations(t, gm) >= 1 }, waitFor, tick)
}

func TestDialRepliesOnTheUsersOwnInbox(t *testing.T) {
	t.Parallel()

	rig := newIsolationRig(t)
	finance, _ := rig.dial(appFinance)

	require.Contains(t, finance.Conn().NewRespInbox(), "_INBOX.finance.")
}
