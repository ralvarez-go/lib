package grpckit

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// RequestIDHeader is the metadata key carrying a request correlation id.
const RequestIDHeader = "x-request-id"

// requestIDKey carries the request id on a handler context.
type requestIDKey struct{}

// RequestIDFromContext returns the request id a server interceptor planted, or
// the one a caller set for a client interceptor to propagate. Empty when unset.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)

	return id
}

// RequestIDUnary ensures every unary call has a request id: it reuses the
// incoming x-request-id or mints one, and puts it on the handler's context.
func RequestIDUnary() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
	) (any, error) {
		return handler(withRequestID(ctx), req)
	}
}

// RequestIDStream is [RequestIDUnary]'s counterpart for streaming RPCs.
func RequestIDStream() grpc.StreamServerInterceptor {
	return func(
		srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler,
	) error {
		return handler(srv, &contextServerStream{ServerStream: ss, ctx: withRequestID(ss.Context())})
	}
}

// RequestIDClientUnary propagates the id a caller set on the context
// (see [WithRequestID]) as outgoing metadata, if any.
func RequestIDClientUnary() grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker, opts ...grpc.CallOption,
	) error {
		return invoker(withRequestIDHeader(ctx), method, req, reply, cc, opts...)
	}
}

// RequestIDClientStream is [RequestIDClientUnary]'s counterpart for streams.
func RequestIDClientStream() grpc.StreamClientInterceptor {
	return func(
		ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string,
		streamer grpc.Streamer, opts ...grpc.CallOption,
	) (grpc.ClientStream, error) {
		return streamer(withRequestIDHeader(ctx), desc, cc, method, opts...)
	}
}

// WithRequestID returns ctx carrying id, so a client interceptor propagates it.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// withRequestID reuses the incoming id or mints one.
func withRequestID(ctx context.Context) context.Context {
	if id := incomingRequestID(ctx); id != "" {
		return context.WithValue(ctx, requestIDKey{}, id)
	}

	return context.WithValue(ctx, requestIDKey{}, newRequestID())
}

// incomingRequestID reads the x-request-id incoming metadata, if any.
func incomingRequestID(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	if vals := md.Get(RequestIDHeader); len(vals) > 0 {
		return vals[0]
	}

	return ""
}

// withRequestIDHeader adds the outgoing x-request-id when the context carries
// one.
func withRequestIDHeader(ctx context.Context) context.Context {
	if id := RequestIDFromContext(ctx); id != "" {
		return metadata.AppendToOutgoingContext(ctx, RequestIDHeader, id)
	}

	return ctx
}

// newRequestID returns a random 128-bit hex id, or "" if the source fails.
func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}

	return hex.EncodeToString(b[:])
}
