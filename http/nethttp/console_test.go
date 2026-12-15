package nethttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.ralva.dev/lib/http/nethttp"
)

func TestConsoleConfigHandlerNamesTheEnvironment(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"dev":         "Development",
		"development": "Development",
		"staging":     "Staging",
		"prod":        "Production",
		"production":  "Production",
		"qa":          "",
	}
	for env, want := range tests {
		t.Run(env, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			nethttp.ConsoleConfigHandler(env).ServeHTTP(
				rec,
				httptest.NewRequestWithContext(t.Context(), http.MethodGet, nethttp.ConsoleConfigPath, http.NoBody),
			)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d, want 200", nethttp.ConsoleConfigPath, rec.Code)
			}
			var body struct {
				Environment string `json:"environment"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode %s: %v", rec.Body.String(), err)
			}
			if body.Environment != want {
				t.Fatalf("environment = %q, want %q", body.Environment, want)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
		})
	}
}

func TestConsoleConfigHandlerRefusesWrites(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	nethttp.ConsoleConfigHandler("prod").ServeHTTP(
		rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodPost, nethttp.ConsoleConfigPath, http.NoBody),
	)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST %s = %d, want 405", nethttp.ConsoleConfigPath, rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
		t.Fatalf("Allow = %q, want %q", got, "GET, HEAD")
	}
}
