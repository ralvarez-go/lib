package corekit

import (
	"errors"
	"strings"
)

// Error is a classified failure. Issues carries the findings of a
// [KindInvalid] error; Err is the cause, kept for the log and for
// errors.Is/errors.As.
type Error struct {
	Err    error
	Issues []Issue
	Kind   Kind
}

// The sentinels a transport checks with errors.Is.
var (
	// ErrNotFound is a missing record.
	ErrNotFound = &Error{Kind: KindNotFound}
	// ErrInvalid is a broken domain rule or an unusable reference.
	ErrInvalid = &Error{Kind: KindInvalid}
	// ErrConflict is a duplicate name, alias or unique constraint.
	ErrConflict = &Error{Kind: KindConflict}
	// ErrForbidden is an attempt to change a read-only record.
	ErrForbidden = &Error{Kind: KindForbidden}
	// ErrUnauthenticated is a rejected token.
	ErrUnauthenticated = &Error{Kind: KindUnauthenticated}
	// ErrUnavailable is a failure to reach a dependency.
	ErrUnavailable = &Error{Kind: KindUnavailable}
	// ErrPrecondition is a write refused because the resource changed since it
	// was read.
	ErrPrecondition = &Error{Kind: KindPrecondition}
)

// Error lists the error-severity issues of a validation failure, else the
// cause, else the kind's default message.
func (e *Error) Error() string {
	if len(e.Issues) > 0 {
		var msg strings.Builder
		msg.WriteString(e.Kind.DefaultMessage())
		for _, i := range e.Issues {
			if i.Severity == SeverityError {
				msg.WriteString("; " + i.Pointer + " " + i.Code + ": " + i.Message)
			}
		}

		return msg.String()
	}
	if e.Err != nil {
		return e.Err.Error()
	}

	return e.Kind.DefaultMessage()
}

// Unwrap exposes the cause, so errors.Is keeps finding the domain sentinel.
func (e *Error) Unwrap() error { return e.Err }

// Is matches a sentinel of the same Kind, so errors.Is(err, ErrNotFound) works
// whatever cause the error carries.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)

	return ok && t.Kind == e.Kind
}

// New returns a typed error of kind k carrying cause err, or nil when err is
// nil.
func New(k Kind, err error) error {
	if err == nil {
		return nil
	}

	return &Error{Kind: k, Err: err}
}

// Invalid returns a [KindInvalid] error carrying issues, or nil when none of
// them is an error-severity finding.
func Invalid(issues []Issue) error {
	if !HasErrors(issues) {
		return nil
	}

	return &Error{Kind: KindInvalid, Issues: issues}
}

// KindOf returns the Kind err carries through [errors.As], and whether err is a
// typed [Error] at all.
func KindOf(err error) (Kind, bool) {
	typed, ok := errors.AsType[*Error](err)
	if !ok {
		return KindUnknown, false
	}

	return typed.Kind, true
}

// IssuesOf returns the validation issues the typed error carries, or nil.
func IssuesOf(err error) []Issue {
	typed, ok := errors.AsType[*Error](err)
	if !ok {
		return nil
	}

	return typed.Issues
}
