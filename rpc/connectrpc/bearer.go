package connectrpckit

import (
	"context"
	"net/http"
	"strings"

	"connectrpc.com/connect"
)

// AuthorizationHeader is the request header carrying a bearer token.
const AuthorizationHeader = "Authorization"

// bearerPrefix is the scheme prefix of an Authorization header value.
const bearerPrefix = "Bearer "

// BearerToken returns the bearer token in header, or "" when the header is
// absent or not a Bearer credential. A server handler calls it with the
// request's Header to read the caller's token.
func BearerToken(header http.Header) string {
	value := header.Get(AuthorizationHeader)
	if len(value) < len(bearerPrefix) || !strings.EqualFold(value[:len(bearerPrefix)], bearerPrefix) {
		return ""
	}

	return strings.TrimSpace(value[len(bearerPrefix):])
}

// BearerClient attaches the token supply returns as "Authorization: Bearer
// <token>" on every outgoing call. An empty token adds no header, so a client
// can opt out per request.
func BearerClient(supply func(ctx context.Context) string) connect.Interceptor {
	if supply == nil {
		return passThrough{}
	}

	return bearerClientInterceptor{supply: supply}
}

// bearerClientInterceptor attaches a bearer token to outgoing calls.
type bearerClientInterceptor struct {
	supply func(ctx context.Context) string
}

// WrapUnary attaches the bearer token to the unary request.
func (i bearerClientInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if token := i.supply(ctx); token != "" {
			req.Header().Set(AuthorizationHeader, bearerPrefix+token)
		}

		return next(ctx, req)
	}
}

// WrapStreamingClient attaches the bearer token to the stream.
func (i bearerClientInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		if token := i.supply(ctx); token != "" {
			conn.RequestHeader().Set(AuthorizationHeader, bearerPrefix+token)
		}

		return conn
	}
}

// WrapStreamingHandler leaves the server side untouched.
func (i bearerClientInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}
