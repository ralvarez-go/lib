package mcpkit_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ralvarezdev/mcpkit"
)

type toolIn struct {
	N int `json:"n"`
}

type toolOut struct {
	Doubled int `json:"doubled"`
}

// callTool registers h on a fresh server through register and calls it over an
// in-memory transport, returning what an agent would see.
func callTool(
	t *testing.T,
	register func(*mcp.Server, mcp.ToolHandlerFor[toolIn, toolOut]),
	h mcp.ToolHandlerFor[toolIn, toolOut],
) (*mcp.CallToolResult, error) {
	t.Helper()

	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	register(server, h)

	ctx := context.Background()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	res, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "double", Arguments: map[string]any{"n": 2}})
	if err != nil {
		return nil, fmt.Errorf("call tool: %w", err)
	}

	return res, nil
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}

	return b.String()
}

func failing(err error) mcp.ToolHandlerFor[toolIn, toolOut] {
	return func(context.Context, *mcp.CallToolRequest, toolIn) (*mcp.CallToolResult, toolOut, error) {
		return nil, toolOut{}, err
	}
}

func TestAddToolKeepsInternalsFromTheAgent(t *testing.T) {
	t.Parallel()

	cause := errors.New("open /srv/secret/credentials.json: permission denied")

	t.Run("the SDK alone leaks the cause", func(t *testing.T) {
		t.Parallel()
		// This is the failure AddTool exists to prevent; if the SDK ever stops
		// leaking, this test says the wrapper is no longer needed.
		res, err := callTool(t, func(s *mcp.Server, h mcp.ToolHandlerFor[toolIn, toolOut]) {
			mcp.AddTool(s, &mcp.Tool{Name: "double"}, h)
		}, failing(cause))
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if !strings.Contains(text(res), "credentials.json") {
			t.Fatalf("expected the SDK to expose the cause, got %q", text(res))
		}
	})

	register := func(cfg mcpkit.ToolConfig) func(*mcp.Server, mcp.ToolHandlerFor[toolIn, toolOut]) {
		return func(s *mcp.Server, h mcp.ToolHandlerFor[toolIn, toolOut]) {
			mcpkit.AddTool(s, cfg, &mcp.Tool{Name: "double"}, h)
		}
	}

	t.Run("a plain error becomes the static text and is logged", func(t *testing.T) {
		t.Parallel()
		var logs bytes.Buffer
		cfg := mcpkit.ToolConfig{Logger: slog.New(slog.NewTextHandler(&logs, nil))}

		res, err := callTool(t, register(cfg), failing(cause))
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if !res.IsError || text(res) != "double failed" {
			t.Errorf("IsError=%v text=%q, want true and %q", res.IsError, text(res), "double failed")
		}
		if !strings.Contains(logs.String(), "credentials.json") {
			t.Errorf("the cause was not logged server side: %q", logs.String())
		}
	})

	t.Run("a DetailError keeps its own message, debug adds the detail", func(t *testing.T) {
		t.Parallel()
		detail := httpFailureError{detail: "no such runtime", debug: "GET /runtimes/9 -> 404"}

		res, err := callTool(t, register(mcpkit.ToolConfig{}), failing(detail))
		if err != nil || text(res) != "no such runtime" {
			t.Errorf("public: err=%v text=%q", err, text(res))
		}
		res, err = callTool(t, register(mcpkit.ToolConfig{Debug: true}), failing(detail))
		if err != nil || text(res) != "GET /runtimes/9 -> 404" {
			t.Errorf("debug: err=%v text=%q", err, text(res))
		}
	})

	t.Run("debug shows the cause of a plain error", func(t *testing.T) {
		t.Parallel()
		res, err := callTool(t, register(mcpkit.ToolConfig{Debug: true}), failing(cause))
		if err != nil || !strings.Contains(text(res), "credentials.json") {
			t.Errorf("err=%v text=%q", err, text(res))
		}
	})

	t.Run("a JSON-RPC error stays a protocol error", func(t *testing.T) {
		t.Parallel()
		wire := &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "bad params"}

		_, err := callTool(t, register(mcpkit.ToolConfig{}), failing(wire))
		if err == nil || !strings.Contains(err.Error(), "bad params") {
			t.Errorf("err = %v, want the protocol error", err)
		}
	})

	t.Run("a success is untouched", func(t *testing.T) {
		t.Parallel()
		ok := func(_ context.Context, _ *mcp.CallToolRequest, in toolIn) (*mcp.CallToolResult, toolOut, error) {
			return nil, toolOut{Doubled: in.N * 2}, nil
		}

		res, err := callTool(t, register(mcpkit.ToolConfig{}), ok)
		if err != nil || res.IsError {
			t.Fatalf("err=%v isError=%v", err, res.IsError)
		}
		if !strings.Contains(text(res), `"doubled":4`) {
			t.Errorf("text = %q, want the typed output", text(res))
		}
	})
}
