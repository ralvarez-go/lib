package mcpkit

import (
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// ToolStatusSuccess marks a call that did what was asked.
	ToolStatusSuccess ToolStatus = "success"
	// ToolStatusError marks a call that failed.
	ToolStatusError ToolStatus = "error"
	// ToolStatusWarning marks a call that finished with a caveat.
	ToolStatusWarning ToolStatus = "warning"
)

// Layout of ToolOutput.String.
const (
	sectionSep       = "\n\n"
	msgPrefix        = " "
	statusBracketFmt = "[%s]"
	errListFmt       = "\n%d. %s"
)

// ToolStatus is the outcome recorded in a ToolOutput.
type ToolStatus string

// ToolOutput wraps a tool's own output with a status, a message and a list of
// errors, so every tool in a server answers in one shape. T supplies the text
// an agent reads through String; the struct itself is the structured output.
type ToolOutput[T fmt.Stringer] struct {
	Data    T          `json:"data,omitempty"    jsonschema:"Tool-specific output"`
	Status  ToolStatus `json:"status"            jsonschema:"Execution status (success, error, warning)"`
	Message string     `json:"message,omitempty" jsonschema:"Human-readable status or error message"`
	Errors  []string   `json:"errors,omitempty"  jsonschema:"Structured list of individual error messages"`
}

// String renders the output for an agent: "[status] message", the numbered
// errors, then Data's own text after a blank line.
func (t ToolOutput[T]) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, statusBracketFmt, t.Status)
	if t.Message != "" {
		b.WriteString(msgPrefix + t.Message)
	}
	for i, e := range t.Errors {
		fmt.Fprintf(&b, errListFmt, i+1, e)
	}
	if s := t.Data.String(); s != "" {
		b.WriteString(sectionSep)
		b.WriteString(s)
	}

	return b.String()
}

// ToolError builds the result of a failed tool call: IsError is set and the
// content is the rendered ToolOutput. Data is T's zero value, so T's String
// must cope with that. The trailing error is always nil; it is there so a
// handler can return the three values directly.
//
//nolint:unparam // the error slot mirrors the tool handler signature for direct return
func ToolError[T fmt.Stringer](msg string, errs ...string) (*mcp.CallToolResult, ToolOutput[T], error) {
	out := ToolOutput[T]{Status: ToolStatusError, Message: msg, Errors: errs}

	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: out.String()}},
		IsError: true,
	}, out, nil
}

// ToolSuccess builds the result of a successful tool call with data as its
// output. The trailing error is always nil, as for ToolError.
//
//nolint:unparam // the error slot mirrors the tool handler signature for direct return
func ToolSuccess[T fmt.Stringer](data T, msg string) (*mcp.CallToolResult, ToolOutput[T], error) {
	out := ToolOutput[T]{Status: ToolStatusSuccess, Message: msg, Data: data}

	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: out.String()}},
	}, out, nil
}
