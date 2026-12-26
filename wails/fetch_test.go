package wails

import (
	"encoding/base64"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestFetcherForwardsMethodHeadersAndBody(t *testing.T) {
	t.Parallel()
	var gotMethod, gotPath, gotType, gotBody string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotType = r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type")
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		w.Header().Set("X-Reply", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	res, err := NewFetcher(h).Fetch(FetchRequest{
		Method:  http.MethodPost,
		Path:    "/v1/auth/login?next=%2F",
		Headers: map[string][]string{"Content-Type": {"application/json"}},
		Body:    b64(`{"email":"a@b.c"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/auth/login?next=%2F" || gotType != "application/json" ||
		gotBody != `{"email":"a@b.c"}` {
		t.Fatalf("handler saw %s %s %s %q", gotMethod, gotPath, gotType, gotBody)
	}
	if res.Status != http.StatusCreated {
		t.Fatalf("status = %d, want 201: the status must pass through, not only 200", res.Status)
	}
	if res.Headers["X-Reply"][0] != "yes" {
		t.Fatalf("headers = %v", res.Headers)
	}
	if got, _ := base64.StdEncoding.DecodeString(res.Body); string(got) != `{"ok":true}` {
		t.Fatalf("body = %q", got)
	}
}

func TestFetcherPassesErrorStatusesThrough(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusUnauthorized, http.StatusNoContent, http.StatusInternalServerError} {
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		res, err := NewFetcher(h).Fetch(FetchRequest{Path: "/v1/me"})
		if err != nil || res.Status != status {
			t.Fatalf("status %d: got %d, err %v", status, res.Status, err)
		}
	}
}

func TestFetcherDefaultsToGet(t *testing.T) {
	t.Parallel()
	var method string
	h := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { method = r.Method })
	if _, err := NewFetcher(h).Fetch(FetchRequest{Path: "/health"}); err != nil || method != http.MethodGet {
		t.Fatalf("method = %q, err %v", method, err)
	}
}

func TestFetcherRejectsBadInput(t *testing.T) {
	t.Parallel()
	f := NewFetcher(http.NotFoundHandler())
	for name, req := range map[string]FetchRequest{
		"bad base64":    {Path: "/v1/x", Body: "!!"},
		"relative path": {Path: "v1/x"},
		"bad method":    {Method: "BAD METHOD", Path: "/v1/x"},
	} {
		if _, err := f.Fetch(req); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestFetcherThroughHandlerKeepsCookies(t *testing.T) {
	t.Parallel()
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/login" {
			http.SetCookie(w, &http.Cookie{
				Name: "sid", Value: "s1", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})

			return
		}
		if c, err := r.Cookie("sid"); err == nil {
			_, _ = w.Write([]byte(html.EscapeString(c.Value)))
		}
	})
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	h, _, err := Handler(Config{Assets: assets, API: ProxyConfig{Target: target}, Routes: []string{"/v1/"}})
	if err != nil {
		t.Fatal(err)
	}
	f := NewFetcher(h)
	login, err := f.Fetch(FetchRequest{Method: http.MethodPost, Path: "/v1/auth/login"})
	if err != nil || login.Headers["Set-Cookie"] != nil {
		t.Fatalf("login: %v, Set-Cookie must stay in the shell: %v", err, login.Headers)
	}
	me, err := f.Fetch(FetchRequest{Path: "/v1/me"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := base64.StdEncoding.DecodeString(me.Body); string(got) != "s1" {
		t.Fatalf("the next call carried cookie %q, want s1", got)
	}
}

func TestInjectHead(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"<html><head><title>x</title></head></html>": "<html><head><S><title>x</title></head></html>",
		"<HTML><HEAD lang=a></HEAD></HTML>":          "<HTML><HEAD lang=a><S></HEAD></HTML>",
		"<html>no head</html>":                       "<S><html>no head</html>",
		strings.Repeat("a", 3) + "<head":             "<S>aaa<head",
	}
	for page, want := range tests {
		if got := string(injectHead([]byte(page), "<S>")); got != want {
			t.Errorf("injectHead(%q) = %q, want %q", page, got, want)
		}
	}
}
