package grpckit_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/ralvarezdev/grpckit"
)

func TestRequestIDUnaryServer(t *testing.T) {
	t.Parallel()
	icpt := grpckit.RequestIDUnary()
	var got string
	handler := func(ctx context.Context, _ any) (any, error) {
		got = grpckit.RequestIDFromContext(ctx)

		return struct{}{}, nil
	}

	incoming := metadata.NewIncomingContext(
		context.Background(), metadata.Pairs(grpckit.RequestIDHeader, "abc"),
	)
	if _, err := icpt(incoming, nil, &grpc.UnaryServerInfo{}, handler); err != nil {
		t.Fatalf("reuse: %v", err)
	}
	if got != "abc" {
		t.Fatalf("reused id = %q, want abc", got)
	}

	if _, err := icpt(context.Background(), nil, &grpc.UnaryServerInfo{}, handler); err != nil {
		t.Fatalf("mint: %v", err)
	}
	if got == "" {
		t.Fatal("no id minted when none incoming")
	}
}

func TestRequestIDClientUnaryPropagates(t *testing.T) {
	t.Parallel()
	var got string
	invoker := func(
		ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption,
	) error {
		got = ""
		if md, ok := metadata.FromOutgoingContext(ctx); ok {
			if vals := md.Get(grpckit.RequestIDHeader); len(vals) > 0 {
				got = vals[0]
			}
		}

		return nil
	}

	if err := grpckit.RequestIDClientUnary()(
		grpckit.WithRequestID(context.Background(), "xyz"), "/x.Y/Z", nil, nil, nil, invoker,
	); err != nil {
		t.Fatalf("invoker: %v", err)
	}
	if got != "xyz" {
		t.Fatalf("propagated = %q, want xyz", got)
	}

	if err := grpckit.RequestIDClientUnary()(
		context.Background(), "/x.Y/Z", nil, nil, nil, invoker,
	); err != nil {
		t.Fatalf("invoker: %v", err)
	}
	if got != "" {
		t.Fatalf("no id should add no header, got %q", got)
	}
}

func TestClientMessageSizeOption(t *testing.T) {
	t.Parallel()
	conn, err := grpckit.NewClient("127.0.0.1:1", grpckit.ClientConfig{
		Insecure: true, MaxRecvMsgSize: 8 << 20, MaxSendMsgSize: 8 << 20,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
}
