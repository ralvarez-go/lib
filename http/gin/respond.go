package ginkit

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit"
	"github.com/ralvarezdev/restkit/problem"
)

// MsgValidationFailed is the message of a 400 validation response.
const MsgValidationFailed = "validation failed"

// OK writes a 200 response carrying data.
func OK[T any](c *gin.Context, data T) {
	c.JSON(http.StatusOK, restkit.Response[T]{Status: http.StatusOK, Data: data})
}

// OKList writes a 200 response carrying data and list metadata.
func OKList[T any](c *gin.Context, data T, meta *restkit.Meta) {
	c.JSON(
		http.StatusOK,
		restkit.Response[T]{Status: http.StatusOK, Data: data, Meta: meta},
	)
}

// OKMessage writes a 200 response carrying data and a message.
func OKMessage[T any](c *gin.Context, data T, message string) {
	c.JSON(
		http.StatusOK,
		restkit.Response[T]{Status: http.StatusOK, Data: data, Message: message},
	)
}

// Err writes an error response with the given status and message. Statuses of
// 500 and above are logged with slog.Error, including the request id when the
// RequestID middleware is installed.
func Err(c *gin.Context, status int, message string) {
	if status >= http.StatusInternalServerError {
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error", message,
		}
		if id := CorrelationID(c); id != "" {
			attrs = append(attrs, "request_id", id)
		}
		slog.Error("request failed", attrs...)
	}
	c.JSON(status, errorBody(status, message))
}

// Validation writes a 400 response whose Errors map is built from err by
// FormatValidationErrors. A body that exceeded a MaxBodySize cap is a 413
// instead, with no Errors map: the request was refused before it could be
// validated.
func Validation(c *gin.Context, err error) {
	ValidationStatus(c, err, http.StatusBadRequest)
}

// ValidationStatus is Validation with the validation status chosen by the
// caller, e.g. 422 for APIs that use it. The 413 for an oversized body is
// unchanged.
func ValidationStatus(c *gin.Context, err error, status int) {
	if IsBodyTooLarge(err) {
		c.JSON(http.StatusRequestEntityTooLarge, errorBody(http.StatusRequestEntityTooLarge, msgBodyTooLarge))

		return
	}
	c.JSON(status, restkit.Response[any]{
		Status:  status,
		Message: MsgValidationFailed,
		Errors:  FormatValidationErrors(err),
	})
}

// Problem writes p as an RFC 9457 problem details body with the
// application/problem+json content type and status p.Status. A zero Status
// becomes 500, as in AbortProblem.
func Problem(c *gin.Context, p problem.Problem) {
	if p.Status == 0 {
		p.Status = http.StatusInternalServerError
	}
	c.Render(p.Status, problemRender{p: p})
}

// Abort aborts the request with the same body as Err. It is meant for
// middleware, and does not log.
func Abort(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, errorBody(status, message))
}

func errorBody(status int, message string) restkit.Response[any] {
	return restkit.Response[any]{Status: status, Message: message}
}
