package nethttp_test

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.ralva.dev/lib/http/nethttp"
	"go.ralva.dev/lib/http/rest/problem"
)

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

func decode(t *testing.T, rec *httptest.ResponseRecorder) problem.Problem {
	t.Helper()
	var p problem.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body is not a problem: %v: %s", err, rec.Body)
	}

	return p
}

func TestRequestID_mintsAndEchoes(t *testing.T) {
	t.Parallel()
	var seen string
	h := nethttp.RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = nethttp.RequestIDFromContext(r.Context())
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))

	got := rec.Header().Get(nethttp.RequestIDHeader)
	if got == "" || got != seen {
		t.Fatalf("header %q and context %q must match and be non-empty", got, seen)
	}
}

func TestRequestID_reusesValidInbound(t *testing.T) {
	t.Parallel()
	h := nethttp.RequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	req.Header.Set(nethttp.RequestIDHeader, "trace-123:abc")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get(nethttp.RequestIDHeader); got != "trace-123:abc" {
		t.Fatalf("inbound id not reused: %q", got)
	}
}

func TestRequestID_replacesUnsafeInbound(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"has space", "line\nbreak", strings.Repeat("a", 129), "quo\"te"} {
		h := nethttp.RequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		req.Header["X-Request-Id"] = []string{bad}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		got := rec.Header().Get(nethttp.RequestIDHeader)
		if got == bad || !nethttp.ValidRequestID(got) {
			t.Fatalf("unsafe id %q was not replaced (got %q)", bad, got)
		}
	}
}

func TestWriteProblem_stampsInstanceAndCorrelation(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/things/7", http.NoBody)
	req = req.WithContext(nethttp.WithRequestID(req.Context(), "rid-1"))
	rec := httptest.NewRecorder()
	nethttp.WriteProblem(rec, req, problem.FromStatus(http.StatusNotFound, "nope"))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != problem.ContentType {
		t.Fatalf("content type = %q", ct)
	}
	p := decode(t, rec)
	if p.Instance != "/v1/things/7" || p.CorrelationID() != "rid-1" || p.Status != 404 {
		t.Fatalf("problem = %+v", p)
	}
}

func TestWriteProblem_keepsExplicitFields(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody)
	req = req.WithContext(nethttp.WithRequestID(req.Context(), "from-ctx"))
	p := problem.FromStatus(http.StatusBadRequest, "").WithCorrelationID("explicit")
	p.Instance = "/custom"
	rec := httptest.NewRecorder()
	nethttp.WriteProblem(rec, req, p)

	got := decode(t, rec)
	if got.Instance != "/custom" || got.CorrelationID() != "explicit" {
		t.Fatalf("explicit fields overwritten: %+v", got)
	}
}

func TestWriteProblem_zeroStatusIs500(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	nethttp.WriteProblem(
		rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody),
		problem.Problem{},
	)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestWriteProblem_unmarshalableExtensionFallsBackTo500(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	p := problem.FromStatus(http.StatusBadRequest, "").WithExt("bad", make(chan int))
	nethttp.WriteProblem(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody), p)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if decode(t, rec).Status != http.StatusInternalServerError {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestWriteError_redactsServerErrors(t *testing.T) {
	t.Parallel()
	cfg := nethttp.Config{Logger: quiet()}
	rec := httptest.NewRecorder()
	cfg.WriteError(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody),
		http.StatusInternalServerError, "", errors.New("pq: password authentication failed"))

	if strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("5xx leaked the error: %s", rec.Body)
	}
	if decode(t, rec).Detail != problem.ServerErrorDetail {
		t.Fatalf("detail = %q", decode(t, rec).Detail)
	}
}

