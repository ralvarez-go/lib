package testkit_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/ginkit"
	"github.com/ralvarezdev/ginkit/testkit"
)

type item struct {
	Name string `json:"name"`
}

func newRouter() *gin.Engine {
	testkit.Setup()
	r := gin.New()
	r.Use(ginkit.RequestID())
	r.POST("/items", func(c *gin.Context) {
		var in item
		if err := c.ShouldBindJSON(&in); err != nil {
			ginkit.AbortProblem(c, ginkit.ValidationProblem(err, http.StatusUnprocessableEntity))

			return
		}
		c.JSON(http.StatusCreated, in)
	})
	r.GET("/whoami", func(c *gin.Context) {
		c.String(http.StatusOK, c.GetHeader("Authorization")+"|"+c.GetHeader("X-Trace"))
	})

	return r
}

func TestNewRequest_encodesTheBodyAsJSON(t *testing.T) {
	t.Parallel()

	req, _ := testkit.NewRequest(t, http.MethodPost, "/items", item{Name: "a"})
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}

	rec := testkit.Serve(newRouter(), req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	if got := testkit.DecodeJSON[item](t, rec); got.Name != "a" {
		t.Fatalf("decoded = %+v", got)
	}
}

func TestNewRequest_nilBodySetsNoContentType(t *testing.T) {
	t.Parallel()

	req, rec := testkit.NewRequest(t, http.MethodGet, "/whoami", nil)
	if req.Header.Get("Content-Type") != "" || rec == nil {
		t.Fatalf("Content-Type = %q, rec nil = %v", req.Header.Get("Content-Type"), rec == nil)
	}
}

func TestWithBearerAndWithHeaderChain(t *testing.T) {
	t.Parallel()

	req, _ := testkit.NewRequest(t, http.MethodGet, "/whoami", nil)
	req = testkit.WithHeader(testkit.WithBearer(req, "tok"), "X-Trace", "t1")

	if got := testkit.Serve(newRouter(), req).Body.String(); got != "Bearer tok|t1" {
		t.Fatalf("handler saw %q", got)
	}
}

func TestDecodeProblem(t *testing.T) {
	t.Parallel()

	req, _ := testkit.NewRequest(t, http.MethodPost, "/items", map[string]any{"name": 1})
	rec := testkit.Serve(newRouter(), req)

	// A number where the handler wants a string cannot bind, so it answers 422 as a problem.
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body %s", rec.Code, rec.Body.String())
	}
	p := testkit.DecodeProblem(t, rec)
	if p.Status != rec.Code {
		t.Fatalf("problem status %d != response status %d", p.Status, rec.Code)
	}
	if p.CorrelationID() == "" {
		t.Error("problem carries no correlation id, though RequestID is installed")
	}
}
