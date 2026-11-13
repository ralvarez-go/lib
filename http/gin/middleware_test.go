package gin_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/nethttp"
	"go.ralva.dev/lib/http/rest/problem"

	ginlib "go.ralva.dev/lib/http/gin"
)

type signup struct {
	Name string `binding:"required" json:"first_name"`
	Age  int    `binding:"min=1"    json:"age"`
}

func engine(mw ...gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(mw...)

	return e
}

func do(t *testing.T, e *gin.Engine, method, target string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	if body == nil {
		body = http.NoBody
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, body)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	return rec
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) problem.Problem {
	t.Helper()
	var p problem.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body is not a problem: %v: %s", err, rec.Body)
	}

	return p
}

func quietLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestRequestID_setsHeaderAndContext(t *testing.T) {
	t.Parallel()
	var got string
	e := engine(ginlib.RequestID())
	e.GET("/x", func(c *gin.Context) { got = ginlib.CorrelationID(c) })
	rec := do(t, e, http.MethodGet, "/x", nil)

	if got == "" || rec.Header().Get(nethttp.RequestIDHeader) != got {
		t.Fatalf("context %q, header %q", got, rec.Header().Get(nethttp.RequestIDHeader))
	}
}

func TestRequestID_rejectsUnsafeInbound(t *testing.T) {
	t.Parallel()
	e := engine(ginlib.RequestID())
	e.GET("/x", func(*gin.Context) {})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody)
	req.Header["X-Request-Id"] = []string{"bad id\nforged"}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if got := rec.Header().Get(nethttp.RequestIDHeader); got == "bad id\nforged" || !nethttp.ValidRequestID(got) {
		t.Fatalf("unsafe id echoed: %q", got)
	}
}

func TestAbortProblem_stampsAndStopsChain(t *testing.T) {
	t.Parallel()
	reached := false
	e := engine(ginlib.RequestID(), func(c *gin.Context) {
		ginlib.AbortProblem(c, problem.FromStatus(http.StatusUnauthorized, "no token"))
	})
	e.GET("/secure", func(*gin.Context) { reached = true })
	rec := do(t, e, http.MethodGet, "/secure", nil)

	if reached {
		t.Fatal("handler ran after AbortProblem")
	}
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("Content-Type") != problem.ContentType {
		t.Fatalf("status %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	p := decodeProblem(t, rec)
	if p.Instance != "/secure" || p.CorrelationID() != rec.Header().Get(nethttp.RequestIDHeader) ||
		p.CorrelationID() == "" {
		t.Fatalf("problem = %+v", p)
	}
}

func TestAbortProblem_zeroStatusIs500(t *testing.T) {
	t.Parallel()
	e := engine()
	e.GET("/x", func(c *gin.Context) { ginlib.AbortProblem(c, problem.Problem{}) })
	if rec := do(t, e, http.MethodGet, "/x", nil); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestRecovery_returnsProblemAndOuterMiddlewareResumes(t *testing.T) {
	t.Parallel()
	outerStatus := 0
	e := engine(
		func(c *gin.Context) { // outer: sits before Recovery, so it must resume after the panic
			c.Next()
			outerStatus = c.Writer.Status()
		},
		ginlib.RequestID(),
		ginlib.Recovery(nethttp.Config{Logger: quietLogger()}),
	)
	e.GET("/boom", func(*gin.Context) { panic("secret internals") })
	rec := do(t, e, http.MethodGet, "/boom", nil)

	if rec.Code != http.StatusInternalServerError || outerStatus != http.StatusInternalServerError {
		t.Fatalf("status %d, outer saw %d", rec.Code, outerStatus)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("panic value leaked: %s", rec.Body)
	}
	if p := decodeProblem(
		t,
		rec,
	); p.CorrelationID() != rec.Header().Get(nethttp.RequestIDHeader) ||
		p.CorrelationID() == "" {
		t.Fatalf("problem = %+v", p)
	}
}

func TestRecovery_passesThroughWithoutPanic(t *testing.T) {
	t.Parallel()
	e := engine(ginlib.Recovery(nethttp.Config{Logger: quietLogger()}))
	e.GET("/ok", func(c *gin.Context) { c.String(http.StatusTeapot, "tea") })
	rec := do(t, e, http.MethodGet, "/ok", nil)
	if rec.Code != http.StatusTeapot || rec.Body.String() != "tea" {
		t.Fatalf("status %d body %q", rec.Code, rec.Body)
	}
}

func TestLogger_recordsRequestWithoutQuery(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	e := engine(ginlib.RequestID(), ginlib.Logger(ginlib.LoggerConfig{
		Logger: logger,
		UserID: func(c *gin.Context) string { return c.GetString("uid") },
	}))
	e.GET("/things/:id", func(c *gin.Context) {
		c.Set("uid", "u-7")
		c.Status(http.StatusNotFound)
	})
	do(t, e, http.MethodGet, "/things/9?token=supersecret", nil)

	line := buf.String()
	if strings.Contains(line, "supersecret") || strings.Contains(line, "token") {
		t.Fatalf("query string logged: %s", line)
	}
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("log line is not JSON: %v: %s", err, line)
	}
	want := map[string]any{
		"path":    "/things/9",
		"route":   "/things/:id",
		"status":  float64(404),
		"user_id": "u-7",
		"level":   "WARN",
	}
	for k, v := range want {
		if rec[k] != v {
			t.Fatalf("%s = %v, want %v (%s)", k, rec[k], v, line)
		}
	}
	if rec["correlation_id"] == "" || rec["correlation_id"] == nil {
		t.Fatalf("no correlation_id: %s", line)
	}
}

func TestLogger_skipsPathsAndOmitsEmptyUser(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	e := engine(ginlib.Logger(ginlib.LoggerConfig{
		Logger:    slog.New(slog.NewJSONHandler(&buf, nil)),
		UserID:    func(*gin.Context) string { return "" },
		SkipPaths: []string{"/healthz"},
	}))
	e.GET("/healthz", func(*gin.Context) {})
	e.GET("/x", func(*gin.Context) {})

	do(t, e, http.MethodGet, "/healthz", nil)
	if buf.Len() != 0 {
		t.Fatalf("skipped path was logged: %s", buf.String())
	}
	do(t, e, http.MethodGet, "/x", nil)
	if strings.Contains(buf.String(), "user_id") {
		t.Fatalf("empty user_id should be omitted: %s", buf.String())
	}
}

func TestLogger_serverErrorIsErrorLevel(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	e := engine(ginlib.Logger(ginlib.LoggerConfig{Logger: slog.New(slog.NewJSONHandler(&buf, nil))}))
	e.GET("/x", func(c *gin.Context) { c.Status(http.StatusInternalServerError) })
	do(t, e, http.MethodGet, "/x", nil)
	if !strings.Contains(buf.String(), `"level":"ERROR"`) {
		t.Fatalf("5xx not logged at ERROR: %s", buf.String())
	}
}

func TestMaxBodySize_mapsTo413(t *testing.T) {
	t.Parallel()
	e := engine(ginlib.MaxBodySize(8))
	e.POST("/x", func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			ginlib.AbortProblem(c, ginlib.ValidationProblem(err, http.StatusBadRequest))

			return
		}
		c.Status(http.StatusOK)
	})

	if rec := do(t, e, http.MethodPost, "/x", strings.NewReader("tiny")); rec.Code != http.StatusOK {
		t.Fatalf("small body status = %d", rec.Code)
	}
	rec := do(t, e, http.MethodPost, "/x", strings.NewReader(strings.Repeat("a", 64)))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413", rec.Code)
	}
}

