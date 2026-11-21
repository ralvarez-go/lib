package gin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"

	libgin "go.ralva.dev/lib/http/gin"
)

func ExampleAbort() {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/loans/1", func(c *gin.Context) {
		libgin.Abort(c, http.StatusConflict, "already exists")
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/loans/1", http.NoBody))

	fmt.Println(w.Code)
	// Output: 409
}
