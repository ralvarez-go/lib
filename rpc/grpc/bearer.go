package grpckit

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// AuthorizationHeader is the metadata key carrying a bearer token, on the
	// wire the same one HTTP uses.
	AuthorizationHeader = "authorization"

	bearerPrefix = "Bearer "
)

// ErrMissingBearer is answered when a call carries no usable
// "authorization: Bearer <token>" metadata. The message never echoes the
// metadata.
var ErrMissingBearer = status.Error(codes.Unauthenticated, "authorization metadata (Bearer) required")

// Verifier validates a bearer token and returns the context the handler should
// run with — typically carrying the caller's identity for the authorization
// layer below. A returned error becomes the RPC status verbatim, so a verifier
// maps its own failures to the code it wants (Unauthenticated, PermissionDenied,
// Unavailable when the token service is down). A nil returned context is a
// programming error and turns into codes.Internal.
type Verifier func(ctx context.Context, token string) (context.Context, error)

// contextServerStream overrides the Context a handler reads, carrying the
// identity verify returned.
type contextServerStream struct {
	grpc.ServerStream
	ctx context.Context //nolint:containedctx // grpc.ServerStream's Context() takes no params, this is how it is overridden
}

// Context returns the context verify produced.
func (s *contextServerStream) Context() context.Context {
	return s.ctx
}

// bearerToken extracts the token from the incoming metadata, if any.
func bearerToken(ctx context.Context) (string, bool) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", false
	}
	vals := md.Get(AuthorizationHeader)
	if len(vals) == 0 {
		return "", false
	}
	token, ok := strings.CutPrefix(vals[0], bearerPrefix)
	if !ok || token == "" {
		return "", false
	}
	return token, true
}

// BearerUnary requires an "authorization: Bearer <token>" metadata entry,
// runs verify on it and calls the handler with the context verify returned.
// It runs before the handler, so a future RPC cannot ship unauthenticated by
// forgetting a check.
func BearerUnary(verify Verifier) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
	) (any, error) {
		token, ok := bearerToken(ctx)
		if !ok {
			return nil, ErrMissingBearer //nolint:wrapcheck // a status error must reach grpc unwrapped
		}
		next, err := verify(ctx, token)
		if err != nil {
			return nil, err
		}
		if next == nil {
			return nil, status.Error(codes.Internal, InternalMessage)
		}
		return handler(next, req)
	}
}

// BearerStream is [BearerUnary]'s counterpart for streaming RPCs. Metadata is
// available before the handler starts, so the reject happens before any message
// is read.
func BearerStream(verify Verifier) grpc.StreamServerInterceptor {
	return func(
		srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler,
	) error {
		token, ok := bearerToken(ss.Context())
		if !ok {
			return ErrMissingBearer //nolint:wrapcheck // a status error must reach grpc unwrapped
		}
		next, err := verify(ss.Context(), token)
		if err != nil {
			return err
		}
		if next == nil {
			return status.Error(codes.Internal, InternalMessage)
		}
		return handler(srv, &contextServerStream{ServerStream: ss, ctx: next})
	}
}

// BearerClientUnary returns a client interceptor that attaches the token
// token(ctx) reports to every outgoing call as "authorization: Bearer <token>".
// An empty token adds no header, so a client can opt out per request.
func BearerClientUnary(token func(ctx context.Context) string) grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker, opts ...grpc.CallOption,
	) error {
		return invoker(withBearer(ctx, token(ctx)), method, req, reply, cc, opts...)
	}
}

// BearerClientStream is [BearerClientUnary]'s counterpart for streaming calls.
func BearerClientStream(token func(ctx context.Context) string) grpc.StreamClientInterceptor {
	return func(
		ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string,
		streamer grpc.Streamer, opts ...grpc.CallOption,
	) (grpc.ClientStream, error) {
		return streamer(withBearer(ctx, token(ctx)), desc, cc, method, opts...)
	}
}

// withBearer returns ctx with the outgoing authorization metadata set when
// token is non-empty.
func withBearer(ctx context.Context, token string) context.Context {
	if token == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, AuthorizationHeader, bearerPrefix+token)
}
