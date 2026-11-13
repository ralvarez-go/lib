package grpc_test

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	grpclib "go.ralva.dev/lib/rpc/grpc"
)

// healthServing is a minimal health server that always reports SERVING.
type healthServing struct {
	healthpb.UnimplementedHealthServer
}

func TestNewClientTransportErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		want error
		name string
		cfg  grpclib.ClientConfig
	}{
		{name: "nothing chosen", cfg: grpclib.ClientConfig{}, want: grpclib.ErrNoTransportSecurity},
		{
			name: "both chosen",
			cfg:  grpclib.ClientConfig{TLS: &tls.Config{MinVersion: tls.VersionTLS13}, Insecure: true},
			want: grpclib.ErrConflictingTransport,
		},
		{
			name: "allow remote alone is not a transport",
			cfg:  grpclib.ClientConfig{AllowInsecureRemote: true},
			want: grpclib.ErrNoTransportSecurity,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			conn, err := grpclib.NewClient("127.0.0.1:1", tt.cfg)
			if !errors.Is(err, tt.want) || conn != nil {
				t.Fatalf("conn=%v err=%v, want %v", conn, err, tt.want)
			}
		})
	}
}

func TestNewClientInsecureTargets(t *testing.T) {
	t.Parallel()
	tests := []struct {
		target string
		local  bool
	}{
		{"127.0.0.1:50051", true},
		{"localhost:50051", true},
		{"LOCALHOST:50051", true},
		{"[::1]:50051", true},
		{"localhost", true},
		{"dns:///localhost:50051", true},
		{"passthrough:///127.0.0.1:1", true},
		{"unix:///tmp/x.sock", true},
		{"unix:relative.sock", true},
		{"example.com:443", false},
		{"10.0.0.5:50051", false},
		{":50051", false},
		{"dns:///example.com:443", false},
		{"dns://8.8.8.8/localhost:443", false},
		{"https://localhost:1", false},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()
			conn, err := grpclib.NewClient(tt.target, grpclib.ClientConfig{Insecure: true})
			if tt.local {
				if err != nil {
					t.Fatalf("local target rejected: %v", err)
				}
				_ = conn.Close()
				return
			}
			if !errors.Is(err, grpclib.ErrInsecureRemote) {
				t.Fatalf("err = %v, want ErrInsecureRemote", err)
			}

			conn, err = grpclib.NewClient(tt.target, grpclib.ClientConfig{Insecure: true, AllowInsecureRemote: true})
			if err != nil && errors.Is(err, grpclib.ErrInsecureRemote) {
				t.Fatalf("AllowInsecureRemote ignored: %v", err)
			}
			if conn != nil {
				_ = conn.Close()
			}
		})
	}
}

func TestNewClientTLSAndDialOptions(t *testing.T) {
	t.Parallel()
	conn, err := grpclib.NewClient("example.com:443", grpclib.ClientConfig{
		TLS:         &tls.Config{MinVersion: tls.VersionTLS13},
		DialOptions: []grpc.DialOption{grpc.WithUserAgent("grpckit-test")},
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_ = conn.Close()
}

func TestNewClientWrapsGRPCError(t *testing.T) {
	t.Parallel()
	_, err := grpclib.NewClient("127.0.0.1:1", grpclib.ClientConfig{
		Insecure:    true,
		DialOptions: []grpc.DialOption{grpc.WithDefaultServiceConfig("{not json")},
	})
	if err == nil {
		t.Fatal("expected an error for an invalid service config")
	}
}

func TestNewClientRoundTripOverTCP(t *testing.T) {
	t.Parallel()
	srv := grpclib.NewServer(grpclib.ServerConfig{})
	healthpb.RegisterHealthServer(srv, healthServing{})

	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpclib.NewClient(lis.Addr().String(), grpclib.ClientConfig{Insecure: true})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
}

func (healthServing) Check(context.Context, *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	return &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}, nil
}

func TestTimeoutClientUnaryAddsDeadlineOnlyWhenMissing(t *testing.T) {
	t.Parallel()

	var got time.Duration
	var had bool
	invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		deadline, ok := ctx.Deadline()
		had = ok
		if ok {
			got = time.Until(deadline)
		}

		return nil
	}
	interceptor := grpclib.TimeoutClientUnary(time.Minute)

	if err := interceptor(context.Background(), "/svc.Svc/M", nil, nil, nil, invoker); err != nil {
		t.Fatalf("err = %v", err)
	}
	if !had || got <= 50*time.Second || got > time.Minute {
		t.Fatalf("no ctx deadline: had=%v remaining=%v, want about 1m", had, got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	if err := interceptor(ctx, "/svc.Svc/M", nil, nil, nil, invoker); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got < 59*time.Minute {
		t.Fatalf("caller deadline overridden: remaining=%v, want about 1h", got)
	}

	zero := grpclib.TimeoutClientUnary(0)
	if err := zero(context.Background(), "/svc.Svc/M", nil, nil, nil, invoker); err != nil {
		t.Fatalf("err = %v", err)
	}
	if had {
		t.Fatalf("zero timeout added a deadline")
	}
}
