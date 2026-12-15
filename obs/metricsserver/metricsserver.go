// Package metricsserver exposes a process's Prometheus registry on a listener of
// its own. The registry holds the Go runtime and process collectors, and the
// application's instruments register on it too. It is never mounted on the
// public API router: that port is reachable from the internet and /metrics
// carries no authentication.
package metricsserver

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Path is the only path served.
const Path = "/metrics"

// localhost is the name every host resolves to its loopback address.
const localhost = "localhost"

// readHeaderTimeout bounds a slow client; a scrape is one small GET.
const readHeaderTimeout = 5 * time.Second

// Config serves the Prometheus metrics on a listener of their own. They are
// never on the public API port: that port is reachable from the internet and
// /metrics is unauthenticated. Empty Addr (the default) serves nothing.
type Config struct {
	// Addr is the bind address, for example 127.0.0.1:9100. It is loopback unless AllowNonLoopback
	// is set.
	Addr string `mapstructure:"addr"`
	// AllowNonLoopback permits a non-loopback Addr, for a container whose metrics port is reachable
	// only on the private network (compose `expose`, never `ports`). Without it a wildcard or
	// public address is refused at start.
	AllowNonLoopback bool `mapstructure:"allow_non_loopback"`
}

// Enabled reports whether the metrics listener is switched on.
func (c Config) Enabled() bool {
	return strings.TrimSpace(c.Addr) != ""
}

// Validate checks the bind address. It is a no-op while the listener is off.
func (c Config) Validate() error {
	if !c.Enabled() {
		return nil
	}
	host, port, err := net.SplitHostPort(strings.TrimSpace(c.Addr))
	if err != nil || port == "" {
		return fmt.Errorf("metrics.addr %q must be host:port", c.Addr)
	}
	if !c.AllowNonLoopback && !isLoopback(host) {
		return errors.New("metrics.addr must be a loopback address unless metrics.allow_non_loopback is set")
	}

	return nil
}

// isLoopback reports whether host is localhost or a loopback IP. An empty host (all interfaces) is
// not.
func isLoopback(host string) bool {
	if host == localhost {
		return true
	}
	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// NewRegistry returns a registry with the Go runtime and process collectors registered. Instruments
// of the application register on it too.
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	return reg
}

// Handler serves reg at /metrics and nothing else (any other path is a 404).
func Handler(reg *prometheus.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET "+Path, promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	return mux
}

// Server returns the HTTP server for addr.
func Server(addr string, reg *prometheus.Registry) *http.Server {
	return &http.Server{
		Addr: addr, Handler: Handler(reg), ReadHeaderTimeout: readHeaderTimeout,
	}
}
