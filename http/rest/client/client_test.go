package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"go.ralva.dev/lib/http/rest"
	"go.ralva.dev/lib/http/rest/client"
	"go.ralva.dev/lib/http/rest/problem"
)

func newClient(t *testing.T, h http.Handler, cfg client.Config) *client.Client {
	t.Helper()

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	cfg.BaseURL = srv.URL
	c, err := client.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func TestAPIErrorDebugString(t *testing.T) {
	t.Parallel()

	withFields := &client.APIError{
		Status:  422,
		Message: "validation failed",
		Fields:  map[string]string{"amount": "must be positive"},
	}
	if got, want := withFields.Error(), "api: 422: validation failed"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if got, want := withFields.DebugString(),
		"api: 422: validation failed fields=map[amount:must be positive]"; got != want {
		t.Errorf("DebugString() = %q, want %q", got, want)
	}

	noFields := &client.APIError{Status: 500, Message: "boom"}
	if got, want := noFields.DebugString(), noFields.Error(); got != want {
		t.Errorf("DebugString() without fields = %q, want Error() %q", got, want)
	}
}

func TestNew_requiresBaseURL(t *testing.T) {
	t.Parallel()

	if _, err := client.New(client.Config{}); !errors.Is(err, client.ErrBaseURLRequired) {
		t.Fatalf("err = %v", err)
	}
}

func TestDo_sendsBearerBodyAndPrefix(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/things" || r.URL.RawQuery != "q=1" {
			t.Errorf("url = %s", r.URL)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["name"] != "x" {
			t.Errorf("body = %v", in)
		}
		writeJSON(w, 200, rest.Response[map[string]string]{Status: 200, Data: map[string]string{"id": "1"}})
	}), client.Config{
		BasePath: "/api",
		Token:    func(context.Context) string { return "tok" },
	})

	got, meta, err := client.Do[map[string]string](
		t.Context(), c, http.MethodPost, "/things", url.Values{"q": {"1"}}, map[string]string{"name": "x"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got["id"] != "1" || meta != nil {
		t.Fatalf("got %v, meta %v", got, meta)
	}
}

func TestSendWith_optionsHeadersAndTokenOverride(t *testing.T) {
	t.Parallel()

	var gotAuth, gotIfMatch, gotIdem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotIfMatch = r.Header.Get("If-Match")
		gotIdem = r.Header.Get("Idempotency-Key")
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"ok": true}})
	}))
	defer srv.Close()

	base, err := client.New(client.Config{
		BaseURL: srv.URL,
		Token:   func(context.Context) string { return "read-token" },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got, err := client.PutWith[map[string]any](t.Context(), base, "/days/1", map[string]any{"x": 1}, client.RequestOptions{
		Token: "write-token",
		Headers: http.Header{
			"If-Match":        []string{`"1-open"`},
			"Idempotency-Key": []string{"k-1"},
		},
	})
	if err != nil {
		t.Fatalf("PutWith: %v", err)
	}
	if got["ok"] != true || gotAuth != "Bearer write-token" || gotIfMatch != `"1-open"` || gotIdem != "k-1" {
		t.Fatalf("got=%v auth=%q ifMatch=%q idem=%q", got, gotAuth, gotIfMatch, gotIdem)
	}
}

func TestDo_noTokenNoAuthorizationHeader(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Header["Authorization"]; ok {
			t.Error("Authorization header must be absent")
		}
		writeJSON(w, 200, rest.Response[any]{Status: 200})
	}), client.Config{Token: func(context.Context) string { return "" }})

	if _, _, err := client.Do[any](t.Context(), c, http.MethodGet, "/x", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestDo_envelopeError(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 400, rest.Response[any]{
			Status: 400, Message: "validation failed", Errors: map[string]string{"email": "required"},
		})
	}), client.Config{})

	_, _, err := client.Do[any](t.Context(), c, http.MethodGet, "/x", nil, nil)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.Status != 400 || apiErr.Message != "validation failed" || apiErr.Fields["email"] != "required" {
		t.Fatalf("apiErr = %+v", apiErr)
	}
	if apiErr.Problem != nil {
		t.Fatal("envelope error must not set Problem")
	}
}

func TestDo_problemDetailsError(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", problem.ContentType+"; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(
			problem.FromStatus(422, "bad input").WithErrors(map[string]string{"name": "too short"}),
		)
	}), client.Config{})

	_, _, err := client.Do[any](t.Context(), c, http.MethodGet, "/x", nil, nil)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.Problem == nil || apiErr.Message != "bad input" || apiErr.Fields["name"] != "too short" {
		t.Fatalf("apiErr = %+v", apiErr)
	}
}

func TestDo_problemWithoutDetailUsesTitle(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", problem.ContentType)
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(problem.Problem{Title: "Not Found", Status: 404})
	}), client.Config{})

	_, _, err := client.Do[any](t.Context(), c, http.MethodGet, "/x", nil, nil)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "Not Found" {
		t.Fatalf("err = %v", err)
	}
}

func TestDo_nonJSONErrorBody(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}), client.Config{})

	_, _, err := client.Do[any](t.Context(), c, http.MethodGet, "/x", nil, nil)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 502 {
		t.Fatalf("err = %v", err)
	}
}

func TestDo_emptySuccessBody(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), client.Config{})

	if _, _, err := client.Do[any](t.Context(), c, http.MethodDelete, "/x", nil, nil); err != nil {
		t.Fatalf("204 must succeed, got %v", err)
	}
}

func TestPages_followsCursor(t *testing.T) {
	t.Parallel()

	type page struct {
		next  *string
		items []int
	}
	two, three := "p2", "p3"
	pages := map[string]page{
		"":   {next: &two, items: []int{1, 2}},
		"p2": {next: &three, items: []int{3}},
		"p3": {items: []int{4}},
	}

	calls := 0
	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("kind") != "a" {
			t.Errorf("caller query lost: %s", r.URL.RawQuery)
		}
		p := pages[r.URL.Query().Get(client.CursorParam)]
		writeJSON(w, 200, rest.Response[[]int]{Status: 200, Data: p.items, Meta: rest.NewCursorMeta(p.next)})
	}), client.Config{})

	q := url.Values{"kind": {"a"}}
	var all []int
	for items, err := range client.Pages[int](t.Context(), c, "/list", q) {
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, items...)
	}
	if len(all) != 4 || calls != 3 {
		t.Fatalf("all = %v, calls = %d", all, calls)
	}
	if q.Has(client.CursorParam) {
		t.Fatal("Pages modified the caller's query")
	}
}

func TestPages_stopsEarly(t *testing.T) {
	t.Parallel()

	next := "more"
	calls := 0
	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		writeJSON(w, 200, rest.Response[[]int]{Status: 200, Data: []int{1}, Meta: rest.NewCursorMeta(&next)})
	}), client.Config{})

	for range client.Pages[int](t.Context(), c, "/list", nil) {
		break
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestPages_yieldsErrorAndStops(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 500, rest.Response[any]{Status: 500, Message: "boom"})
	}), client.Config{})

	n := 0
	for _, err := range client.Pages[int](t.Context(), c, "/list", nil) {
		n++
		if err == nil {
			t.Fatal("expected error")
		}
	}
	if n != 1 {
		t.Fatalf("iterations = %d", n)
	}
}
