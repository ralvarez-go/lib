package webpush

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// PermanentReporter is the classification surface a send failure offers:
// IsPermanent reports whether a retry cannot help. It matches email.Classified
// from the email kit, so one assertion classifies a failure from either
// library:
//
//	if p, ok := err.(webpush.PermanentReporter); ok && p.IsPermanent() { ... }
type PermanentReporter interface {
	IsPermanent() bool
}

// SendError is the error a Sender returns when a notification was not
// delivered. It lives in the root package so callers need one check,
// regardless of the adapter:
//
//	var se *webpush.SendError
//	if errors.As(err, &se) && se.Temporary() {
//		// retry after se.RetryAfter
//	}
//
// It unwraps to the cause, so errors.Is(err, ErrSubscriptionGone) and the
// other sentinels keep working.
type SendError struct {
	// Err is the cause: a sentinel from this package, a network error, or a
	// description of the push service's answer.
	Err error
	// RetryAfter is how long the push service asked the caller to wait, from
	// the Retry-After header of a 429 or 503 (RFC 8030 section 5.2), clamped
	// to vapid.Config.MaxRetryAfter. Zero when absent or not applicable.
	RetryAfter time.Duration
	// StatusCode is the push service's HTTP status, or zero when the failure
	// happened before an answer (validation, network).
	StatusCode int
}

// Error implements the error interface.
func (e *SendError) Error() string {
	return fmt.Sprintf("webpush: send failed: %v", e.Err)
}

// Unwrap returns the cause for errors.Is and errors.As.
func (e *SendError) Unwrap() error {
	return e.Err
}

// Permanent reports whether retrying the same send can never succeed: the
// subscription is gone, the request or payload is invalid, the VAPID
// credentials were refused, or the endpoint is not one we may contact. The
// caller should drop the notification (and, for ErrSubscriptionGone, the
// subscription).
func (e *SendError) Permanent() bool {
	for _, target := range permanentCauses {
		if errors.Is(e.Err, target) {
			return true
		}
	}

	switch {
	case e.StatusCode == 0:
		return false
	case e.StatusCode == http.StatusRequestTimeout,
		e.StatusCode == http.StatusTooEarly,
		e.StatusCode == http.StatusTooManyRequests,
		e.StatusCode >= http.StatusInternalServerError:
		return false
	default:
		// 400, 401, 403, 413, 404/410 and every other 4xx, plus an unfollowed 3xx.
		return true
	}
}

// IsPermanent is Permanent under the name PermanentReporter shares with
// email.Classified, so one interface check classifies a failure from either
// library.
func (e *SendError) IsPermanent() bool {
	return e.Permanent()
}

// Temporary reports whether the send may succeed if retried later: network
// errors, 429 and 5xx. Honor RetryAfter when it is set. It is always the
// opposite of Permanent.
func (e *SendError) Temporary() bool {
	return !e.Permanent()
}

// permanentCauses are the sentinel errors that can never resolve by retrying.
//
//nolint:gochecknoglobals // immutable lookup list of sentinels
var permanentCauses = []error{
	ErrSubscriptionGone,
	ErrNoEndpoint,
	ErrNoKeys,
	ErrInvalidKeys,
	ErrInvalidEndpoint,
	ErrEndpointForbidden,
	ErrEndpointNotAllowed,
	ErrPayloadTooLarge,
}
