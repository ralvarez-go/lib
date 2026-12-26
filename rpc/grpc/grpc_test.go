package grpc_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	grpclib "go.ralva.dev/lib/rpc/grpc"
)

const panicSecret = "db password hunter2"

func TestRecoveryUnaryStandalone(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	icpt := grpclib.RecoveryUnary(logger)

	resp, err := icpt(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/x.Y/Z"},
		func(context.Context, any) (any, error) { panic(panicSecret) })
	if resp != nil {
		t.Fatalf("resp = %v, want nil", resp)
	}
	st := status.Convert(err)
	if st.Code() != codes.Internal || st.Message() != grpclib.InternalMessage {
		t.Fatalf("status = %v %q", st.Code(), st.Message())
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("panic value leaked to the client error")
	}
	logs := buf.String()
	if !strings.Contains(logs, "hunter2") || !strings.Contains(logs, `"stack"`) || !strings.Contains(logs, "/x.Y/Z") {
		t.Fatalf("panic, stack and method must be logged server side: %s", logs)
	}
}

func TestRecoveryNilLoggerUsesDefault(t *testing.T) {
	t.Parallel()
	icpt := grpclib.RecoveryUnary(nil)
	_, err := icpt(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/x.Y/Z"},
		func(context.Context, any) (any, error) { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v", status.Code(err))
	}
}

func TestRecoveryEndToEnd(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	_, client := startServer(t, grpclib.ServerConfig{
		Logger: logger,
		UnaryInterceptors: []grpc.UnaryServerInterceptor{
			func(context.Context, any, *grpc.UnaryServerInfo, grpc.UnaryHandler) (any, error) {
				panic(panicSecret)
			},
		},
		StreamInterceptors: []grpc.StreamServerInterceptor{
			func(any, grpc.ServerStream, *grpc.StreamServerInfo, grpc.StreamHandler) error {
				panic(panicSecret)
			},
		},
	})

	_, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{})
	assertStatus(t, err, codes.Internal, grpclib.InternalMessage)

	stream, err := client.Watch(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	_, err = stream.Recv()
	assertStatus(t, err, codes.Internal, grpclib.InternalMessage)

	// The server survives both panics.
	if _, err := client.Check(
		context.Background(),
		&healthpb.HealthCheckRequest{},
	); status.Code(
		err,
	) != codes.Internal {
		t.Fatalf("server should still answer: %v", err)
	}
	if !strings.Contains(buf.String(), "grpc panic recovered") {
		t.Fatalf("panic not logged: %s", buf.String())
	}
}

func TestLoggingFieldsAndNoLeaks(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	_, client := startServer(t, grpclib.ServerConfig{Logger: logger})

	ctx := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer s3cr3t-token")
	if _, err := client.Check(ctx, &healthpb.HealthCheckRequest{Service: "payload-service-name"}); err == nil {
		t.Fatal("unknown service must be NotFound")
	}

	recs := buf.records(t)
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1: %s", len(recs), buf.String())
	}
	r := recs[0]
	if r["method"] != "/grpc.health.v1.Health/Check" || r["code"] != "NotFound" || r["kind"] != "unary" {
		t.Fatalf("record = %v", r)
	}
	if r["level"] != "WARN" {
		t.Fatalf("level = %v, want WARN for a failed call", r["level"])
	}
	if _, ok := r["duration_ms"]; !ok {
		t.Fatal("duration_ms missing")
	}
	if p, _ := r["peer"].(string); p == "" {
		t.Fatalf("peer missing: %v", r)
	}
	logs := buf.String()
	for _, banned := range []string{"s3cr3t-token", "payload-service-name", "authorization"} {
		if strings.Contains(logs, banned) {
			t.Fatalf("log leaks %q: %s", banned, logs)
		}
	}
}

func TestLoggingOKIsInfoAndStream(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	_, client := startServer(t, grpclib.ServerConfig{Logger: logger})

	if _, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("Check: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stream, err := client.Watch(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("Recv: %v", err)
	}
	cancel()

	waitFor(t, func() bool { return len(buf.records(t)) == 2 })
	recs := buf.records(t)
	if recs[0]["level"] != "INFO" || recs[0]["code"] != "OK" {
		t.Fatalf("unary record = %v", recs[0])
	}
	if recs[1]["kind"] != "stream" || recs[1]["code"] != "Canceled" {
		t.Fatalf("stream record = %v", recs[1])
	}
}

