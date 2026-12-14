package mcpserver_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.ralva.dev/lib/mcpserver"
)

const extraKey = "backend_token"

// ctxWith runs a request through auth.RequireBearerToken with verifier (the
// only public way to build a context carrying TokenInfo) and returns the
// handler's context, or nil if the middleware rejected the request.
func ctxWith(t *testing.T, verifier auth.TokenVerifier, token string) context.Context {
	t.Helper()

	var captured context.Context
	handler := auth.RequireBearerToken(verifier, nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		captured = r.Context() //nolint:fatcontext // single call; capturing the injected context is the point
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	return captured
}

func ctxForCaller(t *testing.T, userID string) context.Context {
	t.Helper()

	verifier := func(context.Context, string, *http.Request) (*auth.TokenInfo, error) {
		return &auth.TokenInfo{UserID: userID, Expiration: time.Now().Add(time.Hour)}, nil
	}
	ctx := ctxWith(t, verifier, "tok")
	if ctx == nil {
		t.Fatal("RequireBearerToken did not call through to the handler")
	}

	return ctx
}

func TestRecoverMiddleware_ConvertsPanicToError(t *testing.T) {
	t.Parallel()

	handler := mcpserver.RecoverMiddleware(func(context.Context, string, mcp.Request) (mcp.Result, error) {
		panic("boom")
	})

	_, err := handler(context.Background(), "tools/call", nil)
	if err == nil {
		t.Fatal("expected an error recovered from the panic, got nil")
	}
	if !strings.Contains(err.Error(), "tools/call") {
		t.Errorf("err = %v, want it to mention the method name", err)
	}
}

func TestRecoverMiddleware_PassesThroughNormalResult(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("boom")
	handler := mcpserver.RecoverMiddleware(func(context.Context, string, mcp.Request) (mcp.Result, error) {
		return nil, wantErr
	})

	_, err := handler(context.Background(), "tools/call", nil)
	if !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v unchanged", err, wantErr)
	}
}

func TestBackendVerifier_StashesToken(t *testing.T) {
	t.Parallel()

	check := func(_ context.Context, token string) (string, error) {
		if token != "good" {
			return "", errors.New("unexpected token")
		}

		return "user-1", nil
	}
	ti, err := mcpserver.BackendVerifier(check, extraKey)(context.Background(), "good", nil)
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	if ti.UserID != "user-1" {
		t.Errorf("UserID = %q, want user-1", ti.UserID)
	}
	if got := ti.Extra[extraKey]; got != "good" {
		t.Errorf("Extra[%q] = %v, want the verified token", extraKey, got)
	}
}

func TestBackendVerifier_WrapsInvalidToken(t *testing.T) {
	t.Parallel()

	cause := errors.New("backend said no")
	check := func(context.Context, string) (string, error) { return "", cause }

	ti, err := mcpserver.BackendVerifier(check, extraKey)(context.Background(), "bad", nil)
	if ti != nil {
		t.Errorf("TokenInfo = %v, want nil", ti)
	}
	if !errors.Is(err, auth.ErrInvalidToken) {
		t.Errorf("err = %v, want it to wrap auth.ErrInvalidToken", err)
	}
	if !errors.Is(err, cause) {
		t.Errorf("err = %v, want it to wrap the check's error", err)
	}
}

func TestCallerToken_Precedence(t *testing.T) {
	t.Parallel()

	if got := mcpserver.CallerToken(context.Background(), extraKey, "fallback"); got != "fallback" {
		t.Errorf("no token info: got %q, want fallback", got)
	}

	check := func(context.Context, string) (string, error) { return "user-1", nil }
	verifier := func(ctx context.Context, token string, r *http.Request) (*auth.TokenInfo, error) {
		ti, err := mcpserver.BackendVerifier(check, extraKey)(ctx, token, r)
		if err != nil {
			return nil, err
		}
		ti.Expiration = time.Now().Add(time.Hour)

		return ti, nil
	}
	ctx := ctxWith(t, verifier, "caller-tok")
	if ctx == nil {
		t.Fatal("request rejected")
	}
	if got := mcpserver.CallerToken(ctx, extraKey, "fallback"); got != "caller-tok" {
		t.Errorf("verified caller: got %q, want caller-tok", got)
	}
	if got := mcpserver.CallerToken(ctx, "other_key", "fallback"); got != "fallback" {
		t.Errorf("missing extra key: got %q, want fallback", got)
	}
}

func TestCallers_DefaultsToUnset(t *testing.T) {
	t.Parallel()
	c := mcpserver.NewCallers[string]()

	if v, ok := c.Get(ctxForCaller(t, "user-1")); ok || v != "" {
		t.Errorf("Get before Set = (%q, %v), want zero, false", v, ok)
	}
}

func TestCallers_IsPerCaller(t *testing.T) {
	t.Parallel()
	c := mcpserver.NewCallers[string]()

	c.Set(ctxForCaller(t, "user-1"), "a")
	c.Set(ctxForCaller(t, "user-2"), "b")

	if v, _ := c.Get(ctxForCaller(t, "user-1")); v != "a" {
		t.Errorf("user-1 = %q, want a", v)
	}
	if v, _ := c.Get(ctxForCaller(t, "user-2")); v != "b" {
		t.Errorf("user-2 = %q, want b", v)
	}
	if _, ok := c.Get(ctxForCaller(t, "user-3")); ok {
		t.Error("user-3 never set, want ok=false")
	}
}

