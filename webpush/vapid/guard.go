package vapid

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/ralvarezdev/webpush"
)

// dialTimeout bounds establishing one TCP connection.
const dialTimeout = 10 * time.Second

// keepAlive is the TCP keep-alive period of the default transport.
const keepAlive = 30 * time.Second

// cgnat is the shared address space of RFC 6598, which netip does not treat
// as private but is just as internal.
//
//nolint:gochecknoglobals // immutable prefix
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// newClient builds the default client: bounded by cfg.Timeout, never
// following redirects (push services do not redirect, and a redirect would
// be another endpoint the allowlist never saw) and, unless
// cfg.AllowPrivateNetworks, refusing to connect to non-public addresses.
func newClient(cfg Config) *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive}
	if !cfg.AllowPrivateNetworks {
		// Control runs on the resolved address just before connect, so it
		// also covers DNS rebinding and literal-IP endpoints.
		dialer.Control = guardAddress
	}

	transport, _ := http.DefaultTransport.(*http.Transport)
	transport = transport.Clone()
	// A proxy would make the guard inspect the proxy's address, not the
	// endpoint's. Callers that need one pass Config.HTTPClient.
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext

	return &http.Client{
		Timeout:   cfg.Timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// guardAddress is a net.Dialer.Control func that rejects non-public targets.
func guardAddress(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: parse %q: %w", webpush.ErrEndpointForbidden, address, err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: parse %q: %w", webpush.ErrEndpointForbidden, host, err)
	}
	if forbiddenIP(ip) {
		return fmt.Errorf("%w: %s", webpush.ErrEndpointForbidden, ip)
	}
	return nil
}

// forbiddenIP reports whether ip is loopback, private, link-local, multicast,
// unspecified or carrier-grade NAT space.
func forbiddenIP(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() ||
		cgnat.Contains(ip)
}
