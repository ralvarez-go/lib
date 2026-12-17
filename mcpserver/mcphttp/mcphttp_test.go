package mcphttp_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"go.ralva.dev/lib/mcpserver/mcphttp"
)

// tag appends name to the X-Trail header on the way in, so a test reads the
// order the middleware ran in.
func tag(name string) mcphttp.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Add("X-Trail", name)
			next.ServeHTTP(w, r)
		})
	}
}

func get(t *testing.T, h http.Handler, path string) (rec *httptest.ResponseRecorder, trail string) {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody)
	rec = httptest.NewRecorder()
	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
		trail = strings.Join(r.Header.Values("X-Trail"), ",")
	})
	wrapped.ServeHTTP(rec, req)

	return rec, trail
}

func TestHandlerRunsBeforeAuthThenAfterAround(t *testing.T) {
	t.Parallel()

	mcp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Add("X-Trail", "mcp")
		w.WriteHeader(http.StatusOK)
	})
	h := mcphttp.Handler(mcphttp.Config{
		MCP:    mcp,
		Before: []mcphttp.Middleware{tag("host"), tag("origin"), tag("address")},
		Auth:   tag("auth"),
		After:  []mcphttp.Middleware{tag("user")},
	})

	rec, trail := get(t, h, "/mcp")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if want := "host,origin,address,auth,user,mcp"; trail != want {
		t.Errorf("order = %q, want %q", trail, want)
	}
}

func TestHealthIsOutsideEveryGuard(t *testing.T) {
	t.Parallel()

	refuse := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}
	h := mcphttp.Handler(mcphttp.Config{
		MCP:    http.NotFoundHandler(),
		Before: []mcphttp.Middleware{refuse},
		Auth:   refuse,
	})

	if rec, _ := get(t, h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("/healthz = %d, want 200 with every guard refusing", rec.Code)
	}
	if rec, _ := get(t, h, "/mcp"); rec.Code != http.StatusTeapot {
		t.Errorf("/mcp = %d, want the guard's answer", rec.Code)
	}
}

func TestHandlerCustomPaths(t *testing.T) {
	t.Parallel()

	h := mcphttp.Handler(mcphttp.Config{
		MCP: http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) },
		),
		Path:       "/rpc",
		HealthPath: "/up",
	})
	if rec, _ := get(t, h, "/rpc"); rec.Code != http.StatusAccepted {
		t.Errorf("/rpc = %d", rec.Code)
	}
	if rec, _ := get(t, h, "/up"); rec.Code != http.StatusOK {
		t.Errorf("/up = %d", rec.Code)
	}
	if rec, _ := get(t, h, "/mcp"); rec.Code != http.StatusNotFound {
		t.Errorf("/mcp = %d, want 404 once the path moved", rec.Code)
	}
}

func TestServeListensAndStopsWithTheContext(t *testing.T) {
	t.Parallel()

	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- mcphttp.Serve(ctx, mcphttp.Config{
			Addr: addr, MCP: http.NotFoundHandler(), ShutdownTimeout: time.Second,
		})
	}()

	resp, err := awaitServer(ctx, addr)
	if err != nil {
		t.Fatalf("server never came up: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("/healthz = %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve after cancel = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after the context ended")
	}
}

// awaitServer polls /healthz until the server answers or the attempts run
// out; the attempt bound only prevents a hang, the poll is the readiness
// check.
func awaitServer(ctx context.Context, addr string) (*http.Response, error) {
	var lastErr error
	for range 50 {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/healthz", http.NoBody)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			return resp, nil
		}
		lastErr = err

		time.Sleep(20 * time.Millisecond)
	}

	return nil, lastErr
}

func TestServeRefusesAMissingAddressOrHandler(t *testing.T) {
	t.Parallel()

	if err := mcphttp.Serve(context.Background(), mcphttp.Config{MCP: http.NotFoundHandler()}); err == nil {
		t.Error("no address was accepted")
	}
	if err := mcphttp.Serve(context.Background(), mcphttp.Config{Addr: "127.0.0.1:0"}); err == nil {
		t.Error("no handler was accepted")
	}
	if err := mcphttp.Serve(context.Background(), mcphttp.Config{
		Addr:              "127.0.0.1:0",
		MCP:               http.NotFoundHandler(),
		ProtectedResource: &oauthex.ProtectedResourceMetadata{},
	}); err == nil {
		t.Error("protected resource metadata with empty Resource was accepted")
	}
}