func TestIsBodyTooLarge(t *testing.T) {
	t.Parallel()
	if ginlib.IsBodyTooLarge(errors.New("other")) {
		t.Fatal("unrelated error reported as too large")
	}
	if !ginlib.IsBodyTooLarge(&http.MaxBytesError{Limit: 1}) {
		t.Fatal("MaxBytesError not recognised")
	}
}

func bindErr(t *testing.T) error {
	t.Helper()
	ginlib.RegisterValidators()
	e := engine()
	var out error
	e.POST("/x", func(c *gin.Context) {
		var s signup
		out = c.ShouldBindJSON(&s)
	})
	do(t, e, http.MethodPost, "/x", strings.NewReader(`{"age":0}`))
	if out == nil {
		t.Fatal("expected a bind error")
	}

	return out //nolint:wrapcheck // the raw bind error is what the tests feed to ValidationProblem
}

func TestValidationProblem_map(t *testing.T) {
	t.Parallel()
	p := ginlib.ValidationProblem(bindErr(t), http.StatusUnprocessableEntity)
	if p.Status != http.StatusUnprocessableEntity || p.Detail != ginlib.MsgValidationFailed {
		t.Fatalf("problem = %+v", p)
	}
	fields := p.Fields()
	if fields["first_name"] == "" || fields["age"] == "" {
		t.Fatalf("fields = %v", fields)
	}
}

func TestValidationProblemList_sortedPointers(t *testing.T) {
	t.Parallel()
	p := ginlib.ValidationProblemList(bindErr(t), http.StatusBadRequest)
	list := p.FieldErrors()
	if len(list) != 2 || list[0].Pointer != "/age" || list[1].Pointer != "/first_name" {
		t.Fatalf("list = %+v", list)
	}
	if p.Fields() != nil {
		t.Fatal("list form must not expose a field map")
	}
}

