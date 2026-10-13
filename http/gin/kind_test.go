package ginkit_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/corekit"
	"github.com/ralvarezdev/restkit/problem"

	"github.com/ralvarezdev/ginkit"
)

func TestAbortKind(t *testing.T) {
	t.Parallel()

	cases := []struct {
		err    error
		name   string
		status int
	}{
		{corekit.New(corekit.KindNotFound, errors.New("no row")), "not found", http.StatusNotFound},
		{corekit.ErrConflict, "conflict", http.StatusConflict},
		{corekit.ErrForbidden, "forbidden", http.StatusForbidden},
		{corekit.ErrUnauthenticated, "unauthenticated", http.StatusUnauthorized},
		{corekit.ErrUnavailable, "unavailable", http.StatusServiceUnavailable},
		{errors.New("boom"), "plain error", http.StatusInternalServerError},
		{corekit.New(corekit.KindUnknown, errors.New("boom")), "unknown kind", http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := serve(t, func(c *gin.Context) { ginkit.AbortKind(c, tc.err) })
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
		})
	}
}

func TestAbortKindValidation(t *testing.T) {
	t.Parallel()

	err := corekit.Invalid([]corekit.Issue{
		{Pointer: "/amount", Code: "required", Message: "amount is required", Severity: corekit.SeverityError},
		{Pointer: "/note", Code: "too_long", Message: "note is too long", Severity: corekit.SeverityWarning},
	})
	rec := serve(t, func(c *gin.Context) { ginkit.AbortKind(c, err) })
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
