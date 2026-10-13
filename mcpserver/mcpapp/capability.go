package mcpapp

import "github.com/modelcontextprotocol/go-sdk/mcp"

// AddUIExtension advertises the MCP Apps UI extension on caps, listing the MIME
// types the server serves (usually ResourceMIMEType). An empty list still
// advertises support.
func AddUIExtension(caps *mcp.ServerCapabilities, mimeTypes ...string) {
	settings := map[string]any{}
	if len(mimeTypes) > 0 {
		settings[keyMimeTypes] = mimeTypes
	}
	caps.AddExtension(UIExtension, settings)
}

// HasUI reports whether caps advertises the MCP Apps UI extension.
func HasUI(caps *mcp.ServerCapabilities) bool {
	if caps == nil {
		return false
	}
	_, ok := caps.Extensions[UIExtension]

	return ok
}
