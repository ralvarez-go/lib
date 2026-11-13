package grpc_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.ralva.dev/lib/errkind"

	grpclib "go.ralva.dev/lib/rpc/grpc"
)

func TestKindCode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind errkind.Kind
		code codes.Code
	}{
		{errkind.KindNotFound, codes.NotFound},
		{errkind.KindInvalid, codes.InvalidArgument},
		{errkind.KindConflict, codes.AlreadyExists},
		{errkind.KindForbidden, codes.PermissionDenied},
		{errkind.KindUnauthenticated, codes.Unauthenticated},
		{errkind.KindUnavailable, codes.Unavailable},
		{errkind.KindPrecondition, codes.FailedPrecondition},
		{errkind.KindUnknown, codes.Internal},
	}
	for _, tc := range cases {
		if got := grpclib.KindCode(tc.kind); got != tc.code {
			t.Errorf("KindCode(%v) = %v, want %v", tc.kind, got, tc.code)
		}
	}
}

func TestKindStatusError(t *testing.T) {
	t.Parallel()

	if err := grpclib.KindStatusError(errors.New("plain")); err != nil {
		t.Errorf("plain error = %v, want nil", err)
	}
	if err := grpclib.KindStatusError(errkind.New(errkind.KindUnknown, errors.New("x"))); err != nil {
		t.Errorf("KindUnknown = %v, want nil", err)
	}

	st, _ := status.FromError(grpclib.KindStatusError(errkind.New(errkind.KindNotFound, errors.New("no row"))))
	if st.Code() != codes.NotFound || st.Message() != "not found" {
		t.Errorf("not found = %v %q, want NotFound/not found", st.Code(), st.Message())
	}
}

func TestKindStatusErrorValidation(t *testing.T) {
	t.Parallel()

	err := errkind.Invalid([]errkind.Issue{
		{Pointer: "/amount", Code: "required", Message: "amount is required", Severity: errkind.SeverityError},
		{Pointer: "/note", Code: "too_long", Message: "note is too long", Severity: errkind.SeverityWarning},
	})
	st, _ := status.FromError(grpclib.KindStatusError(err))
	if st.Code() != codes.InvalidArgument {
		t.Fatalf("code = %v, want InvalidArgument", st.Code())
	}
	var bad *errdetails.BadRequest
	for _, d := range st.Details() {
		if b, ok := d.(*errdetails.BadRequest); ok {
			bad = b
		}
	}
	if bad == nil || len(bad.GetFieldViolations()) != 1 {
		t.Fatalf("details = %+v, want one field violation", st.Details())
	}
	if fv := bad.GetFieldViolations()[0]; fv.GetField() != "/amount" || fv.GetReason() != "required" {
		t.Errorf("violation = %+v, want /amount required", fv)
	}
}

func TestKindErrorMapper(t *testing.T) {
	t.Parallel()

	mapper := grpclib.KindErrorMapper(slog.New(slog.DiscardHandler))
	if got := mapper(context.Background(), errkind.ErrUnavailable); status.Code(got) != codes.Unavailable {
		t.Errorf("corekit error = %v, want Unavailable", got)
	}
	canceled := status.Error(codes.Canceled, "request canceled")
	if got := mapper(context.Background(), canceled); status.Code(got) != codes.Canceled {
		t.Errorf("existing status = %v, want Canceled (passthrough)", got)
	}
	if got := mapper(context.Background(), errors.New("boom")); status.Code(got) != codes.Internal {
		t.Errorf("plain error = %v, want Internal", got)
	}
}
