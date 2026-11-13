package vapid

import (
	"errors"
	"net/http"
	"net/netip"
	"testing"
)

func TestForbiddenIP(t *testing.T) {
	t.Parallel()

	forbidden := []string{
		"127.0.0.1", "::1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254",
		"fe80::1", "fc00::1", "0.0.0.0", "::", "100.64.0.1", "224.0.0.1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1",
		// NAT64 and local-use NAT64.
		"64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "64:ff9b::10.0.0.1", "64:ff9b:1::1", "64:ff9b:1:abcd::1",
		// 6to4, Teredo (server, and XORed client), IPv4-compatible.
		"2002:7f00:1::", "2002:a9fe:a9fe::1", "2001::1", "2001:0:808:808:0:0:f7ff:fffe",
		"2001:0:4136:e378:8000:63bf:80ff:ff fe"[:0] + "2001:0:4136:e378:8000:63bf:80ff:fffe",
		"::127.0.0.1", "::a9fe:a9fe", "::10.0.0.1",
		// IPv4 special-purpose space.
		"0.1.2.3", "255.255.255.255", "192.0.0.1", "192.0.2.1", "198.51.100.7", "203.0.113.9",
		"198.18.0.1", "198.19.255.255", "240.0.0.1", "250.1.1.1", "192.88.99.1",
		// IPv6 special-purpose space.
		"fec0::1", "feff::1", "100::1", "2001:db8::1", "3fff::1", "ff02::1", "ff0e::1",
		"fe80::1%eth0",
	}
	for _, addr := range forbidden {
		if !forbiddenIP(netip.MustParseAddr(addr)) {
			t.Errorf("forbiddenIP(%s) = false, want true", addr)
		}
	}

	allowed := []string{
		"8.8.8.8", "172.32.0.1", "2607:f8b0:4004::200e", "::ffff:8.8.8.8", "2606:4700:4700::1111",
		"2001:4860:4860::8888", "64:ff9b::808:808", "2002:808:808::1", "::8.8.8.8",
		"142.250.80.42", // FCM (fcm.googleapis.com) style
		"34.120.52.121", // Mozilla autopush style
		"17.253.144.10", // Apple
		"198.17.255.255", "198.20.0.1", "100.63.255.255", "100.128.0.1",
		// Teredo-shaped address outside 2001::/32.
		"2001:1::1",
	}
	for _, addr := range allowed {
		if forbiddenIP(netip.MustParseAddr(addr)) {
			t.Errorf("forbiddenIP(%s) = true, want false", addr)
		}
	}
}

//nolint:paralleltest // replaces the process-wide http.DefaultTransport
func TestNewClientDoesNotDependOnDefaultTransport(t *testing.T) {
	orig := http.DefaultTransport
	//nolint:reassign // the test replaces the global on purpose
	http.DefaultTransport = roundTripperFunc(
		func(*http.Request) (*http.Response, error) { return nil, errors.New("replaced") },
	)
	//nolint:reassign // restores the global
	t.Cleanup(func() { http.DefaultTransport = orig })

	var cfg Config
	c := newClient(cfg)
	tr, ok := c.Transport.(*http.Transport)
	if !ok || tr.Proxy != nil || !tr.ForceAttemptHTTP2 || tr.DialContext == nil {
		t.Fatalf("unexpected transport %#v", c.Transport)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
