package ginkit

import (
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/problem"
)

// msgBodyTooLarge is the detail of the 413 problem for an oversized body.
const msgBodyTooLarge = "request body too large"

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
// pointer is a JSON Pointer such as "/first_name" or "/items/0/name".
func ValidationProblemList(err error, status int) problem.Problem {
	if IsBodyTooLarge(err) {
		return problem.FromStatus(http.StatusRequestEntityTooLarge, msgBodyTooLarge)
	}

	fields := FormatValidationErrors(err)
	list := make([]problem.FieldError, 0, len(fields))
	for name, msg := range fields {
		list = append(list, problem.FieldError{Pointer: jsonPointer(name), Title: msg})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Pointer < list[j].Pointer })

	return problem.FromStatus(status, MsgValidationFailed).WithFieldErrors(list)
}

// jsonPointer converts a field path such as "items[0].name" into the JSON
// Pointer "/items/0/name".
func jsonPointer(path string) string {
	path = strings.NewReplacer("].", "/", "[", "/", "]", "", ".", "/").Replace(path)

	return "/" + path
}
