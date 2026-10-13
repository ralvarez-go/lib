package mcpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ralvarezdev/corekit"

	"github.com/ralvarezdev/mcpkit/mcpserver"
)

// The schemas the tests register: a tool taking one integer and returning one.
const (
	argsSchema   = `{"type":"object","additionalProperties":false,"properties":{"n":{"type":"integer"}},"required":["n"]}`
	outputSchema = `{"type":"object","properties":{"n":{"type":"integer"}}}`
)

// connect builds a server, registers one tool through register and returns a
// client session over an in-memory transport.
func connect(
	t *testing.T,
	cfg mcpserver.Config,
	spec mcpserver.ToolSpec,
	h mcpserver.Handler,
) *mcp.ClientSession {
	t.Helper()

	srv := mcpserver.New(cfg)
	if err := srv.RegisterTool(spec, []byte(argsSchema), []byte(outputSchema), h); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	ctx := context.Background()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.SDK().Connect(ctx, serverTransport, nil)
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

	return clientSession
}

// call invokes the tool named double with n=2 and returns what an agent reads.
func call(t *testing.T, session *mcp.ClientSession) (*mcp.CallToolResult, error) {
	t.Helper()

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "double",
		Arguments: map[string]any{"n": 2},
	})
	if err != nil {
		return nil, fmt.Errorf("call tool: %w", err)
	}

	return res, nil
}

// text joins the text content of a result.
func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}

	return b.String()
}

// readOnly is the spec every read-only test registers.
var readOnly = mcpserver.ToolSpec{Name: "double", ReadOnly: true}

func TestRegisterToolSuccess(t *testing.T) {
	t.Parallel()

	session := connect(t, mcpserver.Config{}, readOnly,
		func(_ context.Context, args json.RawMessage) (any, error) {
			return map[string]any{"n": 2}, nil
		})

	res, err := call(t, session)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError || !strings.Contains(text(res), `"n":2`) {
		t.Errorf("isError=%v text=%q", res.IsError, text(res))
	}
}

func TestRegisterToolValidatesArguments(t *testing.T) {
	t.Parallel()

	session := connect(t, mcpserver.Config{}, readOnly,
		func(context.Context, json.RawMessage) (any, error) {
			return nil, errors.New("the handler ran with invalid arguments")
		})

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "double",
		Arguments: map[string]any{"n": "two"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError || !strings.Contains(text(res), "schema") {
		t.Errorf("isError=%v text=%q", res.IsError, text(res))
	}
}

func TestBackendErrorMapping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		want string
	}{
		{"not found", corekit.New(corekit.KindNotFound, errors.New("gone")), "Not found"},
		{"conflict", corekit.New(corekit.KindConflict, errors.New("dup")), "Already exists"},
		{"forbidden", corekit.New(corekit.KindForbidden, errors.New("ro")), "Not allowed"},
		{"unauthenticated", corekit.New(corekit.KindUnauthenticated, errors.New("bad token")), "access token"},
		{"unavailable", corekit.New(corekit.KindUnavailable, errors.New("down")), "unavailable"},
		{"precondition", corekit.New(corekit.KindPrecondition, errors.New("stale")), "changed since"},
		{"invalid", corekit.Invalid([]corekit.Issue{{
			Pointer: "/n", Code: "required", Message: "n is required", Severity: corekit.SeverityError,
		}}), "/n: n is required (required)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cause := tc.err
			session := connect(t, mcpserver.Config{MaxAttempts: 1}, readOnly,
				func(context.Context, json.RawMessage) (any, error) { return nil, cause })

			res, err := call(t, session)
			if err != nil {
				t.Fatalf("CallTool: %v", err)
			}
			if !res.IsError || !strings.Contains(text(res), tc.want) {
				t.Errorf("isError=%v text=%q, want %q", res.IsError, text(res), tc.want)
			}
		})
	}
}

func TestBackendErrorHidesInternals(t *testing.T) {
	t.Parallel()

	cause := errors.New("dial tcp 10.0.0.5:5432: refused")

	t.Run("public mode", func(t *testing.T) {
		t.Parallel()
		var logs strings.Builder
		session := connect(t, mcpserver.Config{Logger: slog.New(slog.NewTextHandler(&logs, nil)), MaxAttempts: 1},
			readOnly, func(context.Context, json.RawMessage) (any, error) { return nil, cause })

		res, err := call(t, session)
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if !res.IsError || strings.Contains(text(res), "10.0.0.5") {
			t.Errorf("text=%q leaks the cause", text(res))
		}
		if !strings.Contains(logs.String(), "refused") {
			t.Errorf("the cause was not logged: %q", logs.String())
		}
	})

	t.Run("debug mode", func(t *testing.T) {
		t.Parallel()
		session := connect(t, mcpserver.Config{Debug: true, MaxAttempts: 1},
			readOnly, func(context.Context, json.RawMessage) (any, error) { return nil, cause })

		res, err := call(t, session)
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if !strings.Contains(text(res), "10.0.0.5") {
			t.Errorf("text=%q, want the cause in debug mode", text(res))
		}
	})
}

func TestReadOnlyToolIsRetried(t *testing.T) {
	t.Parallel()

	attempts := 0
	unavailable := corekit.New(corekit.KindUnavailable, errors.New("down"))
	session := connect(t, mcpserver.Config{}, readOnly,
		func(_ context.Context, _ json.RawMessage) (any, error) {
			attempts++
			if attempts == 1 {
				return nil, unavailable //nolint:wrapcheck // the typed core error is what the mapper reads
			}

			return map[string]any{"n": 2}, nil
		})

	res, err := call(t, session)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("text=%q, want a success after the retry", text(res))
	}
	if attempts != 2 {
		t.Errorf("attempts = %d, want 2", attempts)
	}
}

func TestWriteToolIsNotRetried(t *testing.T) {
	t.Parallel()

	attempts := 0
	unavailable := corekit.New(corekit.KindUnavailable, errors.New("down"))
	spec := mcpserver.ToolSpec{Name: "double", Destructive: true}
	session := connect(t, mcpserver.Config{}, spec,
		func(_ context.Context, _ json.RawMessage) (any, error) {
			attempts++

			return nil, unavailable //nolint:wrapcheck // the typed core error is what the mapper reads
		})

	res, err := call(t, session)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Errorf("text=%q, want a failure", text(res))
	}
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1 (a write is not retried)", attempts)
	}
}
