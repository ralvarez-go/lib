package mcpapp

import (
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The visibility levels of a tool, ordered.
const (
	// VisibilityModel offers the tool to the model and the app.
	VisibilityModel Visibility = "model"
	// VisibilityApp offers the tool to the app UI only, not the model.
	VisibilityApp Visibility = "app"
)

// The MCP Apps _meta.ui.* metadata types.
type (
	// Visibility is where an MCP App tool is offered. Its wire value is the
	// lower-case name, so the type is string-backed rather than an iota enum.
	Visibility string

	// ToolUI is a tool's _meta.ui: the UI resource its result renders with, and
	// where the tool is visible.
	ToolUI struct {
		// ResourceURI is the ui:// resource serving the tool's UI.
		ResourceURI string `json:"resourceUri"`
		// Visibility restricts where the tool appears; empty means the model and
		// the app.
		Visibility []Visibility `json:"visibility,omitempty"`
	}

	// CSP is the MCP Apps content-security policy of a UI resource: the origins
	// the app may reach. An empty list falls back to the host's restrictive
	// default, so an app that calls a backend must declare its connectDomains,
	// localhost included during development.
	CSP struct {
		ConnectDomains  []string `json:"connectDomains,omitempty"`
		ResourceDomains []string `json:"resourceDomains,omitempty"`
		FrameDomains    []string `json:"frameDomains,omitempty"`
		BaseURIDomains  []string `json:"baseUriDomains,omitempty"`
	}

	// ResourceUI is a UI resource's _meta.ui: its CSP, permissions and border
	// preference.
	ResourceUI struct {
		CSP           *CSP     `json:"csp,omitempty"`
		PrefersBorder *bool    `json:"prefersBorder,omitempty"`
		Domain        string   `json:"domain,omitempty"`
		Permissions   []string `json:"permissions,omitempty"`
	}
)

// String returns the visibility's wire name.
func (v Visibility) String() string { return string(v) }

// ToolUIOf returns the tool's _meta.ui, and whether it carries one.
func ToolUIOf(t *mcp.Tool) (ToolUI, bool) { return readUI[ToolUI](t.Meta) }

// ResourceUIOf returns the resource's _meta.ui, and whether it carries one.
func ResourceUIOf(r *mcp.Resource) (ResourceUI, bool) { return readUI[ResourceUI](r.Meta) }

// setUI stores v under the _meta.ui key, initializing the map when needed.
func setUI(meta *mcp.Meta, v any) {
	if *meta == nil {
		*meta = mcp.Meta{}
	}
	(*meta)[keyUI] = v
}

// readUI decodes the _meta.ui object as V, whether it was set here (a struct) or
// read off the wire (a map).
//
//nolint:ireturn // V is the caller's concrete metadata type
func readUI[V any](meta mcp.Meta) (V, bool) {
	var zero V
	raw, ok := meta[keyUI]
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
