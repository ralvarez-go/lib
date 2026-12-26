package idempotency_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	gkidempotency "go.ralva.dev/lib/http/gin/idempotency"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/nethttp"
	"go.ralva.dev/lib/http/rest/idempotency"

	ginlib "go.ralva.dev/lib/http/gin"
)

// fakeStore is an in-memory idempotency.Store whose claim token is a string.
type fakeStore struct {
	reserveErr      error
	completeErr     error
	rows            map[string]*idempotency.Record
	tokens          map[string]string
	mu              sync.Mutex
	next            int
	completeHasDead bool
	releaseHasDead  bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{rows: map[string]*idempotency.Record{}, tokens: map[string]string{}}
}

func (s *fakeStore) Reserve(_ context.Context, key, owner, route, hash string) (string, *idempotency.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reserveErr != nil {
		return "", nil, s.reserveErr
	}
	id := key + "|" + owner + "|" + route
	if rec, ok := s.rows[id]; ok {
		cp := *rec

		return "", &cp, nil
	}
	s.next++
	tok := id + "#" + strconv.Itoa(s.next)
	s.rows[id] = &idempotency.Record{Status: idempotency.StatusPending, RequestHash: hash}
	s.tokens[id] = tok

	return tok, nil, nil
}

func (s *fakeStore) Complete(ctx context.Context, claim string, status int, ct string, body []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, s.completeHasDead = ctx.Deadline()
	if s.completeErr != nil {
		return s.completeErr
	}
	id, _, _ := strings.Cut(claim, "#")
	if s.tokens[id] != claim || s.rows[id].Status != idempotency.StatusPending {
		return idempotency.ErrLostClaim
	}
	s.rows[id].Status = idempotency.StatusCompleted
	s.rows[id].ResponseStatus = status
	s.rows[id].ResponseContentType = ct
	s.rows[id].ResponseBody = append([]byte(nil), body...)

	return nil
}

func (s *fakeStore) Release(ctx context.Context, claim string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, s.releaseHasDead = ctx.Deadline()
	id, _, _ := strings.Cut(claim, "#")
	if s.tokens[id] != claim || s.rows[id] == nil || s.rows[id].Status != idempotency.StatusPending {
		return idempotency.ErrLostClaim
	}
	delete(s.rows, id)

	return nil
}

func (s *fakeStore) held() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.rows)
}

func idemEngine(cfg gkidempotency.Config[string], extra ...gin.HandlerFunc) *gin.Engine {
	if cfg.Owner == nil {
		cfg.Owner = func(*gin.Context) (string, bool) { return "user-1", true }
	}
	if cfg.Logger == nil {
		cfg.Logger = quietLogger()
	}
	mw := append([]gin.HandlerFunc{ginlib.RequestID()}, extra...)
	mw = append(mw, gkidempotency.New(cfg))

	return engine(mw...)
}

func post(t *testing.T, e *gin.Engine, target, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(body))
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	return rec
}

func TestIdempotency_retryReplaysWithoutRunningTheHandler(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	e := idemEngine(gkidempotency.Config[string]{Store: newFakeStore()})
	e.POST("/pay", func(c *gin.Context) {
		n := runs.Add(1)
		c.JSON(http.StatusCreated, gin.H{"payment": n})
	})

	first := post(t, e, "/pay", "k1", `{"amount":10}`)
	retry := post(t, e, "/pay", "k1", `{"amount":10}`)

	if runs.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", runs.Load())
	}
	if retry.Code != http.StatusCreated || retry.Body.String() != first.Body.String() {
		t.Fatalf("replay = %d %q, want %d %q", retry.Code, retry.Body, first.Code, first.Body)
	}
	if retry.Header().Get(ginlib.HeaderIdempotencyReplayed) != "true" ||
		first.Header().Get(ginlib.HeaderIdempotencyReplayed) != "" {
		t.Fatalf(
			"replayed header: first=%q retry=%q",
			first.Header().Get(ginlib.HeaderIdempotencyReplayed),
			retry.Header().Get(ginlib.HeaderIdempotencyReplayed),
		)
	}
	if ct := retry.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("replayed content type = %q", ct)
	}
}

func TestIdempotency_handlerStillReadsTheBody(t *testing.T) {
	t.Parallel()
	e := idemEngine(gkidempotency.Config[string]{Store: newFakeStore()})
	e.POST("/echo", func(c *gin.Context) {
		b, _ := io.ReadAll(c.Request.Body)
		c.String(http.StatusOK, string(b))
	})
	if rec := post(t, e, "/echo", "k", "hello"); rec.Body.String() != "hello" {
		t.Fatalf("handler saw %q, want the original body", rec.Body)
	}
}

func TestIdempotency_reusedKeyWithDifferentBodyIs422(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	e := idemEngine(gkidempotency.Config[string]{Store: newFakeStore()})
	e.POST("/pay", func(c *gin.Context) { runs.Add(1); c.Status(http.StatusCreated) })

	post(t, e, "/pay", "k", `{"amount":10}`)
	rec := post(t, e, "/pay", "k", `{"amount":99}`)

	if rec.Code != http.StatusUnprocessableEntity || runs.Load() != 1 {
		t.Fatalf("status %d runs %d, want 422 and 1", rec.Code, runs.Load())
	}
}

