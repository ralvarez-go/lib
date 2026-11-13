package ui_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.ralva.dev/lib/mcpserver"
	mcpapp "go.ralva.dev/lib/mcpserver/ui"
)

const uiURI = "ui://app/chart.html"

type appIn struct {
	N int `json:"n"`
}

type appOut struct {
	Doubled int `json:"doubled"`
}

// connect builds a server through build and returns a connected client session
// over an in-memory transport.
func connect(t *testing.T, build func(*mcp.Server)) *mcp.ClientSession {
	t.Helper()

	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	build(server)

	ctx := context.Background()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	return clientSession
}

func handler(_ context.Context, _ *mcp.CallToolRequest, in appIn) (*mcp.CallToolResult, appOut, error) {
	return nil, appOut{Doubled: in.N * 2}, nil
}

func TestUIExtension(t *testing.T) {
	t.Parallel()

	caps := &mcp.ServerCapabilities{}
	if mcpapp.HasUI(caps) {
		t.Fatal("an empty capability set advertises UI")
	}
	mcpapp.AddUIExtension(caps, mcpapp.ResourceMIMEType)
	if !mcpapp.HasUI(caps) {
		t.Fatal("AddUIExtension did not advertise UI")
	}
	settings, ok := caps.Extensions[mcpapp.UIExtension].(map[string]any)
	if !ok {
		t.Fatalf("extension settings are %T", caps.Extensions[mcpapp.UIExtension])
	}
	if mimes, ok := settings["mimeTypes"].([]string); !ok || len(mimes) != 1 || mimes[0] != mcpapp.ResourceMIMEType {
		t.Fatalf("mimeTypes = %v", settings["mimeTypes"])
	}
}

func TestAppToolMeta(t *testing.T) {
	t.Parallel()

	session := connect(t, func(s *mcp.Server) {
		mcpapp.AddAppTool(s, mcpserver.ToolConfig{}, &mcp.Tool{Name: "chart"}, uiURI, handler)
	})
	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(res.Tools) != 1 {
		t.Fatalf("tools = %d, want 1", len(res.Tools))
	}
	ui, ok := mcpapp.ToolUIOf(res.Tools[0])
	if !ok || ui.ResourceURI != uiURI {
		t.Fatalf("ToolUIOf = %+v, %v, want resourceUri %q", ui, ok, uiURI)
	}
	if len(ui.Visibility) != 0 {
		t.Errorf("default visibility = %v, want empty", ui.Visibility)
	}
}

func TestAppOnlyToolVisibility(t *testing.T) {
	t.Parallel()

	session := connect(t, func(s *mcp.Server) {
		mcpapp.AddAppOnlyTool(s, mcpserver.ToolConfig{}, &mcp.Tool{Name: "chart"}, uiURI, handler)
	})
	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	ui, ok := mcpapp.ToolUIOf(res.Tools[0])
	if !ok || len(ui.Visibility) != 1 || ui.Visibility[0] != mcpapp.VisibilityApp {
		t.Fatalf("visibility = %+v, want [app]", ui)
	}
}

func TestAppResource(t *testing.T) {
	t.Parallel()

	const html = "<!doctype html><title>chart</title>"
	resource := &mcp.Resource{URI: uiURI, Name: "chart"}
	border := true
	ui := mcpapp.ResourceUI{
		CSP:           &mcpapp.CSP{ConnectDomains: []string{"https://api.example.com"}},
		PrefersBorder: &border,
	}
	session := connect(t, func(s *mcp.Server) {
		mcpapp.AddAppResource(s, resource, html, ui)
	})

	list, err := session.ListResources(t.Context(), nil)
	if err != nil {
		t.Fatalf("list resources: %v", err)
	}
	if len(list.Resources) != 1 || list.Resources[0].MIMEType != mcpapp.ResourceMIMEType {
		t.Fatalf("resources = %+v, want one with MIME %q", list.Resources, mcpapp.ResourceMIMEType)
	}
	got, ok := mcpapp.ResourceUIOf(list.Resources[0])
	if !ok || got.CSP == nil || len(got.CSP.ConnectDomains) != 1 {
		t.Fatalf("resource _meta.ui = %+v", got)
	}

	read, err := session.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: uiURI})
	if err != nil {
		t.Fatalf("read resource: %v", err)
	}
	if len(read.Contents) != 1 {
		t.Fatalf("contents = %d, want 1", len(read.Contents))
	}
	if read.Contents[0].Text != html || read.Contents[0].MIMEType != mcpapp.ResourceMIMEType {
		t.Fatalf("contents = %+v", read.Contents[0])
	}
	if _, ok := read.Contents[0].Meta[mcpapp.UIExtension]; ok {
		t.Fatalf("contents _meta keyed by the extension, want the ui object: %+v", read.Contents[0].Meta)
	}
}

func TestValidateApp(t *testing.T) {
	t.Parallel()

	tool := &mcp.Tool{Name: "chart"}
	mcpapp.AddAppTool(newServer(), mcpserver.ToolConfig{}, tool, uiURI, handler)

	if err := mcpapp.ValidateApp([]*mcp.Tool{tool}, nil); err == nil {
		t.Error("ValidateApp accepted a tool with a dangling resourceUri")
	}
	resource := &mcp.Resource{URI: uiURI, Name: "chart", MIMEType: mcpapp.ResourceMIMEType}
	if err := mcpapp.ValidateApp([]*mcp.Tool{tool}, []*mcp.Resource{resource}); err != nil {
		t.Errorf("ValidateApp = %v, want nil", err)
	}
	resource.MIMEType = "text/html"
	if err := mcpapp.ValidateApp([]*mcp.Tool{tool}, []*mcp.Resource{resource}); err == nil {
		t.Error("ValidateApp accepted a resource with the wrong MIME type")
	}
}

func TestMetadataJSON(t *testing.T) {
	t.Parallel()

	border := true
	cases := []struct {
		name string
		val  any
		want string
	}{
		{
			"tool ui",
			mcpapp.ToolUI{ResourceURI: uiURI, Visibility: []mcpapp.Visibility{mcpapp.VisibilityApp}},
			`{"resourceUri":"` + uiURI + `","visibility":["app"]}`,
		},
		{
			"tool ui, no visibility",
			mcpapp.ToolUI{ResourceURI: uiURI},
			`{"resourceUri":"` + uiURI + `"}`,
		},
		{
			"resource ui",
			mcpapp.ResourceUI{
				CSP:           &mcpapp.CSP{ConnectDomains: []string{"https://api.example.com"}},
				PrefersBorder: &border,
			},
			`{"csp":{"connectDomains":["https://api.example.com"]},"prefersBorder":true}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := json.Marshal(tc.val)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("JSON = %s, want %s", got, tc.want)
			}
		})
	}
}

// newServer is a throwaway server for the tool-meta helpers that do not need a
// live session.
func newServer() *mcp.Server {
	return mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
}
