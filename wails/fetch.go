package wailskit

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
)

// fetchHost is the placeholder authority of the requests a [Fetcher] builds.
// The handler routes on the path, so the host is never contacted.
const fetchHost = "http://wails.localhost"

// FetchRequest is one API call forwarded from the web view. Body is base64.
type FetchRequest struct {
	Headers map[string][]string `json:"headers"`
	Method  string              `json:"method"`
	// Path is the request path plus its query string, such as "/v1/me?x=1".
	Path string `json:"path"`
	Body string `json:"body"`
}

// FetchResponse is the handler's answer to a [FetchRequest]. Body is base64.
type FetchResponse struct {
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
	Status  int                 `json:"status"`
}

// Fetcher runs API calls through an [http.Handler]. Register it as a Wails
// service so the injected fetch shim can reach it: a Wails Android web view
// hands the asset handler every request as a bodiless GET and drops any status
// other than 200, so a POST such as a sign-in never reaches the API. The shim
// sends the call through the JavaScript bridge instead, and the handler (the
// proxy with its cookie jar) sees the real method, headers and body.
//
// The bound method is "go.ralva.dev/wailskit.Fetcher.Fetch".
type Fetcher struct {
	handler http.Handler
}

// NewFetcher returns a Fetcher that serves calls with h, usually the handler
// returned by [Handler].
func NewFetcher(h http.Handler) *Fetcher {
	return &Fetcher{handler: h}
}

// Fetch serves req through the handler and returns the full response, whatever
// its status. An error means the call could not be built, not that the API
// answered badly.
func (f *Fetcher) Fetch(req FetchRequest) (FetchResponse, error) {
	raw, err := base64.StdEncoding.DecodeString(req.Body)
	if err != nil {
		return FetchResponse{}, fmt.Errorf("wailskit: fetch body is not base64: %w", err)
	}
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	if !strings.HasPrefix(req.Path, "/") {
		return FetchResponse{}, fmt.Errorf("wailskit: fetch path %q must start with /", req.Path)
	}
	r, err := http.NewRequestWithContext(context.Background(), method, fetchHost+req.Path, bytes.NewReader(raw))
	if err != nil {
		return FetchResponse{}, fmt.Errorf("wailskit: fetch request: %w", err)
	}
	for name, values := range req.Headers {
		for _, value := range values {
			r.Header.Add(name, value)
		}
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, r)
	res := rec.Result()
	defer res.Body.Close()

	out := rec.Body.Bytes()
	headers := res.Header.Clone()
	headers.Del("Content-Length")

	return FetchResponse{
		Status:  res.StatusCode,
		Headers: headers,
		Body:    base64.StdEncoding.EncodeToString(out),
	}, nil
}
