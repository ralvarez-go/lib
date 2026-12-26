package httpcache_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.ralva.dev/lib/http/rest/httpcache"
)

// Compile-time check that memStore satisfies the Store contract.
var _ httpcache.Store = (*memStore)(nil)

// memStore is a minimal in-memory Store.
type memStore struct {
	entries map[string]httpcache.Entry
	mu      sync.Mutex
}

func newMemStore() *memStore {
	return &memStore{entries: map[string]httpcache.Entry{}}
}

func (s *memStore) Get(_ context.Context, key string) (httpcache.Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[key]

	return entry, ok, nil
}

func (s *memStore) Put(_ context.Context, key string, entry httpcache.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[key] = entry

	return nil
}

func (s *memStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)

	return nil
}

func (s *memStore) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.entries)
}

func mustTransport(t *testing.T, cfg httpcache.Config) *httpcache.Transport {
	t.Helper()
	tr, err := httpcache.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return tr
}

// get performs one round trip and returns the status and body.
func get(t *testing.T, tr http.RoundTripper, url, auth string) (status int, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	return resp.StatusCode, string(raw)
}

func TestRoundTrip_freshHitSkipsOrigin(t *testing.T) {
	t.Parallel()
	var full int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		full++
		w.Header().Set("Cache-Control", "private, max-age=60")
		w.Header().Set("ETag", `W/"one"`)
		_, _ = io.WriteString(w, "one")
	}))
	defer srv.Close()

	tr := mustTransport(t, httpcache.Config{Store: newMemStore()})

	_, first := get(t, tr, srv.URL+"/r", "")
	_, second := get(t, tr, srv.URL+"/r", "")

	if first != "one" || second != "one" || full != 1 {
		t.Fatalf("bodies %q/%q, origin calls %d; want one/one and 1", first, second, full)
	}
}

func TestRoundTrip_staleETagRevalidates(t *testing.T) {
	t.Parallel()
	const tag = `W/"v1"`
	var full, notModified int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == tag {
			notModified++
			w.WriteHeader(http.StatusNotModified)

			return
		}
		full++
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", "max-age=0")
		_, _ = io.WriteString(w, "body")
	}))
	defer srv.Close()

	tr := mustTransport(t, httpcache.Config{Store: newMemStore()})

	first, body1 := get(t, tr, srv.URL+"/r", "")
	second, body2 := get(t, tr, srv.URL+"/r", "")

	if first != http.StatusOK || second != http.StatusOK {
		t.Fatalf("statuses %d/%d, want 200/200", first, second)
	}
	if body1 != "body" || body2 != "body" {
		t.Fatalf("bodies %q/%q, want body/body", body1, body2)
	}
	if full != 1 || notModified != 1 {
		t.Fatalf("full=%d notModified=%d, want 1/1", full, notModified)
	}
}

func TestRoundTrip_revalidationPreservesResponseHeaders(t *testing.T) {
	t.Parallel()
	const tag = `W/"v1"`
	var notModified int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == tag {
			notModified++
			w.WriteHeader(http.StatusNotModified)

			return
		}
		w.Header().Set("ETag", tag)
		w.Header().Set("Link", `<https://example.test/r?page=2>; rel="next"`)
		w.Header().Set("X-RateLimit-Remaining", "42")
		w.Header().Set("Cache-Control", "max-age=0")
		_, _ = io.WriteString(w, "body")
	}))
	defer srv.Close()

	tr := mustTransport(t, httpcache.Config{Store: newMemStore()})

	_, first := get(t, tr, srv.URL+"/r", "")
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/r", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if first != "body" || string(raw) != "body" || notModified != 1 {
		t.Fatalf("first=%q body=%q notModified=%d", first, raw, notModified)
	}
	if got := resp.Header.Get("Link"); got != `<https://example.test/r?page=2>; rel="next"` {
		t.Fatalf("Link = %q", got)
	}
	if got := resp.Header.Get("X-RateLimit-Remaining"); got != "42" {
		t.Fatalf("X-RateLimit-Remaining = %q", got)
	}
}

func TestRoundTrip_staleWithoutETagRefetches(t *testing.T) {
	t.Parallel()
	var full int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		full++
		w.Header().Set("Cache-Control", "max-age=0")
		_, _ = io.WriteString(w, "body")
	}))
	defer srv.Close()

	tr := mustTransport(t, httpcache.Config{Store: newMemStore()})

	_, first := get(t, tr, srv.URL+"/r", "")
	_, second := get(t, tr, srv.URL+"/r", "")

	if first != "body" || second != "body" || full != 2 {
		t.Fatalf("bodies %q/%q, origin calls %d; want body/body and 2", first, second, full)
	}
}

