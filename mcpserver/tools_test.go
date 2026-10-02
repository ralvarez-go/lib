package mcpkit_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/ralvarezdev/mcpkit"
)

// httpFailureError is an error that implements mcpkit.DetailError, as an HTTP
// client's error type would.
type httpFailureError struct{ detail, debug string }

func (e httpFailureError) Error() string       { return e.detail }
func (e httpFailureError) DebugString() string { return e.debug }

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

func TestErrorMsg_ToolError(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	plain := errors.New("dial tcp 10.0.0.5:5432: refused")
	detail := httpFailureError{detail: "no such runtime", debug: "GET /runtimes/9 -> 404: no such runtime"}

	if got := (mcpkit.ErrorMsg{Public: "failed."}).ToolError(logger, nil); got != nil {
		t.Errorf("nil err: ToolError = %v, want nil", got)
	}

	got := (mcpkit.ErrorMsg{Public: "failed."}).ToolError(logger, plain)
	if got == nil || got.Error() != "failed." {
		t.Errorf("ToolError = %v, want the public text only", got)
	}
	if !strings.Contains(buf.String(), "refused") {
		t.Errorf("log = %q, want the cause logged server-side", buf.String())
	}

	got = (mcpkit.ErrorMsg{Public: "failed."}).ToolError(nil, detail)
	if got == nil || got.Error() != "no such runtime" {
		t.Errorf("ToolError = %v, want a DetailError's own message", got)
	}
}
