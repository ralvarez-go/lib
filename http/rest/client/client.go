// Package client is the HTTP core shared by hand-written API clients (a CLI,
// an MCP server): request building, bearer auth, and decoding of both the
// rest envelope and RFC 9457 problem details into one error type.
//
// It carries no endpoint knowledge. A project writes its endpoint methods on
// top of Do and Pages, with request/response types generated or hand-written
// on its own side.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"time"

	"go.ralva.dev/lib/http/rest"
	"go.ralva.dev/lib/http/rest/problem"
)

// CursorParam is the query parameter carrying the pagination cursor.
const (
	CursorParam       = "cursor"
	headerContentType = "Content-Type"
	defaultTimeout    = 30 * time.Second
	maxIdleConns      = 100
	idleConnTimeout   = 90 * time.Second
	maxResponseBytes  = 16 << 20
)

// ErrBaseURLRequired is returned by New when Config.BaseURL is empty.
var ErrBaseURLRequired = errors.New("client: base URL is required")

// Config configures a Client.
type Config struct {
	// Token returns the bearer token for a request, or "" to send none. It
	// receives the request context so a server can authenticate each outbound
	// call as the inbound caller. Optional.
	Token func(ctx context.Context) string
	// HTTP is the underlying client. When nil, a client with a cookie jar and
	// no timeout is used (deadlines come from the request context), so a
	// login-then-mint-token bootstrap flow works out of the box.
	HTTP *http.Client
	// BaseURL is the server origin, e.g. "https://api.example.com". Required.
	BaseURL string
	// BasePath is prefixed to every request path, e.g. "/api". Optional.
	BasePath string
}

// Client sends requests to one API.
type Client struct {
	cfg Config
}

// APIError is returned for any non-2xx response.
type APIError struct {
	// Fields holds per-field failures, from the envelope's errors map or a
	// problem's "errors" extension.
	Fields map[string]string
	// Problem is set when the server answered with application/problem+json.
	Problem *problem.Problem
	// Message is the envelope message, or the problem's detail (falling back to
	// its title).
	Message string
	Status  int
}

// New validates cfg and returns a Client.
func New(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" {
		return nil, ErrBaseURLRequired
	}
	if _, err := url.Parse(cfg.BaseURL); err != nil {
		return nil, fmt.Errorf("client: parse base URL: %w", err)
	}
	if cfg.HTTP == nil {
		jar, err := cookiejar.New(nil)
		if err != nil {
			return nil, fmt.Errorf("client: cookie jar: %w", err)
		}
		transport := &http.Transport{}
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			transport = base.Clone()
		}
		transport.MaxIdleConns = maxIdleConns
		transport.MaxIdleConnsPerHost = maxIdleConns
		transport.IdleConnTimeout = idleConnTimeout
		cfg.HTTP = &http.Client{Jar: jar, Transport: transport, Timeout: defaultTimeout}
	}

	return &Client{cfg: cfg}, nil
}

// Error implements error.
func (e *APIError) Error() string {
	return fmt.Sprintf("api: %d: %s", e.Status, e.Message)
}

// DebugString returns a fuller description than Error for debug mode: the
// public message plus any per-field failures. It satisfies mcpserver.DetailError,
// so a tool can show Error() to an agent by default and this when debugging.
func (e *APIError) DebugString() string {
	if len(e.Fields) == 0 {
		return e.Error()
	}

	return fmt.Sprintf("%s fields=%v", e.Error(), e.Fields)
}

// RequestOptions overrides per-request client behavior. The zero value uses
// the client's configured token and no extra headers.
type RequestOptions struct {
	// Headers are added to the request after the standard headers, so a caller
	// can send If-Match, Idempotency-Key or endpoint-specific headers. Nil is
	// a no-op; a header present here replaces the default of the same name.
	Headers http.Header
	// Token, when non-empty, replaces the token returned by Config.Token for
	// this request (for example a write token on a mutating call).
	Token string
}

// Send issues a request and returns the raw response; the caller closes the
// body. path must not contain a query string: url.JoinPath percent-encodes
// "?", so pass query separately. body, when non-nil, is sent as JSON.
func (c *Client) Send(
	ctx context.Context, method, path string, query url.Values, body any,
) (*http.Response, error) {
	return c.SendWith(ctx, method, path, query, body, RequestOptions{})
}

// SendWith is Send with per-request headers and an optional token override.
func (c *Client) SendWith(
	ctx context.Context, method, path string, query url.Values, body any, opts RequestOptions,
) (*http.Response, error) {
	raw, err := url.JoinPath(c.cfg.BaseURL, c.cfg.BasePath, path)
	if err != nil {
		return nil, fmt.Errorf("client: build url: %w", err)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("client: parse url: %w", err)
	}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}

	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("client: marshal request body: %w", err)
		}
		reader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), reader)
	if err != nil {
		return nil, fmt.Errorf("client: build request: %w", err)
	}
	if body != nil {
		req.Header.Set(headerContentType, "application/json")
	}
	token := opts.Token
	if token == "" && c.cfg.Token != nil {
		token = c.cfg.Token(ctx)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, values := range opts.Headers {
		req.Header.Del(name)
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}

	resp, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("client: %s %s: %w", method, path, err)
	}

	return resp, nil
}

