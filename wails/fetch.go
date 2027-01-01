package wails

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// fetchHost is the placeholder authority of the requests a [Fetcher] builds.
	// The handler routes on the path, so the host is never contacted.
	fetchHost = "http://wails.localhost"

	// defaultFetchTimeout bounds each bridged API call so a hung upstream
	// cannot wedge the web view bridge indefinitely.
	defaultFetchTimeout = 30 * time.Second

	headerContentType = "Content-Type"
)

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
// The bound method is "go.ralva.dev/lib/wails.Fetcher.Fetch".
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
		return FetchResponse{}, fmt.Errorf("wails: fetch body is not base64: %w", err)
	}
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	if !strings.HasPrefix(req.Path, "/") {
		return FetchResponse{}, fmt.Errorf("wails: fetch path %q must start with /", req.Path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultFetchTimeout)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, method, fetchHost+req.Path, bytes.NewReader(raw))
	if err != nil {
		return FetchResponse{}, fmt.Errorf("wails: fetch request: %w", err)
	}
	for name, values := range req.Headers {
		for _, value := range values {
			r.Header.Add(name, value)
		}
	}
	rec := newBufferResponseWriter()
	f.handler.ServeHTTP(rec, r)

	headers := rec.header.Clone()
	headers.Del("Content-Length")

	return FetchResponse{
		Status:  rec.statusCode(),
		Headers: headers,
		Body:    base64.StdEncoding.EncodeToString(rec.body.Bytes()),
	}, nil
}

// bufferResponseWriter captures an HTTP response in memory without importing
// net/http/httptest (which registers test flags in production binaries).
type bufferResponseWriter struct {
	header      http.Header
	body        bytes.Buffer
	status      int
	wroteHeader bool
}

func newBufferResponseWriter() *bufferResponseWriter {
	return &bufferResponseWriter{header: make(http.Header)}
}

func (w *bufferResponseWriter) Header() http.Header { return w.header }

func (w *bufferResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
}

func (w *bufferResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		if w.header.Get(headerContentType) == "" && w.header.Get("Content-Encoding") == "" {
			w.header.Set(headerContentType, http.DetectContentType(p))
		}
		w.WriteHeader(http.StatusOK)
	}

	return w.body.Write(p)
}

func (w *bufferResponseWriter) statusCode() int {
	if !w.wroteHeader {
		return http.StatusOK
	}

	return w.status
}
