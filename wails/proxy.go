package wailskit

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// ProxyConfig configures [NewProxy].
type ProxyConfig struct {
	// Target is the API origin the shell forwards to, such as
	// https://finance.example.com. Required, with a scheme and a host.
	Target *url.URL
	// Jar holds the session cookies. Nil means a new empty one.
	Jar *Jar
	// Logger receives debug lines (method, path, status, cookie names, never
	// values) and proxy errors. Nil means slog.Default.
	Logger *slog.Logger
	// Transport carries the requests. Nil means http.DefaultTransport.
	Transport http.RoundTripper
}

// Proxy is an http.Handler that forwards requests to an API and keeps the
// session cookies in the shell. Requests leave with the stored cookies
// attached and without an Origin header (the API sees a server-side caller, so
// its browser-oriented origin checks do not reject the shell). Responses come
// back without Set-Cookie, so the webview never holds a token.
type Proxy struct {
	rp  *httputil.ReverseProxy
	jar *Jar
}

// NewProxy builds a Proxy for cfg.
func NewProxy(cfg ProxyConfig) (*Proxy, error) {
	if cfg.Target == nil || cfg.Target.Scheme == "" || cfg.Target.Host == "" {
		return nil, errors.New("wailskit: ProxyConfig.Target needs a scheme and a host")
	}
	jar := cfg.Jar
	if jar == nil {
		jar = NewJar()
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	target := cfg.Target

	return &Proxy{
		jar: jar,
		rp: &httputil.ReverseProxy{
			Transport: cfg.Transport,
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(target)
				pr.Out.Host = target.Host
				pr.Out.Header.Del("Origin")
				jar.Attach(pr.Out)
			},
			ModifyResponse: func(resp *http.Response) error {
				set := resp.Cookies()
				names := make([]string, len(set))
				for i, c := range set {
					names[i] = c.Name
				}
				logger.Debug(
					"api response",
					"path",
					resp.Request.URL.Path,
					"status",
					resp.StatusCode,
					"set_cookies",
					names,
				)
				jar.Store(set)
				resp.Header.Del("Set-Cookie")

				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				logger.Error("api proxy", "path", r.URL.Path, "err", err)
				http.Error(w, "bad gateway", http.StatusBadGateway)
			},
		},
	}, nil
}

// ServeHTTP implements http.Handler.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.rp.ServeHTTP(w, r)
}

// Jar returns the cookie store, for a shell that signs the user out or wants to
// persist the session.
func (p *Proxy) Jar() *Jar {
	return p.jar
}
