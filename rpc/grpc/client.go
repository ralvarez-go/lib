package grpckit

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	// ErrNoTransportSecurity is returned by [NewClient] when neither TLS nor
	// Insecure is set: a client never falls back to plaintext silently.
	ErrNoTransportSecurity = errors.New("grpckit: set ClientConfig.TLS or ClientConfig.Insecure")

	// ErrConflictingTransport is returned when both TLS and Insecure are set.
	ErrConflictingTransport = errors.New("grpckit: ClientConfig.TLS and ClientConfig.Insecure are mutually exclusive")

	// ErrInsecureRemote is returned when Insecure is set for a target that is
	// not loopback or a unix socket and AllowInsecureRemote is false.
	ErrInsecureRemote = errors.New("grpckit: plaintext gRPC to a non-loopback target needs AllowInsecureRemote")
)

// ClientConfig configures [NewClient]. Exactly one transport must be chosen.
type ClientConfig struct {
	// TLS enables TLS with this configuration.
	TLS *tls.Config

	// Bearer, when set, supplies the token attached to every outgoing call as
	// "authorization: Bearer <token>". An empty token adds no header, so a
	// client can opt out per request. It is wired as unary and stream client
	// interceptors.
	Bearer func(ctx context.Context) string

	// DialOptions are appended after the options grpckit sets.
	DialOptions []grpc.DialOption

	// Timeout, when positive, is the deadline applied to every unary call whose
	// context has none; a caller's own, earlier or later, deadline always wins.
	// Zero adds no deadline. It sits outside any interceptor passed through
	// DialOptions, so it bounds the whole call, retries included.
	Timeout time.Duration

	// MaxRecvMsgSize and MaxSendMsgSize bound one call's message, in bytes.
	// Zero leaves the gRPC default.
	MaxRecvMsgSize int
	MaxSendMsgSize int

	// Insecure selects plaintext. It is accepted only for loopback and unix
	// socket targets unless AllowInsecureRemote is set.
	Insecure bool

	// AllowInsecureRemote lets Insecure reach a non-loopback target, for
	// example a trusted private network. It has no effect without Insecure.
	AllowInsecureRemote bool

	// RequestID, when set, propagates WithRequestID's value as outgoing
	// x-request-id metadata.
	RequestID bool
}

// NewClient creates a client connection to target. Like grpc.NewClient it is
// lazy: no connection is made until the first RPC. The transport must be
// chosen explicitly: set TLS, or set Insecure for a loopback or unix target
// (or also AllowInsecureRemote for a remote one). Otherwise it fails closed
// with [ErrNoTransportSecurity], [ErrConflictingTransport] or
// [ErrInsecureRemote].
func NewClient(target string, cfg ClientConfig) (*grpc.ClientConn, error) {
	var creds credentials.TransportCredentials
	switch {
	case cfg.TLS != nil && cfg.Insecure:
		return nil, ErrConflictingTransport
	case cfg.TLS != nil:
		creds = credentials.NewTLS(cfg.TLS)
	case cfg.Insecure:
		if !cfg.AllowInsecureRemote && !isLocalTarget(target) {
			return nil, fmt.Errorf("%w: %q", ErrInsecureRemote, target)
		}
		creds = insecure.NewCredentials()
	default:
		return nil, ErrNoTransportSecurity
	}

	opts := make([]grpc.DialOption, 0, len(cfg.DialOptions))
	opts = append(opts, grpc.WithTransportCredentials(creds))
	if cfg.Timeout > 0 {
		opts = append(opts, grpc.WithChainUnaryInterceptor(TimeoutClientUnary(cfg.Timeout)))
	}
	if cfg.Bearer != nil {
		opts = append(opts,
			grpc.WithChainUnaryInterceptor(BearerClientUnary(cfg.Bearer)),
			grpc.WithChainStreamInterceptor(BearerClientStream(cfg.Bearer)),
		)
	}
	if cfg.RequestID {
		opts = append(opts,
			grpc.WithChainUnaryInterceptor(RequestIDClientUnary()),
			grpc.WithChainStreamInterceptor(RequestIDClientStream()),
		)
	}
	if callOpts := callSizeOptions(cfg); len(callOpts) > 0 {
		opts = append(opts, grpc.WithDefaultCallOptions(callOpts...))
	}
	opts = append(opts, cfg.DialOptions...)

	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, fmt.Errorf("grpckit: new client %q: %w", target, err)
	}
	return conn, nil
}

// callSizeOptions returns the message-size call options cfg sets, if any.
func callSizeOptions(cfg ClientConfig) []grpc.CallOption {
	opts := make([]grpc.CallOption, 0, 2)
	if cfg.MaxRecvMsgSize > 0 {
		opts = append(opts, grpc.MaxCallRecvMsgSize(cfg.MaxRecvMsgSize))
	}
	if cfg.MaxSendMsgSize > 0 {
		opts = append(opts, grpc.MaxCallSendMsgSize(cfg.MaxSendMsgSize))
	}

	return opts
}

// isLocalTarget reports whether target is a unix socket or names localhost or
// a loopback IP. Only the unix, dns:/// and passthrough:/// forms are
// understood; any other target counts as remote.
func isLocalTarget(target string) bool {
	if strings.HasPrefix(target, "unix:") || strings.HasPrefix(target, "unix-abstract:") {
		return true
	}

	hostport := target
	if scheme, rest, ok := strings.Cut(target, ":///"); ok {
		if scheme != "dns" && scheme != "passthrough" {
			return false
		}
		hostport = rest
	} else if strings.Contains(target, "://") {
		return false
	}

	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, parseErr := netip.ParseAddr(strings.Trim(host, "[]"))
	return parseErr == nil && addr.IsLoopback()
}
