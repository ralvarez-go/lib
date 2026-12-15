package metricsserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
)

func TestHandlerServesOnlyMetrics(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	counter := prometheus.NewCounter(prometheus.CounterOpts{Name: "house_test_total", Help: "test"})
	reg.MustRegister(counter)
	counter.Inc()
	h := Handler(reg)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, Path, http.NoBody))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "house_test_total 1")
	require.Contains(t, body, "go_goroutines")

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/v1/me", http.StatusNotFound},
		{http.MethodPost, Path, http.StatusMethodNotAllowed},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, http.NoBody))
		require.Equal(t, tc.want, rec.Code, "%s %s", tc.method, tc.path)
	}
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"unset is off", Config{}, false},
		{"blank is off", Config{Addr: "  "}, false},
		{"loopback v4", Config{Addr: "127.0.0.1:9100"}, false},
		{"loopback v6", Config{Addr: "[::1]:9100"}, false},
		{"localhost", Config{Addr: "localhost:9100"}, false},
		{"all interfaces refused", Config{Addr: ":9100"}, true},
		{"wildcard refused", Config{Addr: "0.0.0.0:9100"}, true},
		{"private address refused", Config{Addr: "172.18.0.5:9100"}, true},
		{"wildcard when allowed", Config{Addr: "0.0.0.0:9100", AllowNonLoopback: true}, false},
		{"no port", Config{Addr: "127.0.0.1"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.cfg.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
	if (Config{}).Enabled() || !(Config{Addr: "127.0.0.1:1"}).Enabled() {
		t.Error("the listener is on exactly when an address is set")
	}
}