func TestRoundTrip_offline(t *testing.T) {
	t.Parallel()
	store := newMemStore()
	tr := mustTransport(t, httpcache.Config{Store: store, Mode: httpcache.ModeOffline})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/r", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	//nolint:bodyclose // a miss returns a nil response and an error, so there is no body to close
	if _, err := tr.RoundTrip(req); !errors.Is(err, httpcache.ErrOfflineMiss) {
		t.Fatalf("miss error = %v, want ErrOfflineMiss", err)
	}

	key := httpcache.DefaultKey(req)
	if err := store.Put(t.Context(), key, httpcache.Entry{
		FetchedAt: time.Now(),
		Body:      []byte("cached"),
	}); err != nil {
		t.Fatalf("Put: %v", err)
	}

	status, body := get(t, tr, "https://example.test/r", "")
	if status != http.StatusOK || body != "cached" {
		t.Fatalf("offline hit = %d %q, want 200 cached", status, body)
	}
}

func TestRoundTrip_offlineNeverContactsOrigin(t *testing.T) {
	t.Parallel()
	var full int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		full++
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	tr := mustTransport(t, httpcache.Config{
		Store:     newMemStore(),
		Mode:      httpcache.ModeOffline,
		Cacheable: func(*http.Request) bool { return false },
	})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/r", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	//nolint:bodyclose // a miss returns a nil response and an error, so there is no body to close
	if _, err := tr.RoundTrip(req); !errors.Is(err, httpcache.ErrOfflineMiss) {
		t.Fatalf("error = %v, want ErrOfflineMiss", err)
	}
	if full != 0 {
		t.Fatalf("origin contacted %d times, want 0", full)
	}
}

func TestRoundTrip_refreshOverwrites(t *testing.T) {
	t.Parallel()
	var full int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		full++
		_, _ = io.WriteString(w, "new")
	}))
	defer srv.Close()

	store := newMemStore()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/r", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if err := store.Put(t.Context(), httpcache.DefaultKey(req), httpcache.Entry{
		FetchedAt: time.Now(),
		MaxAge:    time.Hour,
		Body:      []byte("old"),
	}); err != nil {
		t.Fatalf("Put: %v", err)
	}

	tr := mustTransport(t, httpcache.Config{Store: store, Mode: httpcache.ModeRefresh})

	_, body := get(t, tr, srv.URL+"/r", "")
	if body != "new" || full != 1 {
		t.Fatalf("body = %q, origin calls = %d; want new and 1", body, full)
	}
}

func TestRoundTrip_unstorableResponsesAreNotCached(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/error":
			w.WriteHeader(http.StatusInternalServerError)
		case "/no-store":
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, "secret")
		default:
			_, _ = io.WriteString(w, "ok")
		}
	}))
	defer srv.Close()

	store := newMemStore()
	tr := mustTransport(t, httpcache.Config{Store: store})

	_, _ = get(t, tr, srv.URL+"/error", "")
	_, _ = get(t, tr, srv.URL+"/no-store", "")

	if store.len() != 0 {
		t.Fatalf("store has %d entries, want 0", store.len())
	}
}

func TestRoundTrip_nonGETIsNeverCached(t *testing.T) {
	t.Parallel()
	var full int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		full++
		w.Header().Set("Cache-Control", "private, max-age=60")
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	store := newMemStore()
	tr := mustTransport(t, httpcache.Config{Store: store})

	for range 2 {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/r", http.NoBody)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		resp, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatalf("RoundTrip: %v", err)
		}
		_ = resp.Body.Close()
	}

	if full != 2 || store.len() != 0 {
		t.Fatalf("origin calls = %d, store = %d; want 2 and 0", full, store.len())
	}
}

func TestDefaultKey_scopesByCredentials(t *testing.T) {
	t.Parallel()
	base, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/r", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	other := base.Clone(t.Context())
	other.Header.Set("Authorization", "Bearer token")

	if httpcache.DefaultKey(base) == httpcache.DefaultKey(other) {
		t.Fatal("keys must differ when only the Authorization header differs")
	}
}

func TestRoundTrip_oversizedBodyPassesThroughWithoutCaching(t *testing.T) {
	t.Parallel()
	payload := strings.Repeat("x", 64)
	var full int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		full++
		w.Header().Set("Cache-Control", "max-age=60")
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()

	store := newMemStore()
	tr := mustTransport(t, httpcache.Config{Store: store, MaxBodyBytes: 16})

	status, got := get(t, tr, srv.URL+"/big", "")
	if status != http.StatusOK || got != payload {
		t.Fatalf("got %d len=%d, want 200 len=%d", status, len(got), len(payload))
	}
	if store.len() != 0 {
		t.Fatalf("store has %d entries, want 0 for oversized response", store.len())
	}
	if full != 1 {
		t.Fatalf("origin calls = %d, want 1", full)
	}
}

func TestNew_requiresAStore(t *testing.T) {
	t.Parallel()

	if _, err := httpcache.New(httpcache.Config{}); !errors.Is(err, httpcache.ErrStoreRequired) {
		t.Fatalf("New error = %v, want ErrStoreRequired", err)
	}
}
