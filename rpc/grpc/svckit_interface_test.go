package grpckit_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/ralvarezdev/grpckit"
)

// The real server must satisfy the interface svckit runs servers through.
var _ interface {
	Serve(net.Listener) error
	GracefulStop()
	Stop()
} = (*grpc.Server)(nil)

var _ grpcServer = (*grpc.Server)(nil)

// grpcServer is a local copy of svckit.GRPCServer (svckit has no published
// tag yet, so it cannot be imported). Keep it identical to svckit's grpc.go.
type grpcServer interface {
	Serve(net.Listener) error
	GracefulStop()
	Stop()
}

// serveUntilDone mirrors what svckit.ServeGRPCListener does with a GRPCServer:
// serve in the background, stop gracefully on cancellation and force Stop
// after timeout.
func serveUntilDone(ctx context.Context, s grpcServer, ln net.Listener, timeout time.Duration) error {
	errCh := make(chan error, 1)
	go func() { errCh <- s.Serve(ln) }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	done := make(chan struct{})
	go func() {
		s.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		s.Stop()
		<-done
	}
	return <-errCh
}

func TestServerRunsBehindTheSvckitInterface(t *testing.T) {
	t.Parallel()
	hs := health.NewServer()
	srv := grpckit.NewServer(grpckit.ServerConfig{})
	healthpb.RegisterHealthServer(srv, hs)

	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- serveUntilDone(ctx, srv, ln, 5*time.Second) }()

	conn, err := grpckit.NewClient(ln.Addr().String(), grpckit.ClientConfig{Insecure: true})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	callCtx, callCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer callCancel()
	resp, err := healthpb.NewHealthClient(conn).Check(callCtx, &healthpb.HealthCheckRequest{})
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("resp=%v err=%v", resp, err)
	}

	cancel()
	select {
	case err := <-result:
		// Serve returns nil after GracefulStop.
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Fatalf("shutdown error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("graceful shutdown did not complete")
	}

	dialCtx, dialCancel := context.WithTimeout(context.Background(), time.Second)
	defer dialCancel()
	var d net.Dialer
	if c, err := d.DialContext(dialCtx, "tcp", ln.Addr().String()); err == nil {
		_ = c.Close()
		t.Fatal("listener still accepting after shutdown")
	}
}

func TestServerStopsForciblyWhenGracefulStalls(t *testing.T) {
	t.Parallel()
	hs := health.NewServer()
	srv := grpckit.NewServer(grpckit.ServerConfig{})
	healthpb.RegisterHealthServer(srv, hs)

	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- serveUntilDone(ctx, srv, ln, 200*time.Millisecond) }()

	conn, err := grpckit.NewClient(ln.Addr().String(), grpckit.ClientConfig{Insecure: true})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	// An open Watch stream keeps GracefulStop waiting until Stop is forced.
	stream, err := healthpb.NewHealthClient(conn).Watch(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("Recv: %v", err)
	}

	cancel()
	select {
	case <-result:
	case <-time.After(10 * time.Second):
		t.Fatal("forced Stop did not unblock shutdown")
	}
}

// waitFor polls cond until it holds or the test times out.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
