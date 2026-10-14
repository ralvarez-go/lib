package etag_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gketag "github.com/ralvarezdev/ginkit/etag"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/etag"
)

const cacheControl = "private, max-age=60"

// notModifiedEngine serves /x through NotModified and counts how often the
// expensive part after it ran.
func notModifiedEngine(tag string) (engine *gin.Engine, runs *int) {
	gin.SetMode(gin.TestMode)
	count := 0
	h := func(c *gin.Context) {
		if gketag.NotModified(c, tag, cacheControl) {
			return
		}
		count++
		c.String(http.StatusOK, "body")
	}
	engine = gin.New()
	engine.GET("/x", h)
	engine.HEAD("/x", h)
	engine.POST("/x", h)

	return engine, &count
}

func conditional(t *testing.T, e *gin.Engine, method, ifNoneMatch string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, "/x", http.NoBody)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	return rec
}

func TestNotModified_firstRequestGetsTheHeadersAndTheBody(t *testing.T) {
	t.Parallel()
	tag := etag.Weak("p1", "t1")
	e, runs := notModifiedEngine(tag)

	rec := conditional(t, e, http.MethodGet, "")

	if rec.Code != http.StatusOK || rec.Body.String() != "body" || *runs != 1 {
		t.Fatalf("status=%d body=%q runs=%d, want 200, body, 1", rec.Code, rec.Body.String(), *runs)
	}
	if rec.Header().Get("ETag") != tag || rec.Header().Get("Cache-Control") != cacheControl {
		t.Errorf("headers = %v, want ETag %q and Cache-Control %q", rec.Header(), tag, cacheControl)
	}
}

func TestNotModified_matchingTagIs304WithTheHeadersAndNoBody(t *testing.T) {
	t.Parallel()
	tag := etag.Weak("p1", "t1")
	e, runs := notModifiedEngine(tag)

	rec := conditional(t, e, http.MethodGet, tag)

	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || *runs != 0 {
		t.Fatalf("status=%d body=%q runs=%d, want 304, empty, 0", rec.Code, rec.Body.String(), *runs)
	}
	if rec.Header().Get("ETag") != tag || rec.Header().Get("Cache-Control") != cacheControl {
		t.Errorf("the 304 lacks the validator headers: %v", rec.Header())
	}
}

func TestNotModified_weakComparison(t *testing.T) {
	t.Parallel()
	tag := etag.Weak("p1", "t1")
	e, _ := notModifiedEngine(tag)

	for name, header := range map[string]string{
		"strong form, as a rewriting proxy sends it": strings.TrimPrefix(tag, "W/"),
		"a list containing the tag":                  `"stale", ` + tag,
		"star":                                       "*",
	} {
		if got := conditional(t, e, http.MethodGet, header).Code; got != http.StatusNotModified {
			t.Errorf("%s: status = %d, want 304", name, got)
		}
	}
}

func TestNotModified_staleTagGetsAFullResponse(t *testing.T) {
	t.Parallel()
	e, runs := notModifiedEngine(etag.Weak("p1", "t2"))

	rec := conditional(t, e, http.MethodGet, etag.Weak("p1", "t1"))

	if rec.Code != http.StatusOK || *runs != 1 {
		t.Fatalf("status=%d runs=%d, want 200 and 1", rec.Code, *runs)
	}
}

func TestNotModified_headIs304TooButPostNever(t *testing.T) {
	t.Parallel()
	tag := etag.Weak("p1", "t1")
	e, runs := notModifiedEngine(tag)

	if got := conditional(t, e, http.MethodHead, tag).Code; got != http.StatusNotModified {
		t.Errorf("HEAD status = %d, want 304", got)
	}
	post := conditional(t, e, http.MethodPost, tag)
	if post.Code == http.StatusNotModified || *runs != 1 {
		t.Errorf("POST status=%d runs=%d: a match on a non-safe method must not be a 304", post.Code, *runs)
	}
	if post.Header().Get("ETag") != tag {
		t.Errorf("POST response lacks the ETag: %v", post.Header())
	}
}

func TestNotModified_noCacheControlWhenNoneGiven(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/x", func(c *gin.Context) {
		gketag.NotModified(c, `W/"a"`, "")
		c.Status(http.StatusOK)
	})

	rec := conditional(t, e, http.MethodGet, "")

	if _, ok := rec.Header()["Cache-Control"]; ok {
		t.Errorf("Cache-Control set although none was given: %v", rec.Header())
	}
}
