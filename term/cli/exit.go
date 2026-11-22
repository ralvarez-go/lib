package cli

import (
	"errors"
	"fmt"

	"go.ralva.dev/lib/errkind"
	"go.ralva.dev/lib/lifecycle"
)

// Process exit codes. They follow the common CLI convention and give a script
// one stable way to branch on the failure class without parsing the message.
const (
	// ExitOK is success.
	ExitOK = 0
	// ExitError is an unexpected failure.
	ExitError = 1
	// ExitUsage is a bad flag or argument.
	ExitUsage = 2
	// ExitInvalid is data or a value that fails validation.
	ExitInvalid = 3
	// ExitNotFound is a missing root, record or file.
	ExitNotFound = 4
	// ExitConflict is an invalid transition, a duplicate, or a failed
	// precondition.
	ExitConflict = 5
	// ExitUnavailable is a dependency that could not answer, or a lock that is
	// held.
	ExitUnavailable = 6
	// ExitInterrupt is a clean shutdown after SIGINT or SIGTERM (128 + 2, the
	// shell's own convention).
	ExitInterrupt = 130
)

// UsageError marks a RunE error as a usage problem (a bad flag or argument
// value) rather than a runtime failure, so [ExitCode] returns [ExitUsage].
type UsageError struct {
	err error
}

// NewUsageError builds a [UsageError] from a format string, the same way
// fmt.Errorf does.
func NewUsageError(format string, args ...any) error {
	return &UsageError{err: fmt.Errorf(format, args...)}
}

// Error returns the wrapped message.
func (e *UsageError) Error() string { return e.err.Error() }

// Unwrap exposes the cause.
func (e *UsageError) Unwrap() error { return e.err }

// ErrInterrupted is returned by a long-running command (serve) after a clean
// shutdown triggered by a caught interrupt or terminate signal, so [Run] exits
// with [ExitInterrupt] instead of treating the shutdown as a failure. It is
// [lifecycle.ErrInterrupted], so the cause of a context from [WithSignals] or
// [lifecycle.NotifyContext] and an error that wraps either match both.
var ErrInterrupted = lifecycle.ErrInterrupted

// ExitCoder is an error that names its own exit code. [ExitCodeWith] prefers
// it over the kind table, so a command can map a failure the vocabulary does
// not cover (a commit that could not be made, a lock that is held) without
// reimplementing the table.
type ExitCoder interface {
	error
	// ExitCode is the process exit code for this failure.
	ExitCode() int
}

// ExitCodes is the table [ExitCodeWith] maps to. Every field is an exit code;
// [DefaultExitCodes] is the house table.
type ExitCodes struct {
	OK          int
	Error       int
	Usage       int
	Invalid     int
	NotFound    int
	Conflict    int
	Unavailable int
	Interrupt   int
}

// DefaultExitCodes returns the house table: the Exit* constants. A binary whose
// scripts already depend on another table passes its own.
func DefaultExitCodes() ExitCodes {
	return ExitCodes{
		OK:          ExitOK,
		Error:       ExitError,
		Usage:       ExitUsage,
		Invalid:     ExitInvalid,
		NotFound:    ExitNotFound,
		Conflict:    ExitConflict,
		Unavailable: ExitUnavailable,
		Interrupt:   ExitInterrupt,
	}
}

// ExitCode maps err to an exit code with the house table.
func ExitCode(err error) int {
	return ExitCodeWith(err, DefaultExitCodes())
}

// ExitCodeWith maps err to the matching code in codes:
//
//   - nil is OK;
//   - [ErrInterrupted] is Interrupt;
//   - a [UsageError] is Usage;
//   - an [ExitCoder] is its own ExitCode;
//   - an [errkind.Error] is Invalid, NotFound, Conflict (conflict or failed
//     precondition) or Unavailable (unavailable, unauthenticated or forbidden);
//   - anything else is Error.
func ExitCodeWith(err error, codes ExitCodes) int {
	if err == nil {
		return codes.OK
	}
	if errors.Is(err, ErrInterrupted) {
		return codes.Interrupt
	}
	if _, ok := errors.AsType[*UsageError](err); ok {
		return codes.Usage
	}
	if coder, ok := errors.AsType[ExitCoder](err); ok {
		return coder.ExitCode()
	}
	kind, ok := errkind.KindOf(err)
	if !ok {
		return codes.Error
	}
	switch kind {
	case errkind.KindInvalid:
		return codes.Invalid
	case errkind.KindNotFound:
		return codes.NotFound
	case errkind.KindConflict, errkind.KindPrecondition:
		return codes.Conflict
	case errkind.KindUnavailable, errkind.KindUnauthenticated, errkind.KindForbidden:
		return codes.Unavailable
	default:
		return codes.Error
	}
}
