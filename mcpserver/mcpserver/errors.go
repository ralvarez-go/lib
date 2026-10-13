package mcpserver

import (
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ralvarezdev/corekit"

	"github.com/ralvarezdev/mcpkit"
)

// Messages is the public text one failed tool call returns per corekit kind.
// The zero value is filled from DefaultMessages field by field, so a Config may
// reword only the kinds it wants to.
type Messages struct {
	// Invalid replaces the text of a KindInvalid failure's findings header.
	Invalid string
	// NotFound replaces the KindNotFound text.
	NotFound string
	// Conflict replaces the KindConflict text.
	Conflict string
	// Forbidden replaces the KindForbidden text.
	Forbidden string
	// Unauthenticated replaces the KindUnauthenticated text.
	Unauthenticated string
	// Unavailable replaces the KindUnavailable text.
	Unavailable string
	// Precondition replaces the KindPrecondition text.
	Precondition string
}

// DefaultMessages is the text a fresh server uses.
func DefaultMessages() Messages {
	return Messages{
		Invalid:         "Rejected: the arguments are not valid.",
		NotFound:        "Not found: nothing is stored for that id or date.",
		Conflict:        "Already exists: that value is taken.",
		Forbidden:       "Not allowed: the record is read-only.",
		Unauthenticated: "The backend rejected the access token; it may have been revoked or expired.",
		Unavailable:     "The backend is unavailable right now; try again shortly.",
		Precondition:    "The resource changed since it was read; reload it and retry.",
	}
}

// withDefaults returns m with every empty field replaced by its DefaultMessages
// text.
func (m Messages) withDefaults() Messages {
	d := DefaultMessages()
	if m.Invalid == "" {
		m.Invalid = d.Invalid
	}
	if m.NotFound == "" {
		m.NotFound = d.NotFound
	}
	if m.Conflict == "" {
		m.Conflict = d.Conflict
	}
	if m.Forbidden == "" {
		m.Forbidden = d.Forbidden
	}
	if m.Unauthenticated == "" {
		m.Unauthenticated = d.Unauthenticated
	}
	if m.Unavailable == "" {
		m.Unavailable = d.Unavailable
	}
	if m.Precondition == "" {
		m.Precondition = d.Precondition
	}

	return m
}

// backendError turns a typed corekit error into the result the model may read.
// It is this transport's single mapping of the backend's error kinds; an
// unclassified error becomes the generic failure, whose cause stays in the log.
func (s *Server) backendError(name string, err error) *mcp.CallToolResult {
	kind, ok := corekit.KindOf(err)
	if !ok {
		return s.failure(name, err)
	}

	switch kind {
	case corekit.KindInvalid:
		return toolError(s.rejectionText(err))
	case corekit.KindNotFound:
		return toolError(s.messages.NotFound)
	case corekit.KindConflict:
		return toolError(s.messages.Conflict)
	case corekit.KindForbidden:
		return toolError(s.messages.Forbidden)
	case corekit.KindUnauthenticated:
		return toolError(s.messages.Unauthenticated)
	case corekit.KindUnavailable:
		return toolError(s.messages.Unavailable)
	case corekit.KindPrecondition:
		return toolError(s.messages.Precondition)
	case corekit.KindUnknown:
		return s.failure(name, err)
	default:
		return s.failure(name, err)
	}
}

// rejectionText lists the error-severity findings of a rejected call, as the
// field violations an agent can fix.
func (s *Server) rejectionText(err error) string {
	issues := corekit.IssuesOf(err)
	lines := make([]string, 0, len(issues))

	for _, issue := range issues {
		if issue.Severity != corekit.SeverityError {
			continue
		}
		pointer := issue.Pointer
		if pointer == "" {
			pointer = "(the arguments as a whole)"
		}
		lines = append(lines, fmt.Sprintf("- %s: %s (%s)", pointer, issue.Message, issue.Code))
	}
	if len(lines) == 0 {
		return s.messages.Invalid
	}

	return "Rejected, fix these and retry (the field is a JSON Pointer into the arguments):\n" +
		strings.Join(lines, "\n")
}

// failure is the generic tool error for a fault the model cannot fix: the cause
// goes to the log and, only when debugging, into the message.
func (s *Server) failure(name string, err error) *mcp.CallToolResult {
	message := mcpkit.ErrorMsg{Public: "The backend failed to handle " + name + "."}
	s.log.Warn("tool error", "tool", name, "cause", err)

	return toolError(message.Get(s.debug, err))
}

// toolError is a tool result the model can read and act on.
func toolError(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: message}}}
}
