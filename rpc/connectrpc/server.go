package connectrpc

import (
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"connectrpc.com/grpcreflect"
)

const (
	// builtinInterceptors is the most interceptors NewServer adds itself; it sizes the
	// slice up front.
	builtinInterceptors = 5

	// DefaultReadMaxBytes bounds one incoming message when ServerConfig.ReadMaxBytes
	// is zero (4 MiB, matching the gRPC default receive limit).
	DefaultReadMaxBytes = 4 << 20

	// DefaultCompressMinBytes is the recommended minimum response size (1 KiB)
	// before Connect compresses a message.
	DefaultCompressMinBytes = 1024

	// defaultHandlerOptionCap sizes Server.Options' slice for interceptors,
	// read/send limits and compression threshold.
	defaultHandlerOptionCap = 4
)

// ServerConfig configures [NewServer]. The zero value is valid: recovery and
// logging on the default slog logger, no validation, no request id.
type ServerConfig struct {
	// Logger receives request and panic logs. Nil means slog.Default().
	Logger *slog.Logger

	// Validate, when set, runs on every incoming request message (see
	// [Validator]). A nil Validate disables validation.
	Validate Validator

	// MapError, when set, converts a handler's error into the error the client
	// sees. It runs innermost, after validation and the interceptors above.
	// Nil leaves handler errors untouched.
	MapError ErrorMapper

	// Interceptors run after recovery, logging and request-id and before
	// validation, in order. Typical use: authentication, metrics.
	Interceptors []connect.Interceptor

	// RequestID, when set, ensures every call carries a request id on the
	// handler context (see [RequestIDFromContext]).
	RequestID bool

	// ReadMaxBytes and SendMaxBytes bound one message, in bytes. Zero for
	// ReadMaxBytes applies [DefaultReadMaxBytes]; negative disables the limit.
	// Zero for SendMaxBytes leaves the Connect default; raise them for large
	// payloads.
	ReadMaxBytes int
	SendMaxBytes int

	// CompressMinBytes sets the smallest response body, in bytes, that Connect
	// compresses. Zero leaves Connect's default; pass [DefaultCompressMinBytes]
	// to skip compressing tiny payloads.
	CompressMinBytes int
}

// logger returns the configured logger or the default one.
func (c ServerConfig) logger() *slog.Logger {
	if c.Logger == nil {
		return slog.Default()
	}

	return c.Logger
}

// Server holds the house-default Connect handler options. Build one with
// [NewServer], then assemble an http.Handler with [Server.NewServeMux].
type Server struct {
	interceptors []connect.Interceptor
	cfg          ServerConfig
}

// NewServer returns a Server whose interceptor chain is, outermost first:
// recovery, request id, logging, cfg.Interceptors, validation, cfg.MapError.
// Recovery is outermost so it also catches panics raised by the interceptors
// below it; request id precedes logging so logs see the request id.
func NewServer(cfg ServerConfig) *Server {
	interceptors := make([]connect.Interceptor, 0, len(cfg.Interceptors)+builtinInterceptors)
	interceptors = append(interceptors, Recovery(cfg.logger()))
	if cfg.RequestID {
		interceptors = append(interceptors, RequestID())
	}
	interceptors = append(interceptors, Logging(cfg.logger()))
	interceptors = append(interceptors, cfg.Interceptors...)
	if cfg.Validate != nil {
		interceptors = append(interceptors, Validate(cfg.Validate))
	}
	if cfg.MapError != nil {
		interceptors = append(interceptors, MapErrors(cfg.MapError))
	}

	return &Server{cfg: cfg, interceptors: interceptors}
}

// Options returns the handler options to pass to every generated
// NewXServiceHandler call: the interceptor chain and the message-size bounds.
func (s *Server) Options() []connect.HandlerOption {
	opts := make([]connect.HandlerOption, 0, defaultHandlerOptionCap)
	opts = append(opts, connect.WithInterceptors(s.interceptors...))
	switch {
	case s.cfg.ReadMaxBytes > 0:
		opts = append(opts, connect.WithReadMaxBytes(s.cfg.ReadMaxBytes))
	case s.cfg.ReadMaxBytes == 0:
		opts = append(opts, connect.WithReadMaxBytes(DefaultReadMaxBytes))
	}
	if s.cfg.SendMaxBytes > 0 {
		opts = append(opts, connect.WithSendMaxBytes(s.cfg.SendMaxBytes))
	}
	if s.cfg.CompressMinBytes > 0 {
		opts = append(opts, connect.WithCompressMinBytes(s.cfg.CompressMinBytes))
	}

	return opts
}

// Register builds one service's mount path and handler from the house-default
// options. A generated NewXServiceHandler, [Reflector] and a
// [*HealthHandle.Register] all match it, so they compose in [Server.NewServeMux].
type Register func(...connect.HandlerOption) (string, http.Handler)

// NewServeMux mounts every register on a fresh mux under its path with the
// house-default handler options.
func (s *Server) NewServeMux(registers ...Register) *http.ServeMux {
	mux := http.NewServeMux()
	opts := s.Options()
	for _, register := range registers {
		path, handler := register(opts...)
		mux.Handle(path, handler)
	}

	return mux
}

// Reflector returns a register that serves gRPC server reflection for the
// named services, so tools such as grpcurl can introspect the schema without
// the .proto file. Leave it out of production builds.
func Reflector(services ...string) Register {
	reflector := grpcreflect.NewStaticReflector(services...)

	return func(opts ...connect.HandlerOption) (string, http.Handler) {
		return grpcreflect.NewHandlerV1(reflector, opts...)
	}
}
