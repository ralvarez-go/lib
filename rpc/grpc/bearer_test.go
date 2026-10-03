package grpckit_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/ralvarezdev/grpckit"
)

// tokenKey marks the context value the verifier plants for the handler.
type tokenKey struct{}

func verifyToken(ctx context.Context, token string) (context.Context, error) {
	if token != "good" {
		//nolint:wrapcheck // status errors reach grpc unwrapped
		return nil, status.Error(codes.PermissionDenied, "bad token")
	}
	return context.WithValue(ctx, tokenKey{}, token), nil
}

func TestBearerServer(t *testing.T) {
	t.Parallel()
	_, client := startServer(t, grpckit.ServerConfig{
		UnaryInterceptors:  []grpc.UnaryServerInterceptor{grpckit.BearerUnary(verifyToken)},
		StreamInterceptors: []grpc.StreamServerInterceptor{grpckit.BearerStream(verifyToken)},
	})

	valid := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer good")
	if _, err := client.Check(valid, &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}

	if _, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{}); err == nil {
		t.Fatal("missing token accepted")
	} else {
		assertStatus(t, err, codes.Unauthenticated, "authorization metadata (Bearer) required")
	}

	bad := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer bad")
	_, err := client.Check(bad, &healthpb.HealthCheckRequest{})
	assertStatus(t, err, codes.PermissionDenied, "bad token")

	stream, err := client.Watch(valid, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Watch with valid token: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("Recv with valid token: %v", err)
	}

	nostream, err := client.Watch(context.Background(), &healthpb.HealthCheckRequest{})
	if err == nil {
		_, err = nostream.Recv()
	}
	assertStatus(t, err, codes.Unauthenticated, "authorization metadata (Bearer) required")
}

func TestBearerNilContextIsInternal(t *testing.T) {
	t.Parallel()
	icpt := grpckit.BearerUnary(func(context.Context, string) (context.Context, error) {
		return nil, nil //nolint:nilnil // exercises the nil-context guard
	})
	ctx := metadata.NewIncomingContext(
		context.Background(), metadata.Pairs("authorization", "Bearer any"),
	)
	_, err := icpt(ctx, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
		t.Fatal("handler must not run when verify returns a nil context")
		return nil, nil //nolint:nilnil // unreachable: t.Fatal already failed the test
	})
	assertStatus(t, err, codes.Internal, grpckit.InternalMessage)
}

func TestBearerClientUnarySetsHeader(t *testing.T) {
	t.Parallel()
	var got string
	invoker := func(
		ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption,
	) error {
		got = ""
		if md, ok := metadata.FromOutgoingContext(ctx); ok {
			if vals := md.Get("authorization"); len(vals) > 0 {
				got = vals[0]
			}
		}
		return nil
	}

	if err := grpckit.BearerClientUnary(func(context.Context) string { return "tok" })(
		context.Background(), "/x.Y/Z", nil, nil, nil, invoker,
	); err != nil {
		t.Fatalf("invoker: %v", err)
	}
	if got != "Bearer tok" {
		t.Fatalf("header = %q, want %q", got, "Bearer tok")
	}

	if err := grpckit.BearerClientUnary(func(context.Context) string { return "" })(
		context.Background(), "/x.Y/Z", nil, nil, nil, invoker,
	); err != nil {
		t.Fatalf("invoker: %v", err)
	}
	if got != "" {
		t.Fatalf("empty token added a header: %q", got)
	}
}
