package client

import (
	"errors"
	"net/http"

	"github.com/ralvarezdev/corekit"
)

// MapStatus returns the corekit Kind an HTTP status maps to, and whether it is
// a classified failure. A 2xx or an unmapped status is
// ([corekit.KindUnknown], false), so a caller keeps it as an unexpected
// failure. 412 is [corekit.KindPrecondition], the failed write precondition of
// a lost optimistic-concurrency race, distinct from a 409 duplicate.
func MapStatus(status int) (corekit.Kind, bool) {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return corekit.KindInvalid, true
	case http.StatusUnauthorized:
		return corekit.KindUnauthenticated, true
	case http.StatusForbidden:
		return corekit.KindForbidden, true
	case http.StatusNotFound:
		return corekit.KindNotFound, true
	case http.StatusConflict:
		return corekit.KindConflict, true
	case http.StatusPreconditionFailed:
		return corekit.KindPrecondition, true
	case http.StatusServiceUnavailable:
		return corekit.KindUnavailable, true
	default:
		return corekit.KindUnknown, false
	}
}

// AsKind returns the corekit Kind err carries: an [*APIError] by its status, or
// an already-typed [*corekit.Error] by its own kind. It reports false when
// neither classifies err, so the caller can keep the original failure.
func AsKind(err error) (corekit.Kind, bool) {
	if kind, ok := corekit.KindOf(err); ok && kind != corekit.KindUnknown {
		return kind, true
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		return corekit.KindUnknown, false
	}

	return MapStatus(apiErr.Status)
}
