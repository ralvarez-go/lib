package mcpserver

import (
	"errors"
	"fmt"
	"log/slog"
)

// defaultDebugFormat renders a debug message: the public text, then the cause.
const defaultDebugFormat = "%s: %v"

// DetailError is an error that carries a message safe to show an agent plus a
// longer debug string. An HTTP client error type implements it so ErrorMsg.Get
// can hand the agent the server's own message, while method, path and status
// stay in debug mode.
type DetailError interface {
	error
	// DebugString is the full description, for debug mode only.
	DebugString() string
}

// ErrorMsg is an error message for a tool result that is safe to show an agent
// by default and richer when debugging.
type ErrorMsg struct {
	// Public is the static text shown to the agent.
	Public string
	// Debug is an optional fmt format, given (Public, err), used in debug mode.
	// Empty means "%s: %v".
	Debug string
}

// Get returns the message for err in the given mode.
//
// A nil err gives Public. An err that is (or wraps) a DetailError gives its
// Error() in public mode, which is the server's own detail message, and its
// DebugString() in debug mode. Any other err gives Public in public mode, so
// internals never reach the agent, and the formatted Debug text in debug mode.
func (em ErrorMsg) Get(debug bool, err error) string {
	if err == nil {
		return em.Public
	}
	if de, ok := errors.AsType[DetailError](err); ok {
		if debug {
			return de.DebugString()
		}

		return de.Error()
	}
	if !debug {
		return em.Public
	}
	format := em.Debug
	if format == "" {
		format = defaultDebugFormat
	}

	return fmt.Sprintf(format, em.Public, err)
}

// ToolError adapts err for return from an mcp.ToolHandlerFor. The SDK turns a
// returned error into a tool result with IsError set and the error's text as
// the content the agent reads (CallToolResult.SetError uses err.Error()), so
// returning err raw leaks internals to the agent. ToolError logs the cause
// through logger and returns an error whose text is the agent-safe public
// message, keeping the tool result the model sees clean.
//
// A nil err returns nil. A nil logger drops the cause without logging; pass
// one to keep it server-side.
func (em ErrorMsg) ToolError(logger *slog.Logger, err error) error {
	if err == nil {
		return nil
	}
	if logger != nil {
		logger.Warn("tool error", "public", em.Public, "cause", err)
	}

	return errors.New(em.Get(false, err))
}
