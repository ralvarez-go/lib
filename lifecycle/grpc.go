package lifecycle

import (
	"context"
	"fmt"
	"net"
	"time"
)

// GRPCServer is the part of *grpc.Server that lifecycle needs. The real server
// satisfies it, so callers pass it straight in and lifecycle does not import
// grpc.
type GRPCServer interface {
	// Serve accepts connections on the listener until the server stops.
	Serve(net.Listener) error

	// GracefulStop stops accepting and waits for pending RPCs to finish.
	GracefulStop()

	// Stop closes all connections immediately.
	Stop()
}

// ServeGRPC binds addr and serves s until ctx is canceled, with the same
// guarantees as [Serve]: the bind error is returned synchronously, and on
// cancellation the server is stopped gracefully within cfg.ShutdownTimeout
// and forcibly after that. cfg.TLS is ignored; configure gRPC TLS on the
// server itself. If ctx is already canceled it returns nil without binding.
func ServeGRPC(ctx context.Context, s GRPCServer, addr string, cfg Config) error {
	if isDone(ctx) {
		return nil
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	return ServeGRPCListener(ctx, s, ln, cfg)
}

// ServeGRPCListener is [ServeGRPC] for a caller that already owns the
// listener. It takes ownership of ln and closes it.
func ServeGRPCListener(ctx context.Context, s GRPCServer, ln net.Listener, cfg Config) error {
	log := cfg.logger().With("service", cfg.name("grpc"))

	if isDone(ctx) {
		_ = ln.Close()
		return nil
	}

	if cfg.OnListening != nil {
		cfg.OnListening(ln.Addr())
	}
	log.Info("listening", "addr", ln.Addr().String())

	serveErr := make(chan error, 1)
	go func() { serveErr <- s.Serve(ln) }()

	select {
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("serve on %s: %w", ln.Addr(), err)
		}
		return nil
	case <-ctx.Done():
	}

	log.Info("shutting down", "timeout", cfg.timeout().String())

	stopped := make(chan struct{})
	go func() {
		s.GracefulStop()
		close(stopped)
	}()

	timer := time.NewTimer(cfg.timeout())
	defer timer.Stop()

	var shutdownErr error
	select {
	case <-stopped:
	case <-timer.C:
		s.Stop()
		<-stopped
		shutdownErr = fmt.Errorf("shutdown: %w after %s", context.DeadlineExceeded, cfg.timeout())
	}
	<-serveErr

	if shutdownErr != nil {
		return shutdownErr
	}
	log.Info("stopped")

	return nil
}
