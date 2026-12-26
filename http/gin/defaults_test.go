package gin_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	ginlib "go.ralva.dev/lib/http/gin"
)

func TestDefaultConstants(t *testing.T) {
	t.Parallel()

	if ginlib.DefaultMaxBodyBytes != 1<<20 {
		t.Errorf("DefaultMaxBodyBytes = %d, want %d", ginlib.DefaultMaxBodyBytes, 1<<20)
	}
	if ginlib.DefaultReadinessTimeout != 3*time.Second {
		t.Errorf("DefaultReadinessTimeout = %v, want 3s", ginlib.DefaultReadinessTimeout)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ginlib.MaxBodySize(ginlib.DefaultMaxBodyBytes))
	r.POST("/echo", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.Status(http.StatusRequestEntityTooLarge)

			return
		}
		c.Data(http.StatusOK, "text/plain", body)
	})
	r.GET("/readyz", ginlib.ReadinessWithTimeout(ginlib.DefaultReadinessTimeout, map[string]ginlib.Check{
		"ok": func(context.Context) error { return nil },
	}))

	postReq := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/echo", strings.NewReader("hi"))
	postRec := httptest.NewRecorder()
	r.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK || postRec.Body.String() != "hi" {
		t.Fatalf("POST /echo = %d %q, want 200 \"hi\"", postRec.Code, postRec.Body.String())
	}

	readyReq := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", http.NoBody)
	readyRec := httptest.NewRecorder()
	r.ServeHTTP(readyRec, readyReq)
	if readyRec.Code != http.StatusOK {
		t.Fatalf("GET /readyz = %d, want 200", readyRec.Code)
	}
}
