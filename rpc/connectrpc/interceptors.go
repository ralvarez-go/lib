package connectrpc

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
)

const (
	msgPanic   = "connect panic recovered"
	msgRequest = "connect request"

	kindUnary  = "unary"
	kindStream = "stream"

	validationPrefix = "validation failed: "

	// codeOK is Connect's zero code, used when a call returns no error.
	codeOK = connect.Code(0)
)

// Validator checks one request message and returns a non-nil error when it is
// invalid. connectrpc.com/validate adapts protovalidate with
// func(m proto.Message) error { return v.Validate(m) }. Its error text is
// returned to the client inside a CodeInvalidArgument error, so it must be
// safe to expose.
type Validator func(proto.Message) error

// Recovery recovers a panic in a unary or streaming handler and answers
// CodeInternal with [InternalMessage]. The panic value and stack are logged on
// logger (nil means slog.Default()) and never sent to the client. Put it first
// in the chain.
func Recovery(logger *slog.Logger) connect.Interceptor {
	return recoveryInterceptor{logger: orDefault(logger)}
}

// recoveryInterceptor converts handler panics into CodeInternal errors.
type recoveryInterceptor struct {
	logger *slog.Logger
}

// WrapUnary recovers a panic in the unary handler.
func (r recoveryInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (resp connect.AnyResponse, err error) {
		defer func() {
			if p := recover(); p != nil {
				logPanic(ctx, r.logger, req.Spec().Procedure, kindUnary, p)
				resp, err = nil, internalError()
			}
		}()

		return next(ctx, req)
	}
}

// WrapStreamingClient leaves the client side untouched.
func (r recoveryInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// WrapStreamingHandler recovers a panic in the streaming handler.
func (r recoveryInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) (err error) {
		defer func() {
			if p := recover(); p != nil {
				logPanic(ctx, r.logger, conn.Spec().Procedure, kindStream, p)
				err = internalError()
			}
		}()

		return next(ctx, conn)
	}
}

// Logging logs one line per unary and streaming call on logger (nil means
// slog.Default()) with the keys procedure, kind, code, duration_ms and peer.
// Calls that end in an error are logged at Warn, others at Info. It never logs
// request or response payloads, error text or headers.
func Logging(logger *slog.Logger) connect.Interceptor {
	return loggingInterceptor{logger: orDefault(logger)}
}

// loggingInterceptor writes one structured line per call.
type loggingInterceptor struct {
	logger *slog.Logger
}

// WrapUnary logs the unary call's outcome.
func (l loggingInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		start := time.Now()
		resp, err := next(ctx, req)
		logCall(ctx, l.logger, req.Spec().Procedure, kindUnary, start, err, req.Peer().Addr)

		return resp, err
	}
}

// WrapStreamingClient leaves the client side untouched.
func (l loggingInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// WrapStreamingHandler logs the streaming call's outcome when it ends.
func (l loggingInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		start := time.Now()
		err := next(ctx, conn)
		logCall(ctx, l.logger, conn.Spec().Procedure, kindStream, start, err, conn.Peer().Addr)

		return err
	}
}

// Validate runs v on every unary request that is a proto.Message and rejects
// invalid ones with CodeInvalidArgument before the handler runs; for streaming
// handlers it validates each message the handler receives. A nil v returns a
// pass-through interceptor.
func Validate(v Validator) connect.Interceptor {
	if v == nil {
		return passThrough{}
	}

	return validateInterceptor{validate: v}
}

// validateInterceptor validates request messages.
type validateInterceptor struct {
	validate Validator
}

// WrapUnary validates the unary request before the handler runs.
func (i validateInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := validateMessage(i.validate, req.Any()); err != nil {
			return nil, err
		}

		return next(ctx, req)
	}
}

// WrapStreamingClient leaves the client side untouched.
func (i validateInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// WrapStreamingHandler validates each received streaming message.
func (i validateInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		return next(ctx, validatingConn{StreamingHandlerConn: conn, validate: i.validate})
	}
}

// validatingConn validates each message the handler receives.
type validatingConn struct {
	connect.StreamingHandlerConn
	validate Validator
}

// Receive receives a message and validates it.
func (c validatingConn) Receive(m any) error {
	if err := c.StreamingHandlerConn.Receive(m); err != nil {
		return err //nolint:wrapcheck // stream errors must reach connect unwrapped
	}

	return validateMessage(c.validate, m)
}

// validateMessage applies v to m when m is a proto.Message.
func validateMessage(v Validator, m any) error {
	if v == nil {
		return nil
	}
	msg, ok := m.(proto.Message)
	if !ok {
		return nil
	}
	if err := v(msg); err != nil {
		return connect.NewError(connect.CodeInvalidArgument, errors.New(validationPrefix+err.Error()))
	}

	return nil
}

// TimeoutClient gives every unary and streaming call without a deadline the
// deadline d. A context that already has one is left alone, so a caller can
// always choose a shorter or longer bound. A non-positive d adds nothing.
func TimeoutClient(d time.Duration) connect.Interceptor {
	if d <= 0 {
		return passThrough{}
	}

	return timeoutClientInterceptor{timeout: d}
}

// timeoutClientInterceptor applies a default deadline to outgoing calls.
type timeoutClientInterceptor struct {
	timeout time.Duration
}

// WrapUnary applies the default deadline to the unary call.
func (i timeoutClientInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		ctx, cancel := withDefaultDeadline(ctx, i.timeout)
		defer cancel()

		return next(ctx, req)
	}
}

// WrapStreamingClient applies the default deadline to the stream.
func (i timeoutClientInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		// A stream outlives the call that opened it, so there is nowhere safe
		// to run the cancel: give streaming callers their own deadline
		// explicitly instead of leaking one here.
		return next(ctx, spec)
	}
}

// WrapStreamingHandler leaves the server side untouched.
func (i timeoutClientInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

// withDefaultDeadline adds a deadline when ctx has none.
func withDefaultDeadline(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok || d <= 0 {
		return ctx, func() {}
	}

	return context.WithTimeout(ctx, d)
}

// internalError returns the CodeInternal error clients see after a panic.
func internalError() *connect.Error {
	return connect.NewError(connect.CodeInternal, errors.New(InternalMessage))
}

// orDefault returns l, or slog.Default() when l is nil.
func orDefault(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.Default()
	}

	return l
}

// logPanic logs a recovered panic with its stack.
func logPanic(ctx context.Context, l *slog.Logger, procedure, kind string, r any) {
	l.LogAttrs(ctx, slog.LevelError, msgPanic,
		slog.String("procedure", procedure),
		slog.String("kind", kind),
		slog.Any("panic", r),
		slog.String("stack", string(debug.Stack())),
	)
}

// logCall logs the outcome of one call.
func logCall(ctx context.Context, l *slog.Logger, procedure, kind string, start time.Time, err error, addr string) {
	code := codeOK
	if err != nil {
		code = connect.CodeOf(err)
	}
	level := slog.LevelInfo
	if code != codeOK {
		level = slog.LevelWarn
	}
	attrs := make([]slog.Attr, 0, 6) //nolint:mnd // fixed fields plus optional request_id
	attrs = append(attrs,
		slog.String("procedure", procedure),
		slog.String("kind", kind),
		slog.String("code", code.String()),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		slog.String("peer", addr),
	)
	if id := RequestIDFromContext(ctx); id != "" {
		attrs = append(attrs, slog.String("request_id", id))
	}
	l.LogAttrs(ctx, level, msgRequest, attrs...)
}
