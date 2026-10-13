package grpckit

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ralvarezdev/corekit"
)

// KindCode returns the gRPC code a corekit Kind maps to: the table every gRPC
// transport would otherwise duplicate. [corekit.KindUnknown] maps to Internal.
func KindCode(k corekit.Kind) codes.Code {
	switch k { //nolint:exhaustive // the default arm covers KindUnknown
	case corekit.KindNotFound:
		return codes.NotFound
	case corekit.KindInvalid:
		return codes.InvalidArgument
	case corekit.KindConflict:
		return codes.AlreadyExists
	case corekit.KindForbidden:
		return codes.PermissionDenied
	case corekit.KindUnauthenticated:
		return codes.Unauthenticated
	case corekit.KindUnavailable:
		return codes.Unavailable
	case corekit.KindPrecondition:
		return codes.FailedPrecondition
	default:
		return codes.Internal
	}
}

// KindStatusError maps a corekit typed error to the gRPC status the client
// sees: [KindCode]'s code and the Kind's default message, with the error-level
// Issues as a BadRequest field-violation detail for a validation failure. It
// returns nil when err is not a *corekit.Error or carries
// [corekit.KindUnknown], so a mapper can log and answer codes.Internal itself
// and never leak internals.
func KindStatusError(err error) error {
	typed, ok := errors.AsType[*corekit.Error](err)
	if !ok || typed.Kind == corekit.KindUnknown {
		return nil
	}
	code := KindCode(typed.Kind)
	message := typed.Kind.DefaultMessage()
	fields := fieldViolations(typed.Issues)
	if len(fields) == 0 {
		return status.Error(code, message) //nolint:wrapcheck // a gRPC status must reach the client as is
	}
	st, detailErr := status.New(code, message).WithDetails(&errdetails.BadRequest{FieldViolations: fields})
	if detailErr != nil {
		return status.Error(code, message) //nolint:wrapcheck // a gRPC status must reach the client as is
	}

	return st.Err() //nolint:wrapcheck // a gRPC status must reach the client as is
}

// KindErrorMapper returns an [ErrorMapper] that renders a corekit typed error
// through [KindStatusError], passes an error that already carries a gRPC
// status through unchanged, and logs then answers codes.Internal with
// [InternalMessage] otherwise. A nil logger uses slog.Default(). Pass it as a
// ServerConfig's ErrorMapper.
func KindErrorMapper(logger *slog.Logger) ErrorMapper {
	logger = orDefault(logger)

	return func(ctx context.Context, err error) error {
		if err == nil {
			return nil
		}
		if mapped := KindStatusError(err); mapped != nil {
			return mapped
		}
		if _, ok := status.FromError(err); ok {
			return err
		}
		logger.ErrorContext(ctx, "grpc handler error", "err", err)

		return status.Error(codes.Internal, InternalMessage)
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
