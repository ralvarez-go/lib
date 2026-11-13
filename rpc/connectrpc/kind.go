package connectrpc

import (
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"go.ralva.dev/lib/errkind"
)

// KindCode returns the Connect code a corekit Kind maps to: the table every
// Connect transport would otherwise duplicate. [errkind.KindUnknown] maps to
// CodeInternal.
func KindCode(k errkind.Kind) connect.Code {
	switch k { //nolint:exhaustive // the default arm covers KindUnknown
	case errkind.KindNotFound:
		return connect.CodeNotFound
	case errkind.KindInvalid:
		return connect.CodeInvalidArgument
	case errkind.KindConflict:
		return connect.CodeAlreadyExists
	case errkind.KindForbidden:
		return connect.CodePermissionDenied
	case errkind.KindUnauthenticated:
		return connect.CodeUnauthenticated
	case errkind.KindUnavailable:
		return connect.CodeUnavailable
	case errkind.KindPrecondition:
		return connect.CodeFailedPrecondition
	default:
		return connect.CodeInternal
	}
}

// KindConnectError maps a corekit typed error to the *connect.Error a client
// sees: [KindCode]'s code, the Kind's default message and, when present, a
// google.rpc.ErrorInfo detail (Reason is the Kind's name) and a
// google.rpc.BadRequest detail carrying the error-severity field violations.
// It returns nil when err is not a *errkind.Error or carries
// [errkind.KindUnknown], so a mapper can log and answer CodeInternal itself and
// never leak internals.
func KindConnectError(err error) *connect.Error {
	typed, ok := errors.AsType[*errkind.Error](err)
	if !ok || typed.Kind == errkind.KindUnknown {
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
func kindReason(k errkind.Kind) string {
	switch k { //nolint:exhaustive // the default arm covers KindUnknown
	case errkind.KindNotFound:
		return "not_found"
	case errkind.KindInvalid:
		return "invalid"
	case errkind.KindConflict:
		return "conflict"
	case errkind.KindForbidden:
		return "forbidden"
	case errkind.KindUnauthenticated:
		return "unauthenticated"
	case errkind.KindUnavailable:
		return "unavailable"
	case errkind.KindPrecondition:
		return "precondition_failed"
	default:
		return "internal"
	}
}

// fieldViolations maps the error-severity issues to BadRequest field
// violations, dropping warnings, which do not invalidate the request.
func fieldViolations(issues []errkind.Issue) []*errdetails.BadRequest_FieldViolation {
	fields := make([]*errdetails.BadRequest_FieldViolation, 0, len(issues))
	for _, issue := range issues {
		if issue.Severity != errkind.SeverityError {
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
