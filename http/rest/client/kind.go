package client

import (
	"errors"
	"net/http"

	"go.ralva.dev/lib/errkind"
)

// MapStatus returns the errkind Kind an HTTP status maps to, and whether it is
// a classified failure. A 2xx or an unmapped status is
// ([errkind.KindUnknown], false), so a caller keeps it as an unexpected
// failure. 412 is [errkind.KindPrecondition], the failed write precondition of
// a lost optimistic-concurrency race, distinct from a 409 duplicate.
func MapStatus(status int) (errkind.Kind, bool) {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return errkind.KindInvalid, true
	case http.StatusUnauthorized:
		return errkind.KindUnauthenticated, true
	case http.StatusForbidden:
		return errkind.KindForbidden, true
	case http.StatusNotFound:
		return errkind.KindNotFound, true
	case http.StatusConflict:
		return errkind.KindConflict, true
	case http.StatusPreconditionFailed:
		return errkind.KindPrecondition, true
	case http.StatusServiceUnavailable:
		return errkind.KindUnavailable, true
	default:
		return errkind.KindUnknown, false
	}
}

// AsKind returns the errkind Kind err carries: an [*APIError] by its status, or
// an already-typed [*errkind.Error] by its own kind. It reports false when
// neither classifies err, so the caller can keep the original failure.
func AsKind(err error) (errkind.Kind, bool) {
	if kind, ok := errkind.KindOf(err); ok && kind != errkind.KindUnknown {
		return kind, true
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		return errkind.KindUnknown, false
	}

	return MapStatus(apiErr.Status)
}
