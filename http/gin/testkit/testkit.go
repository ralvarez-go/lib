// Package testkit has small helpers for testing gin handlers and middleware
// with net/http/httptest: build a JSON request, add a bearer token, and decode
// the JSON or problem+json response. It has no dependency beyond gin and
// restkit, and it is a separate package so production code never imports it.
//
// Deprecated: no caller in the workspace uses this package; use net/http/httptest
// directly. It will be removed in the next major.
package testkit

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/problem"
)

const (
	headerContentType   = "Content-Type"
	headerAuthorization = "Authorization"
	contentTypeJSON     = "application/json"
	contentTypeProblem  = "application/problem+json"
	bearerPrefix        = "Bearer "
)

// Setup puts gin in test mode, which silences its debug logging. Call it from a
// test or TestMain. gin's mode is process-global.
func Setup() {
	gin.SetMode(gin.TestMode)
}

// NewRequest builds a request and a fresh recorder. A non-nil body is encoded
// as JSON and the Content-Type is set to application/json; a nil body sends no
// body. It fails the test if the body cannot be encoded.
func NewRequest(tb testing.TB, method, path string, body any) (*http.Request, *httptest.ResponseRecorder) {
	tb.Helper()

	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			tb.Fatalf("testkit.NewRequest: encode body: %v", err)
		}
	}
	req := httptest.NewRequestWithContext(tb.Context(), method, path, &buf)
	if body != nil {
		req.Header.Set(headerContentType, contentTypeJSON)
	}

	return req, httptest.NewRecorder()
}

// WithBearer sets "Authorization: Bearer <token>" on req and returns it.
func WithBearer(req *http.Request, token string) *http.Request {
	req.Header.Set(headerAuthorization, bearerPrefix+token)

	return req
}

// WithHeader sets a header on req and returns it, so a call chains onto
// NewRequest or WithBearer.
func WithHeader(req *http.Request, key, value string) *http.Request {
	req.Header.Set(key, value)

	return req
}

// Serve sends req through h and returns the recorded response. It is
// h.ServeHTTP(rec, req) with the recorder created for you.
func Serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

// DecodeJSON decodes the recorded body into a T and fails the test if it is not
// valid JSON for T. Unknown fields are rejected, so a response that grows a
// field fails loudly instead of being ignored.
func DecodeJSON[T any]( //nolint:ireturn // T is the caller's concrete type
	tb testing.TB,
	rec *httptest.ResponseRecorder,
) T {
	tb.Helper()

	var out T
	dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		tb.Fatalf("testkit.DecodeJSON: %v; body: %s", err, rec.Body.String())
	}

	return out
}

// DecodeProblem decodes the recorded body as an RFC 9457 problem. It fails the
// test if the Content-Type is not application/problem+json or the body does not
// decode, so a handler that answers an error in the wrong shape is caught.
func DecodeProblem(tb testing.TB, rec *httptest.ResponseRecorder) problem.Problem {
	tb.Helper()

	if ct := rec.Header().Get(headerContentType); !strings.HasPrefix(ct, contentTypeProblem) {
		tb.Fatalf(
			"testkit.DecodeProblem: Content-Type = %q, want %s; body: %s",
			ct,
			contentTypeProblem,
			rec.Body.String(),
		)
	}
	var p problem.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		tb.Fatalf("testkit.DecodeProblem: %v; body: %s", err, rec.Body.String())
	}

	return p
}
