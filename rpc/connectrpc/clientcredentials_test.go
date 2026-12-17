package connectrpc_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.ralva.dev/lib/rpc/connectrpc"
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
	source, err := connectrpc.NewClientCredentialsSource(
		connectrpc.ClientCredentialsConfig{ //nolint:exhaustruct // defaults for the rest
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

	source, err := connectrpc.NewClientCredentialsSource(
		connectrpc.ClientCredentialsConfig{ //nolint:exhaustruct // defaults for the rest
			TokenURL: srv.URL, ClientID: "sa_1", ClientSecret: "secret",
		},
	)
	require.NoError(t, err)

	require.Empty(t, source.Bearer(t.Context()), "no token means no header, not a panic")

	_, err = source.Token(t.Context())
	require.ErrorIs(t, err, connectrpc.ErrTokenRequest)
	require.NotContains(t, err.Error(), "boom", "a response body is never echoed")
}

func TestClientCredentialsRejectsIncompleteConfig(t *testing.T) {
	t.Parallel()

	_, err := connectrpc.NewClientCredentialsSource(
		connectrpc.ClientCredentialsConfig{TokenURL: "http://x"},
	) //nolint:exhaustruct // the missing fields are the case
	require.ErrorIs(t, err, connectrpc.ErrTokenRequest)
}

func TestClientCredentialsCallersShareOneRefreshAndLeaveWhenTheirContextEnds(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		<-release
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`))
	}))
	t.Cleanup(srv.Close)

	source, err := connectrpc.NewClientCredentialsSource(connectrpc.ClientCredentialsConfig{
		TokenURL: srv.URL, ClientID: "sa_1", ClientSecret: "secret",
	})
	require.NoError(t, err)

	// A caller with a short deadline gives up while the refresh hangs.
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = source.Token(short)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), 2*time.Second)

	// Callers that stay get the single shared refresh. Each caller announces
	// itself at the call site, so the refresh is only released once all of
	// them are in; the old blind 50ms sleep proved neither that they had
	// joined nor that they had even been scheduled on a loaded machine.
	const callers = 5
	results := make(chan string, callers)
	entered := make(chan struct{}, callers)
	for range callers {
		go func() {
			entered <- struct{}{}
			token, tokenErr := source.Token(t.Context())
			assert.NoError(t, tokenErr)
			results <- token
		}()
	}
	for range callers {
		<-entered
	}
	close(release)
	for range callers {
		require.Equal(t, "tok", <-results)
	}
	require.EqualValues(t, 1, hits.Load(), "one request served every caller")
}
