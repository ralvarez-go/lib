package mcphttp_test

import (
	"testing"

	"go.ralva.dev/lib/mcpserver/mcphttp"
)

func TestResourceMetadataURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		resource string
		want     string
	}{
		{"https://fi.example/mcp", "https://fi.example" + mcphttp.DefaultProtectedResourcePath + "/mcp"},
		{"https://fi.example", "https://fi.example" + mcphttp.DefaultProtectedResourcePath},
		{"https://fi.example/", "https://fi.example" + mcphttp.DefaultProtectedResourcePath},
		{"", ""},
		{"/relative", ""},
		{"not a url", ""},
	}
	for _, tt := range tests {
		if got := mcphttp.ResourceMetadataURL(tt.resource); got != tt.want {
			t.Errorf("ResourceMetadataURL(%q) = %q, want %q", tt.resource, got, tt.want)
		}
	}
}
