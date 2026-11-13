package gin_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/errkind"
	"go.ralva.dev/lib/http/rest/problem"

	ginlib "go.ralva.dev/lib/http/gin"
)

func TestAbortKind(t *testing.T) {
	t.Parallel()

	cases := []struct {
		err    error
		name   string
		status int
	}{
		{errkind.New(errkind.KindNotFound, errors.New("no row")), "not found", http.StatusNotFound},
		{errkind.ErrConflict, "conflict", http.StatusConflict},
		{errkind.ErrForbidden, "forbidden", http.StatusForbidden},
		{errkind.ErrUnauthenticated, "unauthenticated", http.StatusUnauthorized},
		{errkind.ErrUnavailable, "unavailable", http.StatusServiceUnavailable},
		{errors.New("boom"), "plain error", http.StatusInternalServerError},
		{errkind.New(errkind.KindUnknown, errors.New("boom")), "unknown kind", http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := serve(t, func(c *gin.Context) { ginlib.AbortKind(c, tc.err) })
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
		})
	}
}

func TestAbortKindValidation(t *testing.T) {
	t.Parallel()

	err := errkind.Invalid([]errkind.Issue{
		{Pointer: "/amount", Code: "required", Message: "amount is required", Severity: errkind.SeverityError},
		{Pointer: "/note", Code: "too_long", Message: "note is too long", Severity: errkind.SeverityWarning},
	})
	rec := serve(t, func(c *gin.Context) { ginlib.AbortKind(c, err) })
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var p problem.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	fields := p.FieldErrors()
	if len(fields) != 1 || fields[0].Pointer != "/amount" || fields[0].Title != "required" {
		t.Fatalf("FieldErrors = %+v, want one error entry on /amount", fields)
	}
}
