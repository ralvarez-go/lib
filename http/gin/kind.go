package gin

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/errkind"
	"go.ralva.dev/lib/http/rest/problem"
)

// AbortKind aborts the request with the problem a typed [errkind.Error] maps
// to: Kind.HTTPStatus for the status and Kind.DefaultMessage for the detail,
// with the error's error-severity Issues as "errors" field entries. It is the
// REST transport's single mapping of the errkind vocabulary, so a handler
// classifies a failure once and every transport renders it.
//
// An error that is not a errkind.Error, or one of [errkind.KindUnknown], is
// treated as internal: it is recorded through [gin.Context.Error] for the log
// (or the debug renderer) and answered as a bare 500, so internals never reach
// the client. AbortProblem stamps the instance and correlation id.
func AbortKind(c *gin.Context, err error) {
	typed, ok := errors.AsType[*errkind.Error](err)
	if !ok || typed.Kind == errkind.KindUnknown {
		if err != nil {
			_ = c.Error(err)
		}
		AbortProblem(c, problem.FromStatus(http.StatusInternalServerError, ""))

		return
	}
	p := problem.FromStatus(typed.Kind.HTTPStatus(), typed.Kind.DefaultMessage())
	if fields := kindFieldErrors(typed.Issues); len(fields) > 0 {
		p = p.WithFieldErrors(fields)
	}
	AbortProblem(c, p)
}

// kindFieldErrors maps the error-severity issues to problem field entries,
// dropping warnings, which do not invalidate the request.
func kindFieldErrors(issues []errkind.Issue) []problem.FieldError {
	fields := make([]problem.FieldError, 0, len(issues))
	for _, issue := range issues {
		if issue.Severity != errkind.SeverityError {
			continue
		}
		fields = append(fields, problem.FieldError{
			Pointer: issue.Pointer,
			Title:   issue.Code,
			Detail:  issue.Message,
		})
	}

	return fields
}
