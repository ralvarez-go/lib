package vapid

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"syscall"
	"time"

	"go.ralva.dev/lib/webpush"
)

const (
	// teredoServerByte is the first byte of the Teredo server address.
	teredoServerByte = 4
	// teredoClientByte is the first byte of the Teredo or NAT64 client address.
	teredoClientByte = 12
	// teredoClientMask obfuscates the Teredo client address.
	teredoClientMask = 0xff
)

// dialTimeout bounds establishing one TCP connection.
const dialTimeout = 10 * time.Second

// keepAlive is the TCP keep-alive period of the default transport.
const keepAlive = 30 * time.Second

const (
	// maxIdleConns bounds pooled connections of the default transport.
	maxIdleConns = 100
	// idleConnTimeout closes pooled connections idle this long.
	idleConnTimeout = 90 * time.Second
	// tlsHandshakeTimeout bounds one TLS handshake.
	tlsHandshakeTimeout = 10 * time.Second
)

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

	// Built from scratch rather than cloned from http.DefaultTransport,
	// which other code may have replaced. A proxy would make the guard
	// inspect the proxy's address, not the endpoint's, so Proxy stays nil;
	// callers that need one pass Config.HTTPClient.
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          maxIdleConns,
		IdleConnTimeout:       idleConnTimeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ExpectContinueTimeout: time.Second,
	}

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

// forbiddenIP reports whether ip is anything but a globally routable unicast
// address: loopback, private, link-local, multicast, unspecified, carrier-grade
// NAT, reserved, documentation, benchmarking and other special-purpose space.
// Addresses that embed an IPv4 address (IPv4-mapped and IPv4-compatible IPv6,
// NAT64, 6to4 and Teredo) are judged by the embedded IPv4 address too, so an
// endpoint cannot reach an internal host through a translation prefix.
func forbiddenIP(ip netip.Addr) bool {
	ip = ip.WithZone("").Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() ||
		ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return true
	}
	if ip.Is4() {
		return inAny(ip, forbiddenV4)
	}
	if inAny(ip, forbiddenV6) {
		return true
	}
	return slices.ContainsFunc(embeddedIPv4(ip), forbiddenIP)
}

// inAny reports whether ip is inside any of prefixes.
func inAny(ip netip.Addr, prefixes []netip.Prefix) bool {
	return slices.ContainsFunc(prefixes, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// embeddedIPv4 returns the IPv4 addresses ip (a non-mapped IPv6 address)
// carries through a translation or tunneling scheme, if any.
func embeddedIPv4(ip netip.Addr) []netip.Addr {
	b := ip.As16()
	at := func(i int, xor byte) netip.Addr {
		return netip.AddrFrom4([4]byte{b[i] ^ xor, b[i+1] ^ xor, b[i+2] ^ xor, b[i+3] ^ xor})
	}
	switch {
	case teredo.Contains(ip):
		// Server in bytes teredoServerByte-teredoServerByte+3, client obfuscated
		// (XOR 0xff) in bytes teredoClientByte-teredoClientByte+3.
		return []netip.Addr{at(teredoServerByte, 0), at(teredoClientByte, teredoClientMask)}
	case sixToFour.Contains(ip):
		return []netip.Addr{at(2, 0)}
	case nat64.Contains(ip), ipv4Compatible.Contains(ip):
		return []netip.Addr{at(teredoClientByte, 0)}
	default:
		return nil
	}
}

//nolint:gochecknoglobals // immutable prefixes
var (
	teredo         = netip.MustParsePrefix("2001::/32")
	sixToFour      = netip.MustParsePrefix("2002::/16")
	nat64          = netip.MustParsePrefix("64:ff9b::/96")
	ipv4Compatible = netip.MustParsePrefix("::/96")

	forbiddenV4 = mustPrefixes(
		"0.0.0.0/8",       // "this network"
		"100.64.0.0/10",   // carrier-grade NAT, RFC 6598
		"192.0.0.0/24",    // IETF protocol assignments
		"192.0.2.0/24",    // TEST-NET-1
		"192.88.99.0/24",  // deprecated 6to4 relay anycast
		"198.18.0.0/15",   // benchmarking
		"198.51.100.0/24", // TEST-NET-2
		"203.0.113.0/24",  // TEST-NET-3
		"240.0.0.0/4",     // reserved, incl. limited broadcast
	)

	forbiddenV6 = mustPrefixes(
		"64:ff9b:1::/48", // local-use NAT64, RFC 8215
		"100::/64",       // discard-only
		"2001::/32",      // Teredo (its embedded addresses are also checked)
		"2001:db8::/32",  // documentation
		"3fff::/20",      // documentation, RFC 9637
		"fec0::/10",      // deprecated site-local
	)
)

func mustPrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(cidrs))
	for i, c := range cidrs {
		out[i] = netip.MustParsePrefix(c)
	}
	return out
}
