// Package mcpapp holds the thin helpers an MCP server needs to expose an MCP
// App: the UI-extension capability, the ui:// resource MIME type, the typed
// _meta.ui.* metadata for tools and resources, and the registration wrappers.
//
// The MIME type and the _meta.ui.* keys are a draft (2026-01-26). The go-sdk
// versions only the core protocol, so this package pins the draft shape and
// tests it; expect a breaking change before the extension is final.
//
// Every UI tool must still return meaningful text content: correctness never
// depends on the host supporting MCP Apps.
package mcpapp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ralvarezdev/mcpkit"
)

// The draft MCP Apps constants.
const (
	// ResourceMIMEType is the MIME type of an MCP App's UI resource.
	ResourceMIMEType = "text/html;profile=mcp-app"
	// UIExtension is the server-capability identifier of the MCP Apps UI
	// extension.
	UIExtension = "io.modelcontextprotocol/ui"
	// VisibilityApp marks a tool the app UI may call but the model may not.
	VisibilityApp = "app"

	// metaUI is the key of the _meta.ui object.
	metaUI = "ui"
)

// ToolUI is a tool's _meta.ui: the UI resource its result renders with, and
// where the tool is visible.
type ToolUI struct {
	// ResourceURI is the ui:// resource serving the tool's UI.
	ResourceURI string `json:"resourceUri"`
	// Visibility restricts where the tool appears; empty means the model and
	// the app.
	Visibility []string `json:"visibility,omitempty"`
}

// CSP is the MCP Apps content-security policy of a UI resource: the origins the
// app may reach. An empty list falls back to the host's restrictive default, so
// an app that calls a backend must declare its connectDomains, localhost
// included during development.
type CSP struct {
	ConnectDomains  []string `json:"connectDomains,omitempty"`
	ResourceDomains []string `json:"resourceDomains,omitempty"`
	FrameDomains    []string `json:"frameDomains,omitempty"`
	BaseURIDomains  []string `json:"baseUriDomains,omitempty"`
}

// ResourceUI is a UI resource's _meta.ui: its CSP, permissions and border
// preference.
type ResourceUI struct {
	CSP           *CSP     `json:"csp,omitempty"`
	PrefersBorder *bool    `json:"prefersBorder,omitempty"`
	Domain        string   `json:"domain,omitempty"`
	Permissions   []string `json:"permissions,omitempty"`
}

// AddUIExtension advertises the MCP Apps UI extension on caps, listing the MIME
// types the server serves (usually ResourceMIMEType). An empty list still
// advertises support.
func AddUIExtension(caps *mcp.ServerCapabilities, mimeTypes ...string) {
	settings := map[string]any{}
	if len(mimeTypes) > 0 {
		settings["mimeTypes"] = mimeTypes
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

// ToolUIOf returns the tool's _meta.ui, and whether it carries one.
func ToolUIOf(t *mcp.Tool) (ToolUI, bool) { return readUI[ToolUI](t.Meta) }

// ResourceUIOf returns the resource's _meta.ui, and whether it carries one.
func ResourceUIOf(r *mcp.Resource) (ResourceUI, bool) { return readUI[ResourceUI](r.Meta) }

// AddAppTool registers h on s like [mcpkit.AddTool], naming the ui:// resource
// at uiURI as the one that renders the tool's result (_meta.ui.resourceUri). The
// tool is visible to the model and the app.
func AddAppTool[In, Out any](
	s *mcp.Server, cfg mcpkit.ToolConfig, t *mcp.Tool, uiURI string, h mcp.ToolHandlerFor[In, Out],
) {
	setUI(&t.Meta, ToolUI{ResourceURI: uiURI})
	mcpkit.AddTool(s, cfg, t, h)
}

// AddAppOnlyTool is [AddAppTool] with visibility "app": the app UI may call it,
// the model may not.
func AddAppOnlyTool[In, Out any](
	s *mcp.Server, cfg mcpkit.ToolConfig, t *mcp.Tool, uiURI string, h mcp.ToolHandlerFor[In, Out],
) {
	setUI(&t.Meta, ToolUI{ResourceURI: uiURI, Visibility: []string{VisibilityApp}})
	mcpkit.AddTool(s, cfg, t, h)
}

// AddAppResource registers r as an MCP App UI resource that serves html: it sets
// the UI MIME type and _meta.ui on both the resource and its contents, and
// answers every read with the html. The caller sets r.URI (a ui:// URI) and
// r.Name.
func AddAppResource(s *mcp.Server, r *mcp.Resource, html string, ui ResourceUI) {
	r.MIMEType = ResourceMIMEType
	setUI(&r.Meta, ui)
	s.AddResource(r, func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		contents := &mcp.ResourceContents{URI: r.URI, MIMEType: ResourceMIMEType, Text: html}
		setUI(&contents.Meta, ui)

		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{contents}}, nil
	})
}

// ValidateApp checks that every tool whose _meta.ui names a resource URI is
// backed by a registered ui:// resource with the UI MIME type. The go-sdk does
// not expose its registry, so pass the tools and resources the caller
// registered. It catches a dangling resourceUri or a wrong MIME type, and is
// meant for startup or tests, not the request path.
func ValidateApp(tools []*mcp.Tool, resources []*mcp.Resource) error {
	mime := make(map[string]string, len(resources))
	for _, r := range resources {
		mime[r.URI] = r.MIMEType
	}
	for _, t := range tools {
		ui, ok := ToolUIOf(t)
		if !ok || ui.ResourceURI == "" {
			continue
		}
		got, ok := mime[ui.ResourceURI]
		if !ok {
			return fmt.Errorf("mcpapp: tool %q names ui resource %q, which is not registered", t.Name, ui.ResourceURI)
		}
		if got != ResourceMIMEType {
			return fmt.Errorf(
				"mcpapp: tool %q resource %q has MIME %q, want %q",
				t.Name, ui.ResourceURI, got, ResourceMIMEType,
			)
		}
	}

	return nil
}

// setUI stores v under the _meta.ui key, initializing the map when needed.
func setUI(meta *mcp.Meta, v any) {
	if *meta == nil {
		*meta = mcp.Meta{}
	}
	(*meta)[metaUI] = v
}

// readUI decodes the _meta.ui object as V, whether it was set here (a struct) or
// read off the wire (a map).
//
//nolint:ireturn // V is the caller's concrete metadata type
func readUI[V any](meta mcp.Meta) (V, bool) {
	var zero V
	raw, ok := meta[metaUI]
	if !ok {
		return zero, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return zero, false
	}
	var v V
	if err := json.Unmarshal(encoded, &v); err != nil {
		return zero, false
	}

	return v, true
}
