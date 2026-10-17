package connectrpckit

import (
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/ralvarezdev/corekit"
)

// KindCode returns the Connect code a corekit Kind maps to: the table every
// Connect transport would otherwise duplicate. [corekit.KindUnknown] maps to
// CodeInternal.
func KindCode(k corekit.Kind) connect.Code {
	switch k { //nolint:exhaustive // the default arm covers KindUnknown
	case corekit.KindNotFound:
		return connect.CodeNotFound
	case corekit.KindInvalid:
		return connect.CodeInvalidArgument
	case corekit.KindConflict:
		return connect.CodeAlreadyExists
	case corekit.KindForbidden:
		return connect.CodePermissionDenied
	case corekit.KindUnauthenticated:
		return connect.CodeUnauthenticated
	case corekit.KindUnavailable:
		return connect.CodeUnavailable
	case corekit.KindPrecondition:
		return connect.CodeFailedPrecondition
	default:
		return connect.CodeInternal
	}
}

// KindConnectError maps a corekit typed error to the *connect.Error a client
// sees: [KindCode]'s code, the Kind's default message and, when present, a
// google.rpc.ErrorInfo detail (Reason is the Kind's name) and a
// google.rpc.BadRequest detail carrying the error-severity field violations.
// It returns nil when err is not a *corekit.Error or carries
// [corekit.KindUnknown], so a mapper can log and answer CodeInternal itself and
// never leak internals.
func KindConnectError(err error) *connect.Error {
	typed, ok := errors.AsType[*corekit.Error](err)
	if !ok || typed.Kind == corekit.KindUnknown {
		return nil
	}

	cerr := connect.NewError(KindCode(typed.Kind), errors.New(typed.Kind.DefaultMessage()))
	if info, detailErr := connect.NewErrorDetail(
		&errdetails.ErrorInfo{Reason: kindReason(typed.Kind)},
	); detailErr == nil {
		cerr.AddDetail(info)
	}
	if fields := fieldViolations(typed.Issues); len(fields) > 0 {
		if bad, detailErr := connect.NewErrorDetail(&errdetails.BadRequest{FieldViolations: fields}); detailErr == nil {
			cerr.AddDetail(bad)
		}
	}

	return cerr
}

// kindReason returns the stable ErrorInfo reason for a corekit Kind.
func kindReason(k corekit.Kind) string {
	switch k { //nolint:exhaustive // the default arm covers KindUnknown
	case corekit.KindNotFound:
		return "not_found"
	case corekit.KindInvalid:
		return "invalid"
	case corekit.KindConflict:
		return "conflict"
	case corekit.KindForbidden:
		return "forbidden"
	case corekit.KindUnauthenticated:
		return "unauthenticated"
	case corekit.KindUnavailable:
		return "unavailable"
	case corekit.KindPrecondition:
		return "precondition_failed"
	default:
		return "internal"
	}
}

// fieldViolations maps the error-severity issues to BadRequest field
// violations, dropping warnings, which do not invalidate the request.
func fieldViolations(issues []corekit.Issue) []*errdetails.BadRequest_FieldViolation {
	fields := make([]*errdetails.BadRequest_FieldViolation, 0, len(issues))
	for _, issue := range issues {
		if issue.Severity != corekit.SeverityError {
			continue
		}
		fields = append(fields, &errdetails.BadRequest_FieldViolation{
			Field:       issue.Pointer,
			Reason:      issue.Code,
			Description: issue.Message,
		})
	}

	return fields
}
