package ginkit

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/problem"
)

// msgBodyTooLarge is the detail of the 413 problem for an oversized body.
const msgBodyTooLarge = "request body too large"

var pointerEscaper = strings.NewReplacer("~", "~0", "/", "~1")

// AbortProblem aborts the request with p as an RFC 9457 problem. Unlike
// Problem it stamps Instance with the request path and adds the correlation id
// from RequestID, unless p already carries them, so it suits middleware and
// handlers that want fully traceable errors. A zero Status becomes 500.
func AbortProblem(c *gin.Context, p problem.Problem) {
	if p.Status == 0 {
		p.Status = http.StatusInternalServerError
	}
	if p.Instance == "" {
		p.Instance = c.Request.URL.Path
	}
	if p.CorrelationID() == "" {
		p = p.WithCorrelationID(CorrelationID(c))
	}
	c.Abort()
	c.Render(p.Status, problemRender{p: p})
}

// ValidationProblem builds the problem for a failed request bind. status is
// the validation status to use, 400 or 422 according to the API's convention.
// The per-field messages from FormatValidationErrors go in the "errors"
// extension as a field map. A body that exceeded MaxBodySize is a 413 instead.
func ValidationProblem(err error, status int) problem.Problem {
	if IsBodyTooLarge(err) {
		return problem.FromStatus(http.StatusRequestEntityTooLarge, msgBodyTooLarge)
	}

	return problem.FromStatus(status, MsgValidationFailed).
		WithErrors(FormatValidationErrors(err))
}

// ValidationProblemList is ValidationProblem with the "errors" extension in
// list form: one {pointer, title} entry per field, sorted by pointer, where
// pointer is an RFC 6901 JSON Pointer such as "/first_name" or
// "/items/0/name". Each path segment has "~" escaped as "~0" and "/" as "~1",
// and map keys or json names containing dots are kept as single segments
// where the path allows it. At most MaxValidationErrors entries are listed.
func ValidationProblemList(err error, status int) problem.Problem {
	if IsBodyTooLarge(err) {
		return problem.FromStatus(http.StatusRequestEntityTooLarge, msgBodyTooLarge)
	}

	entries, ok := validationEntries(err)
	if !ok {
		entries = []validationEntry{{message: err.Error(), segments: []string{"_"}}}
	}
	list := make([]problem.FieldError, 0, len(entries))
	for _, e := range entries {
		list = append(list, problem.FieldError{Pointer: jsonPointer(e.segments), Title: e.message})
	}
	slices.SortFunc(list, func(a, b problem.FieldError) int { return cmp.Compare(a.Pointer, b.Pointer) })

	return problem.FromStatus(status, MsgValidationFailed).WithFieldErrors(list)
}

// jsonPointer builds an RFC 6901 JSON Pointer from unescaped segments.
func jsonPointer(segments []string) string {
	var b strings.Builder
	for _, seg := range segments {
		b.WriteByte('/')
		b.WriteString(pointerEscaper.Replace(seg))
	}

	return b.String()
}
