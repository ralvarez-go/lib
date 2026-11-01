package wailskit

import (
	"errors"
	"io/fs"
	"net/http"
)

// Config configures [Handler].
type Config struct {
	// Assets is the built web app, rooted where index.html is.
	Assets fs.FS
	// API is the proxy to the remote API.
	API ProxyConfig
	// Routes are the http.ServeMux patterns sent to the API, such as "/v1/" and
	// "GET /health". Everything else is served from Assets. Required.
	Routes []string
}

// Handler returns the shell's asset handler: the API routes go to a [Proxy],
// the rest to [SPA]. It also returns the Proxy, so the shell can reach its Jar.
func Handler(cfg Config) (http.Handler, *Proxy, error) {
	if cfg.Assets == nil {
		return nil, nil, errors.New("wailskit: Config.Assets is required")
	}
	if len(cfg.Routes) == 0 {
		return nil, nil, errors.New("wailskit: Config.Routes needs at least one pattern")
	}
	proxy, err := NewProxy(cfg.API)
	if err != nil {
		return nil, nil, err
	}
	mux := http.NewServeMux()
	for _, pattern := range cfg.Routes {
		mux.Handle(pattern, proxy)
	}
	mux.Handle("/", SPA(cfg.Assets))

	return mux, proxy, nil
}
