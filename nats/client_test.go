package natskit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

func TestDialRequiresURLAndPasswordFile(t *testing.T) {
	t.Parallel()

	_, err := Dial(Config{PasswordFile: "x"}) //nolint:exhaustruct // the missing URL is the point
	require.ErrorContains(t, err, "server URL is required")

	_, err = Dial(Config{URL: "nats://127.0.0.1:1"}) //nolint:exhaustruct // the missing file is the point
	require.ErrorContains(t, err, "password file is required")

	_, err = Dial(
		Config{URL: "nats://127.0.0.1:1", PasswordFile: filepath.Join(t.TempDir(), "absent")},
	) //nolint:exhaustruct // the missing file is the point
	require.ErrorContains(t, err, "read the password file")
}

func TestDialFailsFastOnBadCredentials(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	wrong := filepath.Join(t.TempDir(), "wrong")
	require.NoError(t, os.WriteFile(wrong, []byte("not-the-password"), 0o600))
	cfg := r.config()
	cfg.PasswordFile = wrong

	_, err := Dial(cfg)
	require.Error(t, err)
}

func TestDialReadsThePasswordFromTheFile(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	require.NotNil(t, r.client().Conn())
}

func TestEnsureStreamIsIdempotentAndRejectsAConflict(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c := r.client()

	cfg := jetstream.StreamConfig{ //nolint:exhaustruct // the rest is the server default
		Name: "S", Subjects: []string{"s.*"}, Retention: jetstream.LimitsPolicy, Storage: jetstream.FileStorage,
	}
	require.NoError(t, c.EnsureStream(t.Context(), cfg))
	require.NoError(t, c.EnsureStream(t.Context(), cfg), "a second call from another replica must succeed")

	cfg.Retention = jetstream.WorkQueuePolicy
	require.ErrorContains(t, c.EnsureStream(t.Context(), cfg), "ensure stream S")
}
