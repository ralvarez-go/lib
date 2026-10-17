package connectrpckit_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/connectrpckit"
)

// tokenServer answers client_credentials requests and counts them.
func tokenServer(t *testing.T, status, expiresIn int, hits *atomic.Int32) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)

		user, pass, ok := r.BasicAuth()
		if !ok || user != "sa_1" || pass != "secret" || r.PostFormValue("grant_type") != "client_credentials" {
			http.Error(w, "bad", http.StatusUnauthorized)

			return
		}
		if status != http.StatusOK {
			http.Error(w, "boom", status)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(
			[]byte(`{"access_token":"tok-` + itoa(int(hits.Load())) + `","token_type":"Bearer","expires_in":` +
				itoa(expiresIn) + `}`),
		)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}

	var digits []byte
	for ; n > 0; n /= 10 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
	}

	return string(digits)
}

func TestClientCredentialsCachesUntilNearExpiry(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := tokenServer(t, http.StatusOK, 120, &hits)

	now := time.Now()
	source, err := connectrpckit.NewClientCredentialsSource(
		connectrpckit.ClientCredentialsConfig{ //nolint:exhaustruct // defaults for the rest
			TokenURL: srv.URL, ClientID: "sa_1", ClientSecret: "secret",
			Now: func() time.Time { return now },
		},
	)
	require.NoError(t, err)

	first, err := source.Token(t.Context())
	require.NoError(t, err)
	second, err := source.Token(t.Context())
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Equal(t, int32(1), hits.Load(), "a live token is reused")

	now = now.Add(100 * time.Second) // within the 30s margin of the 120s lifetime
	third, err := source.Token(t.Context())
	require.NoError(t, err)
	require.NotEqual(t, first, third)
	require.Equal(t, int32(2), hits.Load(), "a token near expiry is renewed")
}

func TestClientCredentialsBearerIsEmptyOnFailure(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := tokenServer(t, http.StatusInternalServerError, 60, &hits)

	source, err := connectrpckit.NewClientCredentialsSource(
		connectrpckit.ClientCredentialsConfig{ //nolint:exhaustruct // defaults for the rest
			TokenURL: srv.URL, ClientID: "sa_1", ClientSecret: "secret",
		},
	)
	require.NoError(t, err)

	require.Empty(t, source.Bearer(t.Context()), "no token means no header, not a panic")

	_, err = source.Token(t.Context())
	require.ErrorIs(t, err, connectrpckit.ErrTokenRequest)
	require.NotContains(t, err.Error(), "boom", "a response body is never echoed")
}

func TestClientCredentialsRejectsIncompleteConfig(t *testing.T) {
	t.Parallel()

	_, err := connectrpckit.NewClientCredentialsSource(
		connectrpckit.ClientCredentialsConfig{TokenURL: "http://x"},
	) //nolint:exhaustruct // the missing fields are the case
	require.ErrorIs(t, err, connectrpckit.ErrTokenRequest)
}
