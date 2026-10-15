package connectrpckit

import (
	"context"
	"crypto/rand"

	"connectrpc.com/connect"
)

// RequestIDHeader is the header carrying a request correlation id.
const RequestIDHeader = "X-Request-Id"

// requestIDKey carries the request id on a handler context.
type requestIDKey struct{}

// RequestIDFromContext returns the request id a server interceptor planted, or
// the one a caller set for a client interceptor to propagate. Empty when unset.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)

	return id
}

// WithRequestID returns ctx carrying id, so a client interceptor propagates it.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID ensures every unary and streaming handler call carries a request
// id: it reuses the incoming X-Request-Id header or mints one, and puts it on
// the handler's context (see [RequestIDFromContext]).
func RequestID() connect.Interceptor { return requestIDInterceptor{} }

// requestIDInterceptor plants a request id on the handler context.
type requestIDInterceptor struct{}

// WrapUnary plants the request id before the unary handler runs.
func (requestIDInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		return next(withRequestID(ctx, req.Header().Get(RequestIDHeader)), req)
	}
}

// WrapStreamingClient leaves the client side untouched.
func (requestIDInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// WrapStreamingHandler plants the request id before the streaming handler runs.
func (requestIDInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		return next(withRequestID(ctx, conn.RequestHeader().Get(RequestIDHeader)), conn)
	}
}

// RequestIDClient propagates the id a caller set on the context (see
// [WithRequestID]) as the outgoing X-Request-Id header, if any.
func RequestIDClient() connect.Interceptor { return requestIDClientInterceptor{} }

// requestIDClientInterceptor propagates a caller-set request id.
type requestIDClientInterceptor struct{}

// WrapUnary attaches the outgoing request id.
func (requestIDClientInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		withRequestIDHeader(ctx, req.Header())

		return next(ctx, req)
	}
}

// WrapStreamingClient attaches the outgoing request id.
func (requestIDClientInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		withRequestIDHeader(ctx, conn.RequestHeader())

		return conn
	}
}

// WrapStreamingHandler leaves the server side untouched.
func (requestIDClientInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

// withRequestID reuses the incoming id or mints one.
func withRequestID(ctx context.Context, incoming string) context.Context {
	if incoming != "" {
		return context.WithValue(ctx, requestIDKey{}, incoming)
	}

	return context.WithValue(ctx, requestIDKey{}, newRequestID())
}

// withRequestIDHeader adds the outgoing X-Request-Id when the context carries
// one.
func withRequestIDHeader(ctx context.Context, header headerSetter) {
	if id := RequestIDFromContext(ctx); id != "" {
		header.Set(RequestIDHeader, id)
	}
}

// headerSetter is the subset of http.Header the client interceptors use.
type headerSetter interface {
	Set(key, value string)
}

// newRequestID returns a random request id. crypto/rand.Text panics only when
// the system entropy source is unavailable, so it never has to return "".
func newRequestID() string {
	return rand.Text()
}
