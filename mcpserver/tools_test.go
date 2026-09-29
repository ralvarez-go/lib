package mcpkit_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ralvarezdev/mcpkit"
)

// httpFailureError is an error that implements mcpkit.DetailError, as an HTTP
// client's error type would.
type httpFailureError struct{ detail, debug string }

// engines is a tool output whose String is meaningful for the zero value.
type engines struct{ Names []string }

func (e httpFailureError) Error() string       { return e.detail }
func (e httpFailureError) DebugString() string { return e.debug }
func (e engines) String() string               { return strings.Join(e.Names, ", ") }

func TestErrorMsg_Get(t *testing.T) {
	t.Parallel()

	plain := errors.New("dial tcp 10.0.0.5:5432: refused")
	detail := httpFailureError{detail: "no such runtime", debug: "GET /runtimes/9 -> 404: no such runtime"}
	tests := []struct {
		msg   mcpkit.ErrorMsg
		err   error
		name  string
		want  string
		debug bool
	}{
		{mcpkit.ErrorMsg{Public: "failed."}, nil, "nil error is the public text", "failed.", true},
		{mcpkit.ErrorMsg{Public: "failed."}, plain, "public mode hides the cause", "failed.", false},
		{
			mcpkit.ErrorMsg{Public: "failed."},
			plain,
			"debug mode appends the cause",
			"failed.: dial tcp 10.0.0.5:5432: refused",
			true,
		},
		{
			mcpkit.ErrorMsg{Public: "failed", Debug: "%s (%v)"},
			plain,
			"custom debug format",
			"failed (dial tcp 10.0.0.5:5432: refused)",
			true,
		},
		{
			mcpkit.ErrorMsg{Public: "failed."},
			detail,
			"detail error, public mode gives the server message",
			"no such runtime",
			false,
		},
		{
			mcpkit.ErrorMsg{Public: "failed."},
			detail,
			"detail error, debug mode gives the debug string",
			detail.debug,
			true,
		},
		{
			mcpkit.ErrorMsg{Public: "failed."},
			fmt.Errorf("call: %w", detail),
			"wrapped detail error is found",
			"no such runtime",
			false,
		},
	}
	for _, tc := range tests {
		if got := tc.msg.Get(tc.debug, tc.err); got != tc.want {
			t.Errorf("%s: Get = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestToolSuccess(t *testing.T) {
	t.Parallel()

	res, out, err := mcpkit.ToolSuccess(engines{Names: []string{"a", "b"}}, "listed")
	if err != nil || res.IsError {
		t.Fatalf("err = %v, IsError = %v", err, res.IsError)
	}
	if out.Status != mcpkit.ToolStatusSuccess || out.Message != "listed" || len(out.Data.Names) != 2 {
		t.Fatalf("out = %+v", out)
	}
	want := "[success] listed\n\na, b"
	if got := res.Content[0].(*mcp.TextContent).Text; got != want { //nolint:forcetypeassert // the helper always builds TextContent
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestToolError(t *testing.T) {
	t.Parallel()

	res, out, err := mcpkit.ToolError[engines]("could not list", "first", "second")
	if err != nil || !res.IsError {
		t.Fatalf("err = %v, IsError = %v", err, res.IsError)
	}
	if out.Status != mcpkit.ToolStatusError || len(out.Errors) != 2 || len(out.Data.Names) != 0 {
		t.Fatalf("out = %+v", out)
	}
	want := "[error] could not list\n1. first\n2. second"
	if got := res.Content[0].(*mcp.TextContent).Text; got != want { //nolint:forcetypeassert // the helper always builds TextContent
		t.Fatalf("text = %q, want %q", got, want)
	}
}