func TestIdempotency_inFlightRequestIs409(t *testing.T) {
	t.Parallel()
	started, release := make(chan struct{}), make(chan struct{})
	var runs atomic.Int32
	e := idemEngine(gkidempotency.Config[string]{Store: newFakeStore()})
	e.POST("/slow", func(c *gin.Context) {
		runs.Add(1)
		close(started)
		<-release
		c.Status(http.StatusCreated)
	})

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- post(t, e, "/slow", "k", "x") }()
	<-started

	rec := post(t, e, "/slow", "k", "x")
	if rec.Code != http.StatusConflict || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("in-flight retry = %d Retry-After=%q", rec.Code, rec.Header().Get("Retry-After"))
	}
	close(release)
	if first := <-done; first.Code != http.StatusCreated {
		t.Fatalf("first request = %d", first.Code)
	}
	if runs.Load() != 1 {
		t.Fatalf("handler ran %d times", runs.Load())
	}
}

func TestIdempotency_serverErrorIsReleasedSoRetryRunsAgain(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	store := newFakeStore()
	e := idemEngine(gkidempotency.Config[string]{Store: store})
	e.POST("/flaky", func(c *gin.Context) {
		if runs.Add(1) == 1 {
			c.Status(http.StatusInternalServerError)

			return
		}
		c.Status(http.StatusCreated)
	})

	if rec := post(t, e, "/flaky", "k", "x"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("first = %d", rec.Code)
	}
	if store.held() != 0 {
		t.Fatal("the 5xx key was not released")
	}
	if !store.releaseHasDead {
		t.Fatal("Release context must have a deadline")
	}
	if rec := post(t, e, "/flaky", "k", "x"); rec.Code != http.StatusCreated || runs.Load() != 2 {
		t.Fatalf("retry = %d after %d runs, want 201 after 2", rec.Code, runs.Load())
	}
	if !store.completeHasDead {
		t.Fatal("Complete context must have a deadline")
	}
}

func TestIdempotency_nonCacheableErrorStatusesReleaseKey(t *testing.T) {
	t.Parallel()
	for _, status := range []int{
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusTooManyRequests,
	} {
		store := newFakeStore()
		e := idemEngine(gkidempotency.Config[string]{Store: store})
		e.POST("/x", func(c *gin.Context) { c.Status(status) })
		if rec := post(t, e, "/x", "k", "x"); rec.Code != status {
			t.Fatalf("status = %d, want %d", rec.Code, status)
		}
		if store.held() != 0 {
			t.Fatalf("status %d left its key claimed", status)
		}
	}
}

func TestIdempotency_clientErrorIsStoredAndReplayed(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	e := idemEngine(gkidempotency.Config[string]{Store: newFakeStore()})
	e.POST("/x", func(c *gin.Context) { runs.Add(1); c.Status(http.StatusBadRequest) })

	post(t, e, "/x", "k", "x")
	if rec := post(t, e, "/x", "k", "x"); rec.Code != http.StatusBadRequest || runs.Load() != 1 {
		t.Fatalf("retry = %d runs %d", rec.Code, runs.Load())
	}
}

func TestIdempotency_panicReleasesTheKey(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	store := newFakeStore()
	e := idemEngine(gkidempotency.Config[string]{Store: store},
		ginlib.Recovery(nethttp.Config{Logger: quietLogger()}))
	// Recovery sits before Idempotency here, so it catches the re-thrown panic.
	e.POST("/boom", func(*gin.Context) {
		if runs.Add(1) == 1 {
			panic("boom")
		}
	})

	if rec := post(t, e, "/boom", "k", "x"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic response = %d", rec.Code)
	}
	if store.held() != 0 {
		t.Fatal("a panicking handler left its key claimed")
	}
	if rec := post(t, e, "/boom", "k", "x"); rec.Code != http.StatusOK || runs.Load() != 2 {
		t.Fatalf("retry = %d after %d runs", rec.Code, runs.Load())
	}
}

func TestIdempotency_storeOutageRefusesToRunTheHandler(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	store := newFakeStore()
	store.reserveErr = errors.New("connection refused")
	e := idemEngine(gkidempotency.Config[string]{Store: store})
	e.POST("/pay", func(c *gin.Context) { runs.Add(1); c.Status(http.StatusCreated) })

	rec := post(t, e, "/pay", "k", "x")
	if rec.Code != http.StatusServiceUnavailable || runs.Load() != 0 {
		t.Fatalf("status %d runs %d; a store outage must fail closed", rec.Code, runs.Load())
	}
	if strings.Contains(rec.Body.String(), "refused") {
		t.Fatalf("store error leaked: %s", rec.Body)
	}
}

