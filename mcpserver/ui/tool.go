package ui

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.ralva.dev/lib/mcpserver"
)

// AddAppTool registers h on s like [mcpserver.AddTool], naming the ui:// resource
// at uiURI as the one that renders the tool's result (_meta.ui.resourceUri). The
// tool is visible to the model and the app.
func AddAppTool[In, Out any](
	s *mcp.Server, cfg mcpserver.ToolConfig, t *mcp.Tool, uiURI string, h mcp.ToolHandlerFor[In, Out],
) {
	setUI(&t.Meta, ToolUI{ResourceURI: uiURI})
	mcpserver.AddTool(s, cfg, t, h)
}

// AddAppOnlyTool is [AddAppTool] with visibility "app": the app UI may call it,
// the model may not.
func AddAppOnlyTool[In, Out any](
	s *mcp.Server, cfg mcpserver.ToolConfig, t *mcp.Tool, uiURI string, h mcp.ToolHandlerFor[In, Out],
) {
	setUI(&t.Meta, ToolUI{ResourceURI: uiURI, Visibility: []Visibility{VisibilityApp}})
	mcpserver.AddTool(s, cfg, t, h)
}
