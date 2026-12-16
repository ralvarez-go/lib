package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.ralva.dev/lib/errkind"
	"go.ralva.dev/lib/resilience/retry"
)

// ToolSpec is the static description of one tool: what the agent reads in
// tools/list and the hints a client gates its confirmations on.
type ToolSpec struct {
	// Name is the tool name the agent calls; it must be unique on the server.
	Name string
	// Title is the human label a client shows.
	Title string
	// Description is the text the model reads; say there when not to call it.
	Description string
	// ReadOnly reports that the tool only reads. Only a read-only tool is
	// retried, because a retry of a write could duplicate it.
	ReadOnly bool
	// Destructive reports that the tool deletes or replaces stored data.
	Destructive bool
	// Idempotent reports that repeating the call has the same effect.
	Idempotent bool
}

// Handler runs one tool call with the arguments already validated against the
// tool's argument schema. It returns the value to render as structured content,
// or a errkind typed error the server maps for the agent.
type Handler func(ctx context.Context, args json.RawMessage) (any, error)

// Config configures New.
type Config struct {
	// Logger receives the cause of a failure the model is not shown. Nil means
	// slog.Default().
	Logger *slog.Logger
	// Messages overrides the public text of a failed call per kind; an empty
	// field keeps DefaultMessages.
	Messages Messages
	// Name is the implementation name advertised, for example "finance-mcp".
	Name string
	// Title is the human-readable implementation title advertised; empty omits it.
	Title string
	// Version is the implementation version advertised; empty means
	// DefaultVersion.
	Version string
	// Instructions is the optional server-level guidance sent at initialize.
	Instructions string
	// ToolsTTL is how long a client may reuse a tools/list result. Zero means
	// DefaultToolsTTL; a negative value sends no cache hint.
	ToolsTTL time.Duration
	// ReadTimeout and WriteTimeout bound one backend call; zero means
	// DefaultReadTimeout and DefaultWriteTimeout. Tests shorten them.
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	// MaxAttempts bounds a read-only retry, the first try included. Zero means
	// DefaultMaxAttempts.
	MaxAttempts int
	// Debug returns the cause to the agent. Never enable it on a shared
	// deployment.
	Debug bool
}

// Server is an MCP server over a backend port: every tool is registered from
// its JSON Schemas, its error is mapped once here, and a read-only call is
// retried when the backend is unavailable. The type mirrors the RESTServer and
// GRPCServer of the other transports.
type Server struct {
	server       *mcp.Server
	log          *slog.Logger
	messages     Messages
	readTimeout  time.Duration
	writeTimeout time.Duration
	toolsTTL     time.Duration
	maxAttempts  int
	debug        bool
}

// The defaults a zero Config falls back to.
const (
	// DefaultVersion is advertised when Config.Version is empty.
	DefaultVersion = "0.1.0"
	// DefaultToolsTTL is how long a client may reuse a tools/list result. The
	// tools are compiled into the binary and change only with a deploy.
	DefaultToolsTTL = 5 * time.Minute
	// DefaultReadTimeout bounds one read-only backend call.
	DefaultReadTimeout = 10 * time.Second
	// DefaultWriteTimeout bounds one backend call that writes.
	DefaultWriteTimeout = 20 * time.Second
	// DefaultMaxAttempts bounds a read-only retry, the first try included.
	DefaultMaxAttempts = 3
)

// New builds the server: the recover middleware is installed and the tools/list
// result is made cacheable. Register the tools with RegisterTool, then hand
// SDK to the HTTP layer.
func New(cfg Config) *Server {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	ttl := cfg.ToolsTTL
	if ttl == 0 {
		ttl = DefaultToolsTTL
	}
	attempts := cfg.MaxAttempts
	if attempts <= 0 {
		attempts = DefaultMaxAttempts
	}
	server := mcp.NewServer(
		&mcp.Implementation{Name: cfg.Name, Title: cfg.Title, Version: advertisedVersion(cfg.Version)},
		&mcp.ServerOptions{Instructions: cfg.Instructions, SetCacheable: ToolListCacheable(ttl)},
	)
	server.AddReceivingMiddleware(RecoverWith(RecoverConfig{Logger: logger}))

	return &Server{
		server:       server,
		log:          logger,
		messages:     cfg.Messages.withDefaults(),
		readTimeout:  cfg.ReadTimeout,
		writeTimeout: cfg.WriteTimeout,
		toolsTTL:     ttl,
		maxAttempts:  attempts,
		debug:        cfg.Debug,
	}
}

// SDK returns the underlying go-sdk server, for the HTTP layer to mount.
func (s *Server) SDK() *mcp.Server { return s.server }

// RegisterTool registers one tool: its argument schema validates every call,
// its output schema is advertised to the agent, and h drives the backend.
func (s *Server) RegisterTool(spec ToolSpec, argsSchema, outputSchema json.RawMessage, h Handler) error {
	resolved, err := resolveArgs(spec.Name, argsSchema)
	if err != nil {
		return err
	}
	output, err := outputObject(spec.Name, outputSchema)
	if err != nil {
		return err
	}
	s.server.AddTool(&mcp.Tool{
		Name:         spec.Name,
		Title:        spec.Title,
		Description:  spec.Description,
		InputSchema:  argsSchema,
		OutputSchema: output,
		Annotations:  annotations(spec),
	}, s.handler(spec, resolved, h))

	return nil
}