func TestIdempotency_completeFailureIsLogged(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	store := newFakeStore()
	store.completeErr = errors.New("disk full")
	e := idemEngine(gkidempotency.Config[string]{Store: store, Logger: slog.New(slog.NewTextHandler(&buf, nil))})
	e.POST("/x", func(c *gin.Context) { c.Status(http.StatusCreated) })

	if rec := post(t, e, "/x", "k", "x"); rec.Code != http.StatusCreated {
		t.Fatalf("the response must still go out, got %d", rec.Code)
	}
	if !strings.Contains(buf.String(), "idempotency complete failed") || !strings.Contains(buf.String(), "disk full") {
		t.Fatalf("Complete failure was swallowed: %q", buf.String())
	}
}

func TestIdempotency_requiredAndOptionalKey(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	handler := func(c *gin.Context) { runs.Add(1); c.Status(http.StatusCreated) }

	req := idemEngine(gkidempotency.Config[string]{Store: newFakeStore(), Required: true})
	req.POST("/x", handler)
	if rec := post(t, req, "/x", "", "x"); rec.Code != http.StatusBadRequest || runs.Load() != 0 {
		t.Fatalf("required, no key: %d runs %d", rec.Code, runs.Load())
	}

	store := newFakeStore()
	opt := idemEngine(gkidempotency.Config[string]{Store: store})
	opt.POST("/x", handler)
	post(t, opt, "/x", "", "x")
	post(t, opt, "/x", "", "x")
	if runs.Load() != 2 || store.held() != 0 {
		t.Fatalf(
			"optional, no key: runs %d held %d; requests must pass through undeduplicated",
			runs.Load(),
			store.held(),
		)
	}
}

func TestIdempotency_rejectsBadKeys(t *testing.T) {
	t.Parallel()
	e := idemEngine(gkidempotency.Config[string]{Store: newFakeStore()})
	e.POST("/x", func(c *gin.Context) { c.Status(http.StatusCreated) })
	for _, bad := range []string{"has space", strings.Repeat("k", 256), "nul\x01"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", http.NoBody)
		req.Header["Idempotency-Key"] = []string{bad}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("key %q accepted with %d", bad, rec.Code)
		}
	}
}

func TestIdempotency_safeMethodsAreIgnored(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	var runs atomic.Int32
	e := idemEngine(gkidempotency.Config[string]{Store: store, Required: true})
	e.GET("/x", func(c *gin.Context) { runs.Add(1); c.Status(http.StatusOK) })
	for range 2 {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody)
		req.Header.Set("Idempotency-Key", "k")
		e.ServeHTTP(httptest.NewRecorder(), req)
	}
	if runs.Load() != 2 || store.held() != 0 {
		t.Fatalf("GET runs %d held %d", runs.Load(), store.held())
	}
}

func TestIdempotency_unauthenticatedIs401(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	e := idemEngine(gkidempotency.Config[string]{
		Store: newFakeStore(),
		Owner: func(*gin.Context) (string, bool) { return "", false },
	})
	e.POST("/x", func(c *gin.Context) { runs.Add(1) })
	if rec := post(t, e, "/x", "k", "x"); rec.Code != http.StatusUnauthorized || runs.Load() != 0 {
		t.Fatalf("status %d runs %d", rec.Code, runs.Load())
	}
}

func TestIdempotency_keyIsScopedByOwner(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	var who atomic.Value
	who.Store("alice")
	e := idemEngine(gkidempotency.Config[string]{
		Store: newFakeStore(),
		Owner: func(*gin.Context) (string, bool) {
			owner, ok := who.Load().(string)
			return owner, ok
		},
	})
	e.POST("/x", func(c *gin.Context) { runs.Add(1); c.Status(http.StatusCreated) })

	post(t, e, "/x", "same", "x")
	who.Store("bob")
	post(t, e, "/x", "same", "x")
	if runs.Load() != 2 {
		t.Fatalf("handler ran %d times; two owners must not share a key", runs.Load())
	}
}

func TestIdempotency_oversizedBodyIs413(t *testing.T) {
	t.Parallel()
	e := idemEngine(gkidempotency.Config[string]{Store: newFakeStore(), BodyLimit: 8})
	e.POST("/x", func(c *gin.Context) { c.Status(http.StatusCreated) })
	if rec := post(t, e, "/x", "k", strings.Repeat("a", 64)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestIdempotency_oversizedResponseReleasesTheKey(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	store := newFakeStore()
	e := idemEngine(gkidempotency.Config[string]{Store: store, ResponseLimit: 8})
	e.POST("/big", func(c *gin.Context) {
		runs.Add(1)
		c.String(http.StatusOK, strings.Repeat("a", 64))
	})

	first := post(t, e, "/big", "k", "x")
	if first.Body.Len() != 64 {
		t.Fatalf("the client must still get the full body, got %d bytes", first.Body.Len())
	}
	if store.held() != 0 {
		t.Fatal("an unreplayable response left its key stored")
	}
	post(t, e, "/big", "k", "x")
	if runs.Load() != 2 {
		t.Fatalf("handler ran %d times, want 2", runs.Load())
	}
}