func TestCallers_NoCallerSharesOneKey(t *testing.T) {
	t.Parallel()
	c := mcpserver.NewCallers[int]()

	c.Set(context.Background(), 7)
	if v, ok := c.Get(context.Background()); !ok || v != 7 {
		t.Errorf("Get = (%d, %v), want 7, true", v, ok)
	}
	if _, ok := c.Get(ctxForCaller(t, "user-1")); ok {
		t.Error("verified caller must not see the shared no-caller value")
	}
}

func TestCallers_ConcurrentUse(t *testing.T) {
	t.Parallel()
	c := mcpserver.NewCallers[string]()

	const callers = 8
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		ctx := ctxForCaller(t, fmt.Sprintf("user-%d", i))
		want := fmt.Sprintf("v-%d", i)
		go func() {
			defer wg.Done()
			for range 200 {
				c.Set(ctx, want)
				if got, _ := c.Get(ctx); got != want {
					t.Errorf("got %q, want %q", got, want)

					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestCallers_Delete(t *testing.T) {
	t.Parallel()
	c := mcpserver.NewCallers[string]()

	c.Delete(ctxForCaller(t, "user-1")) // no-op when unset
	c.Set(ctxForCaller(t, "user-1"), "a")
	c.Set(ctxForCaller(t, "user-2"), "b")
	c.Delete(ctxForCaller(t, "user-1"))

	if _, ok := c.Get(ctxForCaller(t, "user-1")); ok {
		t.Error("user-1 still set after Delete")
	}
	if v, ok := c.Get(ctxForCaller(t, "user-2")); !ok || v != "b" {
		t.Errorf("user-2 = (%q, %v), want b, true", v, ok)
	}
}

func TestRecoverWith_LogsStackAndHidesIt(t *testing.T) {
	t.Parallel()

	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	handler := mcpserver.RecoverWith(mcpserver.RecoverConfig{Logger: logger})(
		func(context.Context, string, mcp.Request) (mcp.Result, error) { panic("kaboom") },
	)

	_, err := handler(context.Background(), "tools/call", nil)
	if err == nil || strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("err = %v, want generic error without the panic value", err)
	}
	for _, want := range []string{"kaboom", "tools/call", "stack=", "goroutine"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log missing %q: %s", want, buf.String())
		}
	}
}

func TestRecoverWith_NilLoggerAndPassthrough(t *testing.T) {
	t.Parallel()

	want := &mcp.ListToolsResult{}
	handler := mcpserver.RecoverWith(mcpserver.RecoverConfig{})(
		func(context.Context, string, mcp.Request) (mcp.Result, error) { return want, nil },
	)
	got, err := handler(context.Background(), "tools/list", nil)
	if err != nil || got != want {
		t.Fatalf("got (%v, %v)", got, err)
	}
}

func TestRequireResourceAudience(t *testing.T) {
	t.Parallel()

	const wantResource = "https://gym.ralva.app/mcp"

	makeVerifier := func(extra map[string]any) auth.TokenVerifier {
		return func(context.Context, string, *http.Request) (*auth.TokenInfo, error) {
			return &auth.TokenInfo{
				UserID:     "u-1",
				Expiration: time.Now().Add(time.Hour),
				Extra:      extra,
			}, nil
		}
	}

	cases := []struct {
		extra    map[string]any
		name     string
		resource string
		wantErr  bool
	}{
		{
			name:     "empty resource disables check",
			resource: "",
			extra:    nil,
		},
		{
			name:     "matching string audience",
			resource: wantResource,
			extra:    map[string]any{mcpserver.AudienceExtraKey: wantResource},
		},
		{
			name:     "matching slice with trailing slash variant",
			resource: "https://gym.ralva.app",
			extra: map[string]any{
				mcpserver.AudienceExtraKey: []string{"https://other.ralva.app", "https://gym.ralva.app/"},
			},
		},
		{
			name:     "matching []any audience",
			resource: wantResource,
			extra:    map[string]any{mcpserver.AudienceExtraKey: []any{wantResource}},
		},
		{
			name:     "missing audience fails",
			resource: wantResource,
			extra:    nil,
			wantErr:  true,
		},
		{
			name:     "mismatched audience fails",
			resource: wantResource,
			extra:    map[string]any{mcpserver.AudienceExtraKey: []string{"https://fi.ralva.app/mcp"}},
			wantErr:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := mcpserver.RequireResourceAudience(tc.resource, makeVerifier(tc.extra))
			ti, err := v(context.Background(), "tok", nil)
			if tc.wantErr {
				if !errors.Is(err, auth.ErrInvalidToken) || ti != nil {
					t.Fatalf("got (%v, %v), want ErrInvalidToken", ti, err)
				}

				return
			}
			if err != nil || ti == nil {
				t.Fatalf("got (%v, %v), want success", ti, err)
			}
		})
	}
}
