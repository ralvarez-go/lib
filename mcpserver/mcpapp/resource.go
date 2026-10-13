package mcpapp

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