func TestLogger_skipPrefixes(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	e := engine(ginlib.Logger(ginlib.LoggerConfig{
		Logger:       slog.New(slog.NewJSONHandler(&buf, nil)),
		SkipPrefixes: []string{"/assets/"},
	}))
	e.GET("/assets/app.js", func(*gin.Context) {})
	e.GET("/assets", func(*gin.Context) {})
	e.GET("/api/x", func(*gin.Context) {})

	do(t, e, http.MethodGet, "/assets/app.js", nil)
	if buf.Len() != 0 {
		t.Fatalf("a path under a skipped prefix was logged: %s", buf.String())
	}
	do(t, e, http.MethodGet, "/assets", nil)
	if !strings.Contains(buf.String(), `"path":"/assets"`) {
		t.Fatalf("/assets is not under the prefix /assets/ and should be logged: %s", buf.String())
	}
	buf.Reset()
	do(t, e, http.MethodGet, "/api/x", nil)
	if !strings.Contains(buf.String(), `"path":"/api/x"`) {
		t.Fatalf("an unrelated path was not logged: %s", buf.String())
	}
}

func TestMaxBodySizeFunc_capIsChosenPerRequest(t *testing.T) {
	t.Parallel()
	e := engine(ginlib.MaxBodySizeFunc(func(c *gin.Context) int64 {
		switch c.FullPath() {
		case "/small":
			return 4
		case "/uncapped":
			return 0
		default:
			return 16
		}
	}))
	read := func(c *gin.Context) {
		if _, err := io.Copy(io.Discard, c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)

			return
		}
		c.Status(http.StatusNoContent)
	}
	e.POST("/small", read)
	e.POST("/big", read)
	e.POST("/uncapped", read)
	body := strings.Repeat("x", 10)

	if got := do(
		t,
		e,
		http.MethodPost,
		"/small",
		strings.NewReader(body),
	).Code; got != http.StatusRequestEntityTooLarge {
		t.Errorf("/small (cap 4) took %d bytes: status %d, want 413", len(body), got)
	}
	if got := do(t, e, http.MethodPost, "/big", strings.NewReader(body)).Code; got != http.StatusNoContent {
		t.Errorf("/big (cap 16) took %d bytes: status %d, want 204", len(body), got)
	}
	if got := do(
		t,
		e,
		http.MethodPost,
		"/uncapped",
		strings.NewReader(strings.Repeat("x", 1<<20)),
	).Code; got != http.StatusNoContent {
		t.Errorf("/uncapped: status %d, want 204", got)
	}
}

func TestRecoveryWith_respondsInTheCallersShapeAndLogsThePanic(t *testing.T) {
	t.Parallel()
	var logged bytes.Buffer
	e := engine(
		ginlib.RequestID(),
		ginlib.RecoveryWith(nethttp.Config{Logger: slog.New(slog.NewTextHandler(&logged, nil))}, func(c *gin.Context) {
			ginlib.Abort(c, http.StatusInternalServerError, "internal server error")
		}),
	)
	e.GET("/boom", func(*gin.Context) { panic("kaboom secret") })

	rec := do(t, e, http.MethodGet, "/boom", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if body := rec.Body.String(); body != `{"data":null,"message":"internal server error","status":500}` {
		t.Errorf("body = %s, want the envelope", body)
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "problem") {
		t.Errorf("Content-Type = %q, want the caller's JSON, not a problem", ct)
	}
	if strings.Contains(rec.Body.String(), "kaboom") {
		t.Errorf("the panic value leaked: %s", rec.Body.String())
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("no X-Request-Id on the recovered response")
	}
	if !strings.Contains(logged.String(), "kaboom secret") || !strings.Contains(logged.String(), "stack") {
		t.Errorf("the panic and its stack were not logged: %s", logged.String())
	}
}

func TestRecoveryWith_correlationIDIsAvailableToRespond(t *testing.T) {
	t.Parallel()
	var seen string
	e := engine(
		ginlib.RequestID(),
		ginlib.RecoveryWith(nethttp.Config{Logger: slog.New(slog.DiscardHandler)}, func(c *gin.Context) {
			seen = ginlib.CorrelationID(c)
			ginlib.Abort(c, http.StatusInternalServerError, "internal server error")
		}),
	)
	e.GET("/boom", func(*gin.Context) { panic("x") })

	rec := do(t, e, http.MethodGet, "/boom", nil)

	if seen == "" || seen != rec.Header().Get("X-Request-Id") {
		t.Errorf("respond saw correlation id %q, response header %q", seen, rec.Header().Get("X-Request-Id"))
	}
}

func TestRecoveryWith_passesThroughWhenNothingPanics(t *testing.T) {
	t.Parallel()
	called := false
	e := engine(
		ginlib.RecoveryWith(
			nethttp.Config{Logger: slog.New(slog.DiscardHandler)},
			func(*gin.Context) { called = true },
		),
	)
	e.GET("/ok", func(c *gin.Context) { c.String(http.StatusOK, "fine") })

	rec := do(t, e, http.MethodGet, "/ok", nil)

	if rec.Code != http.StatusOK || rec.Body.String() != "fine" || called {
		t.Errorf("status=%d body=%q responderCalled=%v", rec.Code, rec.Body.String(), called)
	}
}