// ToolListCacheable returns the SetCacheable callback for an SDK server that
// wants the tools/list result reused for ttl. Zero means DefaultToolsTTL; a
// negative value returns nil (no hint), which leaves results as the SDK
// produces them. Only tools/list is marked cacheable; tool results keep the
// SDK defaults.
func ToolListCacheable(ttl time.Duration) func(context.Context, mcp.Request, *mcp.Cacheable) {
	if ttl == 0 {
		ttl = DefaultToolsTTL
	}
	if ttl < 0 {
		return nil
	}

	return func(_ context.Context, req mcp.Request, c *mcp.Cacheable) {
		if _, ok := req.GetParams().(*mcp.ListToolsParams); !ok {
			return
		}
		c.TTLMs = int(ttl.Milliseconds())
		c.CacheScope = "public"
	}
}

// annotations sets the hints explicitly: the SDK's defaults assume the worst.
func annotations(spec ToolSpec) *mcp.ToolAnnotations {
	destructive := spec.Destructive
	open := false

	return &mcp.ToolAnnotations{
		Title:           spec.Title,
		ReadOnlyHint:    spec.ReadOnly,
		DestructiveHint: &destructive,
		IdempotentHint:  spec.ReadOnly || spec.Idempotent,
		OpenWorldHint:   &open,
	}
}

// handler validates the arguments, invokes the tool and renders the result. A
// returned error never reaches the client raw: it is mapped to a tool result
// the model can read.
func (s *Server) handler(spec ToolSpec, resolved *jsonschema.Resolved, h Handler) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := validate(resolved, req.Params.Arguments); err != nil {
			return toolError(err.Error()), nil
		}
		out, err := s.invoke(ctx, spec, h, req.Params.Arguments)
		if err != nil {
			return s.backendError(spec.Name, err), nil
		}
		text, err := json.Marshal(out)
		if err != nil {
			return s.failure(spec.Name, fmt.Errorf("encode result: %w", err)), nil
		}

		return &mcp.CallToolResult{
			Content:           []mcp.Content{&mcp.TextContent{Text: string(text)}},
			StructuredContent: out,
		}, nil
	}
}

// invoke calls the backend under a per-kind deadline. A read-only tool is
// retried while the failure is one errkind marks retryable; a write is not,
// because a retry could duplicate it.
func (s *Server) invoke(ctx context.Context, spec ToolSpec, h Handler, args json.RawMessage) (any, error) {
	timeout := s.writeTimeout
	if timeout == 0 {
		timeout = DefaultWriteTimeout
	}
	if spec.ReadOnly {
		timeout = s.readTimeout
		if timeout == 0 {
			timeout = DefaultReadTimeout
		}
	}
	call := func(ctx context.Context) (any, error) {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		return h(ctx, args)
	}

	if !spec.ReadOnly {
		return call(ctx)
	}

	var out any
	err := retry.DoErr(ctx, retry.Policy{
		MaxAttempts: s.maxAttempts,
		Retryable: func(err error) bool {
			kind, ok := errkind.KindOf(err)

			return ok && kind.Retryable()
		},
	}, func(ctx context.Context, _ int) error {
		var callErr error
		out, callErr = call(ctx)

		return callErr
	})
	if failed, ok := errors.AsType[*retry.Error](err); ok {
		return nil, failed.Err
	}

	//nolint:nilnil,wrapcheck // out carries the result; a retry error reaches the mapper as is
	return out, err
}

// validate checks the call's arguments against the tool's argument schema.
func validate(resolved *jsonschema.Resolved, raw json.RawMessage) error {
	args := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return errors.New("the arguments are not a JSON object")
		}
	}
	if err := resolved.Validate(args); err != nil {
		return errors.New("the arguments do not match the tool's schema: " + err.Error())
	}

	return nil
}

// resolveArgs parses and resolves a tool's argument schema, so every call can
// be validated against it.
func resolveArgs(name string, raw json.RawMessage) (*jsonschema.Resolved, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("mcpserver: tool %s has no argument schema", name)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, fmt.Errorf("mcpserver: parse argument schema of %s: %w", name, err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil, fmt.Errorf("mcpserver: resolve argument schema of %s: %w", name, err)
	}

	return resolved, nil
}

// outputObject parses a tool's output schema, or nil when it declares none.
func outputObject(name string, raw json.RawMessage) (map[string]any, error) {
	if len(raw) == 0 {
		//nolint:nilnil // a tool that declares no output schema advertises none
		return nil, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("mcpserver: parse output schema of %s: %w", name, err)
	}

	return out, nil
}

// advertisedVersion is v, or DefaultVersion when the build stamped none.
func advertisedVersion(v string) string {
	if v == "" {
		return DefaultVersion
	}

	return v
}