func TestHandlerProtectedResourceMetadata(t *testing.T) {
	t.Parallel()

	h := mcphttp.Handler(mcphttp.Config{
		MCP:         http.NotFoundHandler(),
		ReadOnlyMCP: http.NotFoundHandler(),
		Before:      []mcphttp.Middleware{tag("host")},
		Auth: func(http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
			})
		},
		ProtectedResource: &oauthex.ProtectedResourceMetadata{
			Resource:             "https://gym.ralva.app/mcp",
			AuthorizationServers: []string{"https://id.ralva.app"},
		},
	})

	for _, metaPath := range []string{
		"/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-protected-resource/mcp/readonly",
	} {
		rec, trail := get(t, h, metaPath)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", metaPath, rec.Code)
		}
		if trail != "host" {
			t.Errorf("%s trail = %q, want host (unauthenticated, behind Before)", metaPath, trail)
		}
		var meta oauthex.ProtectedResourceMetadata
		if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
			t.Fatalf("%s invalid json: %v", metaPath, err)
		}
		if meta.Resource != "https://gym.ralva.app/mcp" {
			t.Errorf("%s Resource = %q", metaPath, meta.Resource)
		}
	}

	if rec, _ := get(t, h, "/mcp"); rec.Code != http.StatusUnauthorized {
		t.Errorf("/mcp status = %d, want 401", rec.Code)
	}
	if rec, _ := get(t, h, "/mcp/readonly"); rec.Code != http.StatusUnauthorized {
		t.Errorf("/mcp/readonly status = %d, want 401 (inherits Auth)", rec.Code)
	}
}

func TestHandlerReadOnlyRouteAndBearerAuthChallenge(t *testing.T) {
	t.Parallel()

	verifier := func(_ context.Context, token string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		if token != "good" {
			return nil, sdkauth.ErrInvalidToken
		}

		return &sdkauth.TokenInfo{
			UserID:     "u-1",
			Scopes:     []string{"read"},
			Expiration: time.Now().Add(time.Hour),
		}, nil
	}
	metaURL := "https://gym.ralva.app/.well-known/oauth-protected-resource"

	h := mcphttp.Handler(mcphttp.Config{
		MCP: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
		Auth: mcphttp.BearerAuth(mcphttp.BearerAuthConfig{
			Verifier:            verifier,
			ResourceMetadataURL: metaURL,
			Scopes:              []string{"write"},
		}),
		ReadOnlyMCP: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Add("X-Trail", "ro")
			w.WriteHeader(http.StatusAccepted)
		}),
		ReadOnlyAuth: mcphttp.BearerAuth(mcphttp.BearerAuthConfig{
			Verifier:            verifier,
			ResourceMetadataURL: metaURL,
			Scopes:              []string{"read"},
		}),
		Before: []mcphttp.Middleware{tag("before")},
		After:  []mcphttp.Middleware{tag("after")},
	})

	// Unauthenticated request gets 401 with RFC 9728 resource_metadata challenge.
	rec, _ := get(t, h, "/mcp/readonly")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); !strings.Contains(got, metaURL) {
		t.Errorf("WWW-Authenticate = %q, want it to contain %q", got, metaURL)
	}

	// Token with "read" scope succeeds on /mcp/readonly and is rejected on /mcp (requires "write").
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/mcp/readonly", http.NoBody)
	req.Header.Set("Authorization", "Bearer good")
	rec = httptest.NewRecorder()
	var trail string
	http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
		trail = strings.Join(r.Header.Values("X-Trail"), ",")
	}).ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("auth /mcp/readonly status = %d, want 202", rec.Code)
	}
	if trail != "before,after,ro" {
		t.Errorf("trail = %q, want before,after,ro", trail)
	}

	reqWrite := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/mcp", http.NoBody)
	reqWrite.Header.Set("Authorization", "Bearer good")
	recWrite := httptest.NewRecorder()
	h.ServeHTTP(recWrite, reqWrite)
	if recWrite.Code != http.StatusForbidden {
		t.Errorf("read token on /mcp status = %d, want 403", recWrite.Code)
	}
}
