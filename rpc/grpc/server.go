package grpc

import (
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
)

const (
	// DefaultMaxConnectionAge bounds how long a single HTTP/2 connection stays
	// open when ServerConfig.Keepalive is nil, so clients re-resolve DNS and
	// rebalance across backends.
	DefaultMaxConnectionAge = 30 * time.Minute
	// DefaultMaxConnectionAgeGrace allows in-flight RPCs to finish after
	// [DefaultMaxConnectionAge] before the connection is closed.
	DefaultMaxConnectionAgeGrace = 5 * time.Minute
	// DefaultKeepaliveTime is how long a connection may be idle before the
	// server sends an HTTP/2 keepalive ping.
	DefaultKeepaliveTime = 2 * time.Minute
	// DefaultKeepaliveTimeout is how long the server waits for a keepalive
	// ping acknowledgement before closing the connection.
	DefaultKeepaliveTimeout = 20 * time.Second
	// DefaultKeepaliveMinTime is the shortest interval clients may use for
	// keepalive pings without triggering enforcement.
	DefaultKeepaliveMinTime = 30 * time.Second
	// DefaultMaxMessageBytes is the default per-message send/receive limit
	// (4 MiB) matching gRPC's baseline cap.
	DefaultMaxMessageBytes = 4 << 20
)

// DefaultKeepaliveParams returns the house-default HTTP/2 keepalive server
// parameters so callers do not repeat the same durations.
func DefaultKeepaliveParams() *keepalive.ServerParameters {
	return &keepalive.ServerParameters{
		Time:                  DefaultKeepaliveTime,
		Timeout:               DefaultKeepaliveTimeout,
		MaxConnectionAge:      DefaultMaxConnectionAge,
		MaxConnectionAgeGrace: DefaultMaxConnectionAgeGrace,
	}
}

// DefaultKeepalivePolicy returns the house-default HTTP/2 keepalive
// enforcement policy allowing pings without active streams at
// [DefaultKeepaliveMinTime] intervals.
func DefaultKeepalivePolicy() *keepalive.EnforcementPolicy {
	return &keepalive.EnforcementPolicy{
		MinTime:             DefaultKeepaliveMinTime,
		PermitWithoutStream: true,
	}
}

// ServerConfig configures [NewServer]. The zero value is valid: recovery and
// logging on the default slog logger, no validation and no reflection.
type ServerConfig struct {
	// Logger receives request and panic logs. Nil means slog.Default().
	Logger *slog.Logger

	// Keepalive and KeepalivePolicy configure HTTP/2 keepalive pings so dead
	// sockets are reaped and idle load balancers do not drop connections. A nil
	// Keepalive defaults to [DefaultMaxConnectionAge] and
	// [DefaultMaxConnectionAgeGrace].
	Keepalive       *keepalive.ServerParameters
	KeepalivePolicy *keepalive.EnforcementPolicy

	// Validate, when set, runs on every incoming request message (see
	// [Validator]). A nil Validate disables validation.
	Validate Validator

	// MapError, when set, converts a handler's error into the status the
	// client sees. It runs innermost, after validation and the interceptors
	// above. Nil leaves handler errors untouched.
	MapError ErrorMapper

	// UnaryInterceptors run after recovery and logging and before validation,
	// in order. Typical use: authentication, metrics.
	UnaryInterceptors []grpc.UnaryServerInterceptor

	// StreamInterceptors is the streaming counterpart of UnaryInterceptors.
	StreamInterceptors []grpc.StreamServerInterceptor

	// MaxRecvMsgSize and MaxSendMsgSize bound one message, in bytes. Zero
	// leaves the gRPC default; raise them for large payloads.
	MaxRecvMsgSize int
	MaxSendMsgSize int

	// RequestID, when set, ensures every call carries an x-request-id on the
	// handler context (see [RequestIDFromContext]).
	RequestID bool

	// EnableReflection registers the gRPC reflection service so tools such as
	// grpcurl can introspect the schema. Leave it off outside development.
	EnableReflection bool
}

// logger returns the configured logger or the default one.
func (c ServerConfig) logger() *slog.Logger {
	if c.Logger == nil {
		return slog.Default()
	}
	return c.Logger
}

// NewServer returns a *grpc.Server whose interceptor chain is, outermost
// first: recovery, request id, logging, cfg.UnaryInterceptors /
// cfg.StreamInterceptors, validation, cfg.MapError. Recovery is outermost so
// it also catches panics raised by the interceptors below it; request id
// precedes logging so logs see the request id. opts are appended after the
// options grpc sets, so extra grpc.ChainUnaryInterceptor options run inside
// the grpc chain.
//
// Register services on the returned server, then run it with lifecycle or
// Serve directly.
func NewServer(cfg ServerConfig, opts ...grpc.ServerOption) *grpc.Server {
	logger := cfg.logger()

	unary := make([]grpc.UnaryServerInterceptor, 0, len(cfg.UnaryInterceptors))
	unary = append(unary, RecoveryUnary(logger))
	if cfg.RequestID {
		unary = append(unary, RequestIDUnary())
	}
	unary = append(unary, LoggingUnary(logger))
	unary = append(unary, cfg.UnaryInterceptors...)

	stream := make([]grpc.StreamServerInterceptor, 0, len(cfg.StreamInterceptors))
	stream = append(stream, RecoveryStream(logger))
	if cfg.RequestID {
		stream = append(stream, RequestIDStream())
	}
	stream = append(stream, LoggingStream(logger))
	stream = append(stream, cfg.StreamInterceptors...)

	if cfg.Validate != nil {
		unary = append(unary, ValidateUnary(cfg.Validate))
		stream = append(stream, ValidateStream(cfg.Validate))
	}

	if cfg.MapError != nil {
		unary = append(unary, MapErrorsUnary(cfg.MapError))
		stream = append(stream, MapErrorsStream(cfg.MapError))
	}

	all := make([]grpc.ServerOption, 0, len(opts))
	all = append(all, grpc.ChainUnaryInterceptor(unary...), grpc.ChainStreamInterceptor(stream...))
	if cfg.MaxRecvMsgSize > 0 {
		all = append(all, grpc.MaxRecvMsgSize(cfg.MaxRecvMsgSize))
	}
	if cfg.MaxSendMsgSize > 0 {
		all = append(all, grpc.MaxSendMsgSize(cfg.MaxSendMsgSize))
	}
	ka := keepalive.ServerParameters{
		MaxConnectionAge:      DefaultMaxConnectionAge,
		MaxConnectionAgeGrace: DefaultMaxConnectionAgeGrace,
	}
	if cfg.Keepalive != nil {
		ka = *cfg.Keepalive
	}
	all = append(all, grpc.KeepaliveParams(ka))
	if cfg.KeepalivePolicy != nil {
		all = append(all, grpc.KeepaliveEnforcementPolicy(*cfg.KeepalivePolicy))
	}
	all = append(all, opts...)

	srv := grpc.NewServer(all...)
	if cfg.EnableReflection {
		reflection.Register(srv)
	}
	return srv
}
