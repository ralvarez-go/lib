package httpcache_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.ralva.dev/lib/http/rest/httpcache"
)

func TestOnEvent_missThenHit(t *testing.T) {
	t.Parallel()
	var events []httpcache.Event
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "private, max-age=60")
		_, _ = io.WriteString(w, "body")
	}))
	defer srv.Close()

	tr := mustTransport(t, httpcache.Config{
		Store:   newMemStore(),
		OnEvent: func(e httpcache.Event) { events = append(events, e) },
	})

	_, _ = get(t, tr, srv.URL+"/r", "")
	_, _ = get(t, tr, srv.URL+"/r", "")

	if len(events) != 2 || events[0].Kind != httpcache.EventMiss || events[1].Kind != httpcache.EventHit {
		t.Fatalf("events = %+v, want miss then hit", events)
	}
	if events[0].Key == "" {
		t.Fatal("event key is empty")
	}
}

func TestOnEvent_revalidated(t *testing.T) {
	t.Parallel()
	const tag = `W/"v1"`
	var events []httpcache.Event
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)

			return
		}
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", "max-age=0")
		_, _ = io.WriteString(w, "body")
	}))
	defer srv.Close()

	tr := mustTransport(t, httpcache.Config{
		Store:   newMemStore(),
		OnEvent: func(e httpcache.Event) { events = append(events, e) },
	})

	_, _ = get(t, tr, srv.URL+"/r", "")
	_, _ = get(t, tr, srv.URL+"/r", "")

	if len(events) != 2 || events[0].Kind != httpcache.EventMiss || events[1].Kind != httpcache.EventRevalidated {
		t.Fatalf("events = %+v, want miss then revalidated", events)
	}
}

func TestOnEvent_offlineMissThenHit(t *testing.T) {
	t.Parallel()
	var events []httpcache.Event
	store := newMemStore()
	tr := mustTransport(t, httpcache.Config{
		Store:   store,
		Mode:    httpcache.ModeOffline,
		OnEvent: func(e httpcache.Event) { events = append(events, e) },
	})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/r", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	//nolint:bodyclose // a miss returns a nil response and an error, so there is no body to close
	if _, err := tr.RoundTrip(req); !errors.Is(err, httpcache.ErrOfflineMiss) {
		t.Fatalf("error = %v, want ErrOfflineMiss", err)
	}
	if err := store.Put(t.Context(), httpcache.DefaultKey(req), httpcache.Entry{Body: []byte("cached")}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	_, _ = get(t, tr, "https://example.test/r", "")

	if len(events) != 2 || events[0].Kind != httpcache.EventOfflineMiss || events[1].Kind != httpcache.EventHit {
		t.Fatalf("events = %+v, want offline-miss then hit", events)
	}
}

func TestEventKindString(t *testing.T) {
	t.Parallel()
	for kind, want := range map[httpcache.EventKind]string{
		httpcache.EventMiss:        "miss",
		httpcache.EventHit:         "hit",
		httpcache.EventRevalidated: "revalidated",
		httpcache.EventOfflineMiss: "offline-miss",
		httpcache.EventKind(99):    "unknown",
	} {
		if got := kind.String(); got != want {
			t.Errorf("EventKind(%d).String() = %q, want %q", kind, got, want)
		}
	}
}

func TestModeString(t *testing.T) {
	t.Parallel()
	cases := []struct {
		mode httpcache.Mode
		want string
	}{
		{httpcache.ModeNormal, "normal"},
		{httpcache.ModeOffline, "offline"},
		{httpcache.ModeRefresh, "refresh"},
		{httpcache.Mode(99), "unknown"},
	}
	for _, c := range cases {
		if got := c.mode.String(); got != c.want {
			t.Errorf("Mode(%d).String() = %q, want %q", c.mode, got, c.want)
		}
	}
}
