package grpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	grpclib "go.ralva.dev/lib/rpc/grpc"
)

func TestErrorMapperRemapsHandlerError(t *testing.T) {
	t.Parallel()
	_, client := startServer(t, grpclib.ServerConfig{
		MapError: func(_ context.Context, err error) error {
			if status.Code(err) == codes.NotFound {
				return status.Error(codes.FailedPrecondition, "no such service")
			}
			return err
		},
	})
	_, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{Service: "missing"})
	assertStatus(t, err, codes.FailedPrecondition, "no such service")
}

func TestErrorMapperPassThroughOnOtherCodes(t *testing.T) {
	t.Parallel()
	_, client := startServer(t, grpclib.ServerConfig{
		MapError: func(_ context.Context, err error) error { return err },
	})
	if _, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("healthy check: %v", err)
	}
	_, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{Service: "missing"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", status.Code(err))
	}
}

func TestMapErrorsUnaryNilIsPassThrough(t *testing.T) {
	t.Parallel()
	want := errors.New("boom")
	_, err := grpclib.MapErrorsUnary(nil)(context.Background(), nil, &grpc.UnaryServerInfo{},
		func(context.Context, any) (any, error) { return nil, want })
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestMapErrorsUnaryKeepsOriginalWhenMapperReturnsNil(t *testing.T) {
	t.Parallel()
	want := status.Error(codes.NotFound, "gone")
	_, err := grpclib.MapErrorsUnary(func(context.Context, error) error { return nil })(
		context.Background(),
		nil,
		&grpc.UnaryServerInfo{},
		//nolint:wrapcheck // status error reaches grpc unwrapped
		func(context.Context, any) (any, error) { return nil, want },
	)
	assertStatus(t, err, codes.NotFound, "gone")
}