func TestWriteError_debugKeepsDetailAndClientErrorsUseErr(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)

	rec := httptest.NewRecorder()
	nethttp.Config{
		Logger: quiet(),
		Debug:  true,
	}.WriteError(
		rec,
		req,
		http.StatusInternalServerError,
		"",
		errors.New("boom"),
	)
	if decode(t, rec).Detail != "boom" {
		t.Fatalf("debug detail = %q", decode(t, rec).Detail)
	}

	rec = httptest.NewRecorder()
	nethttp.Config{Logger: quiet()}.WriteError(rec, req, http.StatusBadRequest, "", errors.New("name is required"))
	if decode(t, rec).Detail != "name is required" {
		t.Fatalf("4xx detail = %q", decode(t, rec).Detail)
	}
}

func TestWriteError_usesCatalog(t *testing.T) {
	t.Parallel()
	cfg := nethttp.Config{Logger: quiet(), Catalog: &problem.Catalog{Prefix: "/problems/"}}
	rec := httptest.NewRecorder()
	cfg.WriteError(
		rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody),
		http.StatusNotFound,
		"gone",
		nil,
	)

	if got := decode(t, rec).Type; got != "/problems/not-found" {
		t.Fatalf("type = %q", got)
	}
}

func TestRecovery_returnsProblemWithCorrelation(t *testing.T) {
	t.Parallel()
	cfg := nethttp.Config{Logger: quiet()}
	h := nethttp.RequestID(cfg.Recovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("kaboom secret")
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p", http.NoBody))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("panic value leaked: %s", rec.Body)
	}
	p := decode(t, rec)
	if p.CorrelationID() == "" || p.CorrelationID() != rec.Header().Get(nethttp.RequestIDHeader) {
		t.Fatalf("correlation %q vs header %q", p.CorrelationID(), rec.Header().Get(nethttp.RequestIDHeader))
	}
}

func TestRecovery_repanicsErrAbortHandler(t *testing.T) {
	t.Parallel()
	h := nethttp.Config{Logger: quiet()}.Recovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler { //nolint:errorlint // sentinel identity, as net/http does
			t.Fatalf("recovered %v, want http.ErrAbortHandler", rec)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	t.Fatal("expected a re-panic")
}

func TestRecovery_passesThroughWhenNoPanic(t *testing.T) {
	t.Parallel()
	h := nethttp.Config{Logger: quiet()}.Recovery(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	if rec.Code != http.StatusTeapot {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestRecovery_panicWriterReplacesTheProblemBody(t *testing.T) {
	t.Parallel()
	var logged strings.Builder
	cfg := nethttp.Config{
		Logger: slog.New(slog.NewTextHandler(&logged, nil)),
		PanicWriter: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"data":null,"message":"internal error","status":500,"id":"` +
				nethttp.RequestIDFromContext(r.Context()) + `"}`))
		},
	}
	h := nethttp.RequestID(cfg.Recovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("kaboom secret")
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p", http.NoBody))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want the writer's application/json", ct)
	}
	id := rec.Header().Get(nethttp.RequestIDHeader)
	if !strings.Contains(rec.Body.String(), `"message":"internal error"`) || !strings.Contains(rec.Body.String(), id) {
		t.Errorf("body = %s, want the writer's body carrying request id %q", rec.Body, id)
	}
	if strings.Contains(rec.Body.String(), "problem") {
		t.Errorf("the default problem body was written as well: %s", rec.Body)
	}
	if !strings.Contains(logged.String(), "kaboom secret") || !strings.Contains(logged.String(), "stack") {
		t.Errorf("the panic and stack were not logged before the writer ran: %s", logged.String())
	}
}

func TestRecovery_panicWriterIsNotCalledForErrAbortHandler(t *testing.T) {
	t.Parallel()
	called := false
	h := nethttp.Config{
		Logger:      quiet(),
		PanicWriter: func(http.ResponseWriter, *http.Request) { called = true },
	}.Recovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler { //nolint:errorlint // sentinel identity, as net/http does
			t.Fatalf("recovered %v, want http.ErrAbortHandler", rec)
		}
		if called {
			t.Error("PanicWriter ran for http.ErrAbortHandler")
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
}
