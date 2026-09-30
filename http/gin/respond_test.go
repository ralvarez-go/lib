package ginkit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit"
	"github.com/ralvarezdev/restkit/problem"

	"github.com/ralvarezdev/ginkit"
)

func serve(t *testing.T, h gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", h)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", http.NoBody)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func assertResponse(t *testing.T, rec *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("status = %d, want %d", rec.Code, status)
	}
	if got := rec.Body.String(); got != body {
		t.Errorf("body = %s, want %s", got, body)
	}
}

func TestOK(t *testing.T) {
	t.Parallel()
	rec := serve(t, func(c *gin.Context) { ginkit.OK(c, map[string]int{"n": 1}) })
	assertResponse(t, rec, 200, `{"data":{"n":1},"status":200}`)
}

func TestOKList(t *testing.T) {
	t.Parallel()
	next := "abc"
	rec := serve(t, func(c *gin.Context) {
		ginkit.OKList(c, []string{"a"}, restkit.NewCursorMeta(&next))
	})
	assertResponse(t, rec, 200,
		`{"data":["a"],"meta":{"nextCursor":"abc","hasMore":true},"status":200}`)
}

func TestOKMessage(t *testing.T) {
	t.Parallel()
	rec := serve(t, func(c *gin.Context) { ginkit.OKMessage(c, "v", "done") })
	assertResponse(t, rec, 200, `{"data":"v","message":"done","status":200}`)
}

func TestErr(t *testing.T) {
	t.Parallel()
	rec := serve(t, func(c *gin.Context) { ginkit.Err(c, http.StatusNotFound, "not found") })
	assertResponse(t, rec, 404, `{"data":null,"message":"not found","status":404}`)
}

func TestErr_ServerError(t *testing.T) {
	t.Parallel()
	rec := serve(t, func(c *gin.Context) { ginkit.Err(c, http.StatusInternalServerError, "boom") })
	assertResponse(t, rec, 500, `{"data":null,"message":"boom","status":500}`)
}

func TestValidation(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/x", func(c *gin.Context) {
		var in struct {
			Name string `json:"name" binding:"required"`
		}
		if err := c.ShouldBindJSON(&in); err != nil {
			ginkit.Validation(c, err)
		}
	})
	req := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, "/x", strings.NewReader(`{}`),
	)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assertResponse(t, rec, 400,
		`{"data":null,"errors":{"name":"required"},"message":"validation failed","status":400}`)
}

func TestValidation_PlainError(t *testing.T) {
	t.Parallel()
	rec := serve(t, func(c *gin.Context) { ginkit.Validation(c, errors.New("bad")) })
	assertResponse(t, rec, 400,
		`{"data":null,"errors":{"_":"bad"},"message":"validation failed","status":400}`)
}

func TestProblem(t *testing.T) {
	t.Parallel()
	p := problem.FromStatus(http.StatusConflict, "already exists").
		WithErrors(map[string]string{"email": "taken"})
	rec := serve(t, func(c *gin.Context) { ginkit.Problem(c, p) })
	assertResponse(t, rec, 409,
		`{"type":"about:blank","title":"Conflict","detail":"already exists","status":409,"errors":{"email":"taken"}}`)
	if got := rec.Header().Get("Content-Type"); got != problem.ContentType {
		t.Errorf("Content-Type = %q, want %q", got, problem.ContentType)
	}
}

func TestAbort(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	reached := false
	r := gin.New()
	r.Use(func(c *gin.Context) { ginkit.Abort(c, http.StatusUnauthorized, "unauthorized") })
	r.GET("/x", func(c *gin.Context) { reached = true })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", http.NoBody))

	assertResponse(t, rec, 401, `{"data":null,"message":"unauthorized","status":401}`)
	if reached {
		t.Error("handler ran after Abort")
	}
}

func TestValidation_oversizedBodyIs413(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ginkit.MaxBodySize(8))
	r.POST("/x", func(c *gin.Context) {
		var in struct {
			Name string `json:"name" binding:"required"`
		}
		if err := c.ShouldBindJSON(&in); err != nil {
			ginkit.Validation(c, err)
		}
	})
	req := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, "/x", strings.NewReader(`{"name":"much longer than eight bytes"}`),
	)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assertResponse(t, rec, http.StatusRequestEntityTooLarge,
		`{"data":null,"message":"request body too large","status":413}`)
}

func TestValidationStatus_custom(t *testing.T) {
	t.Parallel()
	rec := serve(t, func(c *gin.Context) { ginkit.ValidationStatus(c, errors.New("bad"), 422) })
	assertResponse(t, rec, 422,
		`{"data":null,"errors":{"_":"bad"},"message":"validation failed","status":422}`)
}

func TestProblem_zeroStatusIs500(t *testing.T) {
	t.Parallel()
	rec := serve(t, func(c *gin.Context) { ginkit.Problem(c, problem.Problem{Title: "x"}) })
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"status":500`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}
