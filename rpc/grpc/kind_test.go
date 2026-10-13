package grpckit_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ralvarezdev/corekit"

	"github.com/ralvarezdev/grpckit"
)

func TestKindCode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind corekit.Kind
		code codes.Code
	}{
		{corekit.KindNotFound, codes.NotFound},
		{corekit.KindInvalid, codes.InvalidArgument},
		{corekit.KindConflict, codes.AlreadyExists},
		{corekit.KindForbidden, codes.PermissionDenied},
		{corekit.KindUnauthenticated, codes.Unauthenticated},
		{corekit.KindUnavailable, codes.Unavailable},
		{corekit.KindPrecondition, codes.FailedPrecondition},
		{corekit.KindUnknown, codes.Internal},
	}
	for _, tc := range cases {
		if got := grpckit.KindCode(tc.kind); got != tc.code {
			t.Errorf("KindCode(%v) = %v, want %v", tc.kind, got, tc.code)
		}
	}
}

func TestKindStatusError(t *testing.T) {
	t.Parallel()

	if err := grpckit.KindStatusError(errors.New("plain")); err != nil {
		t.Errorf("plain error = %v, want nil", err)
	}
	if err := grpckit.KindStatusError(corekit.New(corekit.KindUnknown, errors.New("x"))); err != nil {
		t.Errorf("KindUnknown = %v, want nil", err)
	}

	st, _ := status.FromError(grpckit.KindStatusError(corekit.New(corekit.KindNotFound, errors.New("no row"))))
	if st.Code() != codes.NotFound || st.Message() != "not found" {
		t.Errorf("not found = %v %q, want NotFound/not found", st.Code(), st.Message())
	}
}

func TestKindStatusErrorValidation(t *testing.T) {
	t.Parallel()

	err := corekit.Invalid([]corekit.Issue{
		{Pointer: "/amount", Code: "required", Message: "amount is required", Severity: corekit.SeverityError},
		{Pointer: "/note", Code: "too_long", Message: "note is too long", Severity: corekit.SeverityWarning},
	})
	st, _ := status.FromError(grpckit.KindStatusError(err))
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

	mapper := grpckit.KindErrorMapper(slog.New(slog.DiscardHandler))
	if got := mapper(context.Background(), corekit.ErrUnavailable); status.Code(got) != codes.Unavailable {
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
