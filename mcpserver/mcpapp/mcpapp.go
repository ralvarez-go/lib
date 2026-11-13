// Package mcpapp holds the thin helpers an MCP server needs to expose an MCP
// App: the UI-extension capability, the ui:// resource MIME type, the typed
// _meta.ui.* metadata for tools and resources, and the registration wrappers.
//
// The MIME type and the _meta.ui.* keys are a draft (2026-01-26). The go-sdk
// versions only the core protocol, so this package pins the draft shape and
// tests it; expect a breaking change before the extension is final.
//
// Every UI tool must still return meaningful text content: correctness never
// depends on the host supporting MCP Apps. The host (Claude, VS Code, goose)
// and the browser view live outside this module; only the server side is Go.
package mcpapp

// The draft MCP Apps constants.
const (
	// ResourceMIMEType is the MIME type of an MCP App's UI resource.
	ResourceMIMEType = "text/html;profile=mcp-app"
	// UIExtension is the server-capability identifier of the MCP Apps UI
	// extension.
	UIExtension = "io.modelcontextprotocol/ui"

	// keyMimeTypes is the extension-settings key listing the served MIME types.
	keyMimeTypes = "mimeTypes"

	// keyUI is the key of the _meta.ui object.
	keyUI = "ui"
)
