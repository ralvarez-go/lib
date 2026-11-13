package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// DefaultShutdownTimeout is the graceful shutdown budget used when
// [Config.ShutdownTimeout] is not positive.
const DefaultShutdownTimeout = 10 * time.Second

// Config tunes how a server is run. The zero value is valid.
type Config struct {
	// Logger receives lifecycle messages. Nil uses [slog.Default].
	Logger *slog.Logger

	// OnListening, when set, is called with the bound address once the
	// listener is open and before the server starts accepting. It is the way
	// for callers and tests to learn the port chosen by ":0".
	OnListening func(net.Addr)

	// Name labels log lines, for example "api" or "metrics". Empty falls back
	// to "http" or "grpc".
	Name string

	// ShutdownTimeout bounds the graceful shutdown. When it elapses the
	// server is closed forcibly and the shutdown reports
	// [context.DeadlineExceeded]. Zero or negative means
	// [DefaultShutdownTimeout].
	ShutdownTimeout time.Duration

	// TLS serves HTTPS with srv.TLSConfig, which must carry a certificate
	// (Certificates or GetCertificate). It only applies to net/http servers.
	TLS bool

	// Timeouts fills in any zero I/O timeout on the server before it starts.
	// The zero value leaves the server untouched, and a server with no
	// ReadHeaderTimeout is then exposed to a Slowloris connection; use
	// DefaultTimeouts or set your own. A field already set on the server wins.
	Timeouts Timeouts
}

// logger returns the configured logger or the default one.
func (c Config) logger() *slog.Logger {
	if c.Logger != nil {
		return c.Logger
	}

	return slog.Default()
}

// timeout returns the effective shutdown timeout.
func (c Config) timeout() time.Duration {
	if c.ShutdownTimeout > 0 {
		return c.ShutdownTimeout
	}

	return DefaultShutdownTimeout
}

// name returns the configured name or fallback.
func (c Config) name(fallback string) string {
	if c.Name != "" {
		return c.Name
	}

	return fallback
}

// isDone reports whether ctx is already done, without looking at its error.
func isDone(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
}

// Serve binds srv.Addr and serves until ctx is canceled.
//
// The bind happens first and synchronously, so a failure such as "address
// already in use" is returned immediately instead of being logged while the
// process idles. On cancellation the server is shut down gracefully within
// cfg.ShutdownTimeout and closed forcibly if that elapses. Serve returns nil
// after a clean graceful shutdown (and [http.ErrServerClosed] is never an
// error); otherwise it returns the listen, serve or shutdown error.
//
// If ctx is already canceled Serve returns nil without binding.
func Serve(ctx context.Context, srv *http.Server, cfg Config) error {
	if isDone(ctx) {
		return nil
	}

	addr := srv.Addr
	if addr == "" {
		addr = ":http"
		if cfg.TLS {
			addr = ":https"
		}
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	return ServeListener(ctx, srv, ln, cfg)
}

// ServeListener is [Serve] for a caller that already owns the listener, for
// example a test using ":0". It takes ownership of ln and closes it.
func ServeListener(ctx context.Context, srv *http.Server, ln net.Listener, cfg Config) error {
	log := cfg.logger().With("service", cfg.name("http"))

	if isDone(ctx) {
		_ = ln.Close()
		return nil
	}

	cfg.Timeouts.applyTo(srv)

	if cfg.OnListening != nil {
		cfg.OnListening(ln.Addr())
	}
	log.Info("listening", "addr", ln.Addr().String(), "tls", cfg.TLS)

	serveErr := make(chan error, 1)
	go func() {
		if cfg.TLS {
			serveErr <- srv.ServeTLS(ln, "", "")
			return
		}
		serveErr <- srv.Serve(ln)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve on %s: %w", ln.Addr(), err)
	case <-ctx.Done():
	}

	log.Info("shutting down", "timeout", cfg.timeout().String())

	// The shutdown budget must outlive the canceled ctx.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.timeout())
	defer cancel()

	shutdownErr := srv.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		// Graceful shutdown did not finish in time: drop the remaining
		// connections so Serve returns and nothing leaks.
		_ = srv.Close()
	}
	<-serveErr

	if shutdownErr != nil {
		return fmt.Errorf("shutdown: %w", shutdownErr)
	}
	log.Info("stopped")

	return nil
}
