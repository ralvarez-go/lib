package grpcretry_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ralvarezdev/resilience/retry"

	"github.com/ralvarezdev/grpckit/grpcretry"
)

const (
	readMethod  = "/svc.Svc/GetThing"
	writeMethod = "/svc.Svc/CreateThing"
)

func noSleep(context.Context, time.Duration) error { return nil }

func isRead(method string) bool { return method == readMethod }

// fakeInvoker fails with err for the first failures calls, then succeeds.
func fakeInvoker(calls *int, failures int, err error) grpc.UnaryInvoker {
	return func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		*calls++
		if *calls <= failures {
			return err
		}

		return nil
	}
}

func TestUnaryClientRetriesIdempotentUnavailable(t *testing.T) {
	t.Parallel()

	var calls int
	interceptor := grpcretry.UnaryClient(grpcretry.Config{
		Idempotent: isRead,
		Policy:     retry.Policy{MaxAttempts: 3, Sleep: noSleep},
	})
	err := interceptor(
		context.Background(), readMethod, nil, nil, nil,
		fakeInvoker(&calls, 2, status.Error(codes.Unavailable, "down")),
	)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestUnaryClientNeverRetriesNonIdempotent(t *testing.T) {
	t.Parallel()

	var calls int
	interceptor := grpcretry.UnaryClient(grpcretry.Config{
		Idempotent: isRead,
		Policy:     retry.Policy{MaxAttempts: 3, Sleep: noSleep},
	})
	err := interceptor(
		context.Background(), writeMethod, nil, nil, nil,
		fakeInvoker(&calls, 5, status.Error(codes.Unavailable, "down")),
	)
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("code = %v, want Unavailable", status.Code(err))
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestUnaryClientNilIdempotentRetriesNothing(t *testing.T) {
	t.Parallel()

	var calls int
	interceptor := grpcretry.UnaryClient(grpcretry.Config{Policy: retry.Policy{Sleep: noSleep}})
	_ = interceptor(
		context.Background(), readMethod, nil, nil, nil,
		fakeInvoker(&calls, 5, status.Error(codes.Unavailable, "down")),
	)
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestUnaryClientSkipsOtherCodes(t *testing.T) {
	t.Parallel()

	var calls int
	interceptor := grpcretry.UnaryClient(grpcretry.Config{
		Idempotent: isRead,
		Policy:     retry.Policy{MaxAttempts: 3, Sleep: noSleep},
	})
	err := interceptor(
		context.Background(), readMethod, nil, nil, nil,
		fakeInvoker(&calls, 5, status.Error(codes.NotFound, "nope")),
	)
	if status.Code(err) != codes.NotFound || calls != 1 {
		t.Fatalf("code = %v calls = %d, want NotFound after 1 call", status.Code(err), calls)
	}
}

func TestUnaryClientReturnsLastStatusWhenExhausted(t *testing.T) {
	t.Parallel()

	var calls int
	interceptor := grpcretry.UnaryClient(grpcretry.Config{
		Idempotent: isRead,
		Codes:      []codes.Code{codes.Unavailable, codes.ResourceExhausted},
		Policy:     retry.Policy{MaxAttempts: 2, Sleep: noSleep},
	})
	err := interceptor(
		context.Background(), readMethod, nil, nil, nil,
		fakeInvoker(&calls, 5, status.Error(codes.ResourceExhausted, "slow down")),
	)
	if _, ok := errors.AsType[*retry.Error](err); ok {
		t.Fatalf("got a *retry.Error; want the bare gRPC status")
	}
	if status.Code(err) != codes.ResourceExhausted || calls != 2 {
		t.Fatalf("code = %v calls = %d, want ResourceExhausted after 2 calls", status.Code(err), calls)
	}
}
