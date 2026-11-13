package mcpserver

import (
	"context"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ToolConfig configures AddTool and SafeHandler.
type ToolConfig struct {
	// Logger receives the cause of a failed tool call, server side. Nil drops it.
	Logger *slog.Logger
	// Debug returns the cause to the agent instead of the static public text.
	// Never enable it on a shared deployment.
	Debug bool
}

// safeError is an error whose text is exactly the message.
type safeError string

func (e safeError) Error() string { return string(e) }

// AddTool registers h on s like mcp.AddTool, with its errors made agent-safe.
//
// The SDK turns a tool handler's returned error into a result with IsError set
// and the error's own text as the content the agent reads, so a handler that
// returns an I/O or driver error shows its path or address to the model. A
// receiving middleware cannot fix that: by the time it runs the error is
// already inside the result. AddTool wraps the handler instead (see
// SafeHandler), so every tool registered through it is covered whatever the
// handler returns.
func AddTool[In, Out any](s *mcp.Server, cfg ToolConfig, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	mcp.AddTool(s, t, SafeHandler(cfg, t.Name, h))
}

// SafeHandler wraps h so that a returned error reaches the agent as text that is
// safe to show: "<tool> failed", or, for an error that is (or wraps) a
// DetailError, its own message. The cause is logged to cfg.Logger. With
// cfg.Debug the agent sees the cause too.
//
// A *jsonrpc.Error is returned as is, because the SDK reports it as a protocol
// error and not as a tool result. A nil error and the handler's result are
// untouched.
func SafeHandler[In, Out any](
	cfg ToolConfig, name string, h mcp.ToolHandlerFor[In, Out],
) mcp.ToolHandlerFor[In, Out] {
	public := ErrorMsg{Public: name + " failed"}

	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		res, out, err := h(ctx, req, in)
		if err == nil {
			return res, out, nil
		}
		if wire, ok := err.(*jsonrpc.Error); ok { //nolint:errorlint // the SDK matches this exact type, not a wrapped one
			return res, out, wire
		}
		if cfg.Logger != nil {
			cfg.Logger.WarnContext(ctx, "tool error", "tool", name, "cause", err)
		}

		return res, out, safeError(public.Get(cfg.Debug, err))
	}
}
