package gzip_test

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gkgzip "go.ralva.dev/lib/http/gin/gzip"

	"github.com/gin-gonic/gin"
)

const gzipPayloadSize = 2048

func gzipRouter(cfg gkgzip.Config) *gin.Engine {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(gkgzip.New(cfg))
	r.GET("/big", func(c *gin.Context) { c.String(http.StatusOK, strings.Repeat("a", gzipPayloadSize)) })
	r.GET("/small", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	return r
}

func gzipProbe(r *gin.Engine, path, acceptEncoding string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody)
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func TestGzipCompressesLargeBody(t *testing.T) {
	t.Parallel()

	rec := gzipProbe(gzipRouter(gkgzip.Config{MinLength: 1}), "/big", "gzip")
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}

	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	body, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if len(body) != gzipPayloadSize {
		t.Errorf("decompressed length = %d, want %d", len(body), gzipPayloadSize)
	}
}

func TestGzipSkipsWithoutAcceptEncoding(t *testing.T) {
	t.Parallel()

	rec := gzipProbe(gzipRouter(gkgzip.Config{MinLength: 1}), "/big", "")
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("Content-Encoding = %q, want empty without Accept-Encoding", got)
	}
	if rec.Body.Len() != gzipPayloadSize {
		t.Errorf("body length = %d, want %d uncompressed", rec.Body.Len(), gzipPayloadSize)
	}
}

func TestGzipSkipsSmallBody(t *testing.T) {
	t.Parallel()

	rec := gzipProbe(gzipRouter(gkgzip.Config{MinLength: gkgzip.DefaultMinLength}), "/small", "gzip")
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("Content-Encoding = %q, want empty under DefaultMinLength", got)
	}
}
