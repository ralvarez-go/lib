package connectrpc

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"
)

// ClientConfig configures the house-default Connect client options. The zero
// value is valid: defaults are applied by [ClientConfig.ClientOptions].
type ClientConfig struct {
	HTTPClient   *http.Client
	Bearer       func(ctx context.Context) string
	Interceptors []connect.Interceptor
	Options      []connect.ClientOption
	Timeout      time.Duration
	RequestID    bool
	GRPC         bool
	GRPCWeb      bool
	ProtoJSON    bool
	SendGzip     bool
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

	opts := make([]connect.ClientOption, 0, 4) //nolint:mnd // capacity hint: the options below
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

// NewHTTPClient returns the configured HTTP client or a default one with a
// cloned transport tuned for concurrent per-host reuse.
func (c ClientConfig) NewHTTPClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}

	return defaultHTTPClient(0)
}

const (
	maxIdleConns    = 100
	idleConnTimeout = 90 * time.Second
)

func defaultHTTPClient(timeout time.Duration) *http.Client {
	transport := &http.Transport{} //nolint:exhaustruct // defaults for the rest
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	}
	transport.MaxIdleConns = maxIdleConns
	transport.MaxIdleConnsPerHost = maxIdleConns
	transport.IdleConnTimeout = idleConnTimeout

	return &http.Client{Transport: transport, Timeout: timeout} //nolint:exhaustruct // transport and timeout
}

// NewClient builds a typed Connect client with the house defaults. url is the
// full procedure URL — the base URL plus the procedure path, exactly what a
// generated client passes to connect.NewClient (for example
// "https://identity.internal" + "/ralvarezdev.identity.v1.PoolService/GetPool").
// The client is cheap; reuse it for many calls.
func NewClient[Req, Resp any](url string, cfg ClientConfig) *connect.Client[Req, Resp] {
	return connect.NewClient[Req, Resp](cfg.NewHTTPClient(), url, cfg.ClientOptions()...)
}
