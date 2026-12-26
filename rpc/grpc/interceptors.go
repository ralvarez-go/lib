package grpc

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	// InternalMessage is the status message clients receive when a handler
	// panics. It never contains the panic value.
	InternalMessage = "an unexpected error occurred"

	msgPanic   = "grpc panic recovered"
	msgRequest = "grpc request"

	kindUnary  = "unary"
	kindStream = "stream"

	validationPrefix = "validation failed: "
)

// Validator checks one request message and returns a non-nil error when it is
// invalid. protovalidate adapts with
// func(m proto.Message) error { return v.Validate(m) }. Its error text is
// returned to the client inside an InvalidArgument status, so it must be safe
// to expose.
type Validator func(proto.Message) error

// validatingStream validates each received message.
type validatingStream struct {
	grpc.ServerStream
	validate Validator
}

// RecoveryUnary recovers a panic in a unary handler or in any interceptor
// below it and answers codes.Internal with [InternalMessage]. The panic value
// and stack are logged on logger (nil means slog.Default()) and never sent to
// the client. Put it first in the chain.
func RecoveryUnary(logger *slog.Logger) grpc.UnaryServerInterceptor {
	logger = orDefault(logger)
	return func(
		ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
	) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				logPanic(ctx, logger, info.FullMethod, kindUnary, r)
				resp, err = nil, status.Error(codes.Internal, InternalMessage)
			}
		}()
		return handler(ctx, req)
	}
}

// RecoveryStream is the streaming counterpart of [RecoveryUnary].
func RecoveryStream(logger *slog.Logger) grpc.StreamServerInterceptor {
	logger = orDefault(logger)
	return func(
		srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler,
	) (err error) {
		defer func() {
			if r := recover(); r != nil {
				logPanic(ss.Context(), logger, info.FullMethod, kindStream, r)
				err = status.Error(codes.Internal, InternalMessage)
			}
		}()
		return handler(srv, ss)
	}
}

// LoggingUnary logs one line per unary call on logger (nil means
// slog.Default()) with the keys method, code, duration_ms and peer. Calls that
// end in an error are logged at Warn, others at Info. It never logs request or
// response payloads, error text or metadata.
func LoggingUnary(logger *slog.Logger) grpc.UnaryServerInterceptor {
	logger = orDefault(logger)
	return func(
		ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		logCall(ctx, logger, info.FullMethod, kindUnary, start, err)
		return resp, err
	}
}

// LoggingStream is the streaming counterpart of [LoggingUnary]. The line is
// written when the stream ends.
func LoggingStream(logger *slog.Logger) grpc.StreamServerInterceptor {
	logger = orDefault(logger)
	return func(
		srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler,
	) error {
		start := time.Now()
		err := handler(srv, ss)
		logCall(ss.Context(), logger, info.FullMethod, kindStream, start, err)
		return err
	}
}

// ValidateUnary runs v on every unary request that is a proto.Message and
// rejects invalid ones with codes.InvalidArgument before the handler runs. A
// nil v returns a pass-through interceptor.
func ValidateUnary(v Validator) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
	) (any, error) {
		if err := validate(v, req); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// ValidateStream runs v on every message the handler receives through
// RecvMsg, so client-streaming and server-streaming requests are validated
// as the handler decodes them. A nil v returns a pass-through interceptor.
func ValidateStream(v Validator) grpc.StreamServerInterceptor {
	return func(
		srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler,
	) error {
		if v == nil {
			return handler(srv, ss)
		}
		return handler(srv, &validatingStream{ServerStream: ss, validate: v})
	}
}

// RecvMsg receives a message and validates it.
func (s *validatingStream) RecvMsg(m any) error {
	if err := s.ServerStream.RecvMsg(m); err != nil {
		return err //nolint:wrapcheck // stream errors must reach grpc unwrapped
	}
	return validate(s.validate, m)
}

// validate applies v to m when m is a proto.Message.
func validate(v Validator, m any) error {
	if v == nil {
		return nil
	}
	msg, ok := m.(proto.Message)
	if !ok {
		return nil
	}
	if err := v(msg); err != nil {
		return status.Error( //nolint:wrapcheck // status errors must reach grpc unwrapped
			codes.InvalidArgument, validationPrefix+err.Error())
	}
	return nil
}

// orDefault returns l, or slog.Default() when l is nil.
func orDefault(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.Default()
	}
	return l
}

// logPanic logs a recovered panic with its stack.
func logPanic(ctx context.Context, l *slog.Logger, method, kind string, r any) {
	l.LogAttrs(ctx, slog.LevelError, msgPanic,
		slog.String("method", method),
		slog.String("kind", kind),
		slog.Any("panic", r),
		slog.String("stack", string(debug.Stack())),
	)
}

// logCall logs the outcome of one call.
func logCall(ctx context.Context, l *slog.Logger, method, kind string, start time.Time, err error) {
	code := status.Code(err)
	level := slog.LevelInfo
	if code != codes.OK {
		level = slog.LevelWarn
	}
	attrs := make([]slog.Attr, 0, 6) //nolint:mnd // fixed fields plus optional request_id
	attrs = append(attrs,
		slog.String("method", method),
		slog.String("kind", kind),
		slog.String("code", code.String()),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		slog.String("peer", peerAddr(ctx)),
	)
	if id := RequestIDFromContext(ctx); id != "" {
		attrs = append(attrs, slog.String("request_id", id))
	}
	l.LogAttrs(ctx, level, msgRequest, attrs...)
}

// peerAddr returns the remote address of the call, or "" when unknown.
func peerAddr(ctx context.Context) string {
	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		return p.Addr.String()
	}
	return ""
}

// TimeoutClientUnary gives every unary call without a deadline the deadline d.
// A context that already has one is left alone, so a caller can always choose
// a shorter or longer bound. A non-positive d adds nothing.
func TimeoutClientUnary(d time.Duration) grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker, opts ...grpc.CallOption,
	) error {
		if _, ok := ctx.Deadline(); !ok && d > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, d)
			defer cancel()
		}

		return invoker(ctx, method, req, reply, cc, opts...)
	}
}