func rejectBad(m proto.Message) error {
	if r, ok := m.(*healthpb.HealthCheckRequest); ok && r.GetService() == "bad" {
		return errors.New("service must not be bad")
	}
	return nil
}

func TestValidation(t *testing.T) {
	t.Parallel()
	_, client := startServer(t, grpclib.ServerConfig{Validate: rejectBad})

	_, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{Service: "bad"})
	assertStatus(t, err, codes.InvalidArgument, "validation failed: service must not be bad")

	if _, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}

	stream, err := client.Watch(context.Background(), &healthpb.HealthCheckRequest{Service: "bad"})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	_, err = stream.Recv()
	assertStatus(t, err, codes.InvalidArgument, "validation failed: service must not be bad")
}

func TestValidateNilIsPassThrough(t *testing.T) {
	t.Parallel()
	called := false
	_, err := grpclib.ValidateUnary(nil)(context.Background(), &healthpb.HealthCheckRequest{Service: "bad"},
		&grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) { called = true; return struct{}{}, nil })
	if err != nil || !called {
		t.Fatalf("called=%v err=%v", called, err)
	}
	called = false
	err = grpclib.ValidateStream(nil)(nil, nil, &grpc.StreamServerInfo{},
		func(any, grpc.ServerStream) error { called = true; return nil })
	if err != nil || !called {
		t.Fatalf("stream called=%v err=%v", called, err)
	}
}

func TestValidateIgnoresNonProtoRequests(t *testing.T) {
	t.Parallel()
	called := false
	_, err := grpclib.ValidateUnary(func(proto.Message) error { return errors.New("never") })(
		context.Background(), "not a proto", &grpc.UnaryServerInfo{},
		func(context.Context, any) (any, error) { called = true; return struct{}{}, nil })
	if err != nil || !called {
		t.Fatalf("called=%v err=%v", called, err)
	}
}

func TestInterceptorOrder(t *testing.T) {
	t.Parallel()
	var (
		mu    sync.Mutex
		order []string
	)
	mark := func(name string) grpc.UnaryServerInterceptor {
		return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
			mu.Lock()
			order = append(order, name)
			mu.Unlock()
			return h(ctx, req)
		}
	}
	_, client := startServer(t, grpclib.ServerConfig{
		UnaryInterceptors: []grpc.UnaryServerInterceptor{mark("a"), mark("b")},
		Validate: func(proto.Message) error {
			mu.Lock()
			order = append(order, "validate")
			mu.Unlock()
			return nil
		},
	}, grpc.ChainUnaryInterceptor(mark("opt")))

	if _, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("Check: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"a", "b", "validate", "opt"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestLoggingIncludesRequestID(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	_, client := startServer(t, grpclib.ServerConfig{Logger: logger, RequestID: true})

	ctx := metadata.AppendToOutgoingContext(context.Background(), grpclib.RequestIDHeader, "req-grpc-7")
	if _, err := client.Check(ctx, &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("Check: %v", err)
	}
	recs := buf.records(t)
	if len(recs) != 1 || recs[0]["request_id"] != "req-grpc-7" {
		t.Fatalf("records = %v, want request_id=req-grpc-7", recs)
	}
}

func TestReflection(t *testing.T) {
	t.Parallel()
	const name = "grpc.reflection.v1.ServerReflection"

	off, _ := startServer(t, grpclib.ServerConfig{})
	if _, ok := off.GetServiceInfo()[name]; ok {
		t.Fatal("reflection must be off by default")
	}
	on, _ := startServer(t, grpclib.ServerConfig{EnableReflection: true})
	if _, ok := on.GetServiceInfo()[name]; !ok {
		t.Fatal("reflection not registered when enabled")
	}
}

func assertStatus(t *testing.T, err error, code codes.Code, msg string) {
	t.Helper()
	st, ok := status.FromError(err)
	if !ok || st.Code() != code || st.Message() != msg {
		t.Fatalf("err = %v, want %v %q", err, code, msg)
	}
}
