package connectrpckit

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"
)

// ClientConfig configures the house-default Connect client options. The zero
// value is valid: defaults are applied by [ClientConfig.ClientOptions].
type ClientConfig struct {
	// HTTPClient, when set, is used by [ClientConfig.NewHTTPClient] instead of
	// a default one. It also lets a caller share one tuned transport across
	// many clients.
	HTTPClient *http.Client

	// Bearer, when set, supplies the token attached to every outgoing call as
	// "Authorization: Bearer <token>". An empty token adds no header, so a
	// client can opt out per request.
	Bearer func(ctx context.Context) string

	// RequestID, when set, propagates WithRequestID's value as the outgoing
	// X-Request-Id header.
	RequestID bool

	// Timeout, when positive, is the deadline applied to every call whose
	// context has none; a caller's own deadline always wins.
	Timeout time.Duration

	// Interceptors run after the house defaults, in order.
	Interceptors []connect.Interceptor

	// Options are appended after the options ClientOptions sets.
	Options []connect.ClientOption

	// GRPC forces the gRPC protocol instead of the Connect default; GRPCWeb
	// forces gRPC-Web. They are mutually exclusive.
	GRPC    bool
	GRPCWeb bool

	// ProtoJSON asks for protobuf's canonical JSON encoding instead of the
	// Connect default binary protobuf.
	ProtoJSON bool

	// SendGzip compresses outgoing request bodies with gzip.
	SendGzip bool
}

// ClientOptions returns the Connect client options the house defaults (and cfg)
// set: the interceptor chain plus the protocol, codec and compression choices.
func (c ClientConfig) ClientOptions() []connect.ClientOption {
	interceptors := make([]connect.Interceptor, 0, len(c.Interceptors)+2)
	if c.Bearer != nil {
		interceptors = append(interceptors, BearerClient(c.Bearer))
	}
	if c.RequestID {
		interceptors = append(interceptors, RequestIDClient())
	}
	interceptors = append(interceptors, c.Interceptors...)
	if c.Timeout > 0 {
		interceptors = append(interceptors, TimeoutClient(c.Timeout))
	}

	opts := make([]connect.ClientOption, 0, 4)
	if len(interceptors) > 0 {
		opts = append(opts, connect.WithInterceptors(interceptors...))
	}
	if c.GRPC {
		opts = append(opts, connect.WithGRPC())
	}
	if c.GRPCWeb {
		opts = append(opts, connect.WithGRPCWeb())
	}
	if c.ProtoJSON {
		opts = append(opts, connect.WithProtoJSON())
	}
	if c.SendGzip {
		opts = append(opts, connect.WithSendGzip())
	}
	opts = append(opts, c.Options...)

	return opts
}

// NewHTTPClient returns the configured HTTP client or a default one with the
// Connect-appropriate transport.
func (c ClientConfig) NewHTTPClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}

	return &http.Client{} //nolint:exhaustruct // defaults are intentional
}

// NewClient builds a typed Connect client with the house defaults. url is the
// full procedure URL — the base URL plus the procedure path, exactly what a
// generated client passes to connect.NewClient (for example
// "https://identity.internal" + "/ralvarezdev.identity.v1.PoolService/GetPool").
// The client is cheap; reuse it for many calls.
func NewClient[Req, Resp any](url string, cfg ClientConfig) *connect.Client[Req, Resp] {
	return connect.NewClient[Req, Resp](cfg.NewHTTPClient(), url, cfg.ClientOptions()...)
}
