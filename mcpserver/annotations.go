package mcpserver

import "github.com/modelcontextprotocol/go-sdk/mcp"

// ReadOnlyAnnotations returns the explicit hints for a tool that only reads:
// read-only, non-destructive, idempotent, and openWorld when it reaches
// outside the server. The SDK defaults assume the worst, so the hints are set
// explicitly.
func ReadOnlyAnnotations(title string, openWorld bool) *mcp.ToolAnnotations {
	no := false

	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    true,
		DestructiveHint: &no,
		IdempotentHint:  true,
		OpenWorldHint:   &openWorld,
	}
}

// WriteAnnotations returns the explicit hints for a tool that mutates state.
// destructive, idempotent and openWorld become the corresponding hints; a
// non-destructive write should pass destructive=false so a client does not
// assume data loss.
func WriteAnnotations(title string, destructive, idempotent, openWorld bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    false,
		DestructiveHint: &destructive,
		IdempotentHint:  idempotent,
		OpenWorldHint:   &openWorld,
	}
}