// Decode reads resp into the envelope, closing the body. A non-2xx status
// becomes an *APIError, whether the body is the envelope or problem details.
// An empty 2xx body (for example 204) yields the zero envelope.
func Decode[T any](resp *http.Response) (rest.Response[T], error) {
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return rest.Response[T]{}, fmt.Errorf("client: read response: %w", err)
	}

	if resp.StatusCode >= http.StatusMultipleChoices {
		return rest.Response[T]{}, decodeError(resp, data)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return rest.Response[T]{Status: resp.StatusCode}, nil
	}

	var env rest.Response[T]
	if err := json.Unmarshal(data, &env); err != nil {
		return rest.Response[T]{}, fmt.Errorf("client: decode response: %w", err)
	}

	return env, nil
}

func decodeError(resp *http.Response, data []byte) *APIError {
	apiErr := &APIError{Status: resp.StatusCode}

	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get(headerContentType))
	if mediaType == problem.ContentType {
		var p problem.Problem
		if json.Unmarshal(data, &p) == nil {
			apiErr.Problem = &p
			apiErr.Message = p.Detail
			if apiErr.Message == "" {
				apiErr.Message = p.Title
			}
			apiErr.Fields = p.Fields()

			return apiErr
		}
	}

	var env rest.Response[json.RawMessage]
	if json.Unmarshal(data, &env) == nil {
		apiErr.Message = env.Message
		apiErr.Fields = env.Errors
	}

	return apiErr
}

// Do sends a request and decodes the envelope's data. The returned Meta is nil
// for non-list responses.
func Do[T any](
	ctx context.Context, c *Client, method, path string, query url.Values, body any,
) (T, *rest.Meta, error) {
	var zero T

	resp, err := c.Send( //nolint:bodyclose // Decode closes the body
		ctx, method, path, query, body,
	)
	if err != nil {
		return zero, nil, err
	}

	env, err := Decode[T](resp)
	if err != nil {
		return zero, nil, err
	}

	return env.Data, env.Meta, nil
}

// DoWith is Do with per-request headers and an optional token override.
func DoWith[T any](
	ctx context.Context, c *Client, method, path string, query url.Values, body any, opts RequestOptions,
) (T, *rest.Meta, error) {
	var zero T

	resp, err := c.SendWith( //nolint:bodyclose // Decode closes the body
		ctx, method, path, query, body, opts,
	)
	if err != nil {
		return zero, nil, err
	}

	env, err := Decode[T](resp)
	if err != nil {
		return zero, nil, err
	}

	return env.Data, env.Meta, nil
}

// PutWith sends a PUT with request options and returns the envelope's data.
func PutWith[T any](
	ctx context.Context, c *Client, path string, body any, opts RequestOptions,
) (T, error) {
	data, _, err := DoWith[T](ctx, c, http.MethodPut, path, nil, body, opts)

	return data, err
}

// Get sends a GET and returns the envelope's data.
func Get[T any](ctx context.Context, c *Client, path string, query url.Values) (T, error) {
	data, _, err := Do[T](ctx, c, http.MethodGet, path, query, nil)

	return data, err
}

// List sends a GET expecting a list envelope, returning the items and the
// pagination metadata.
func List[T any](
	ctx context.Context, c *Client, path string, query url.Values,
) ([]T, *rest.Meta, error) {
	return Do[[]T](ctx, c, http.MethodGet, path, query, nil)
}

// Post sends a POST with body and returns the envelope's data.
func Post[T any](ctx context.Context, c *Client, path string, body any) (T, error) {
	data, _, err := Do[T](ctx, c, http.MethodPost, path, nil, body)

	return data, err
}

// Put sends a PUT with body and returns the envelope's data.
func Put[T any](ctx context.Context, c *Client, path string, body any) (T, error) {
	data, _, err := Do[T](ctx, c, http.MethodPut, path, nil, body)

	return data, err
}

// Delete sends a DELETE and discards the envelope's data.
func Delete(ctx context.Context, c *Client, path string) error {
	_, _, err := Do[any](ctx, c, http.MethodDelete, path, nil, nil)

	return err
}

// Pages iterates a cursor-paginated list endpoint, yielding one page at a time
// until the server reports no further cursor. On error it yields the error and
// stops. q is not modified.
//
// Deprecated: no caller in the workspace iterates pages through this helper;
// call Do in a loop and follow Meta.NextCursor instead.
func Pages[T any](ctx context.Context, c *Client, path string, q url.Values) iter.Seq2[[]T, error] {
	return func(yield func([]T, error) bool) {
		query := url.Values{}
		for k, v := range q {
			query[k] = append([]string(nil), v...)
		}

		for {
			items, meta, err := Do[[]T](ctx, c, http.MethodGet, path, query, nil)
			if err != nil {
				yield(nil, err)

				return
			}
			if !yield(items, nil) {
				return
			}
			if meta == nil || meta.NextCursor == nil || *meta.NextCursor == "" {
				return
			}
			query.Set(CursorParam, *meta.NextCursor)
		}
	}
}
