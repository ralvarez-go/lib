package wailskit

import (
	_ "embed" // embeds fetchshim.js
	"encoding/json"
	"strings"
)

//go:embed fetchshim.js
var fetchShimJS string

// shimRoute is one API route the shim sends over the bridge.
type shimRoute struct {
	Path   string `json:"path"`
	Prefix bool   `json:"prefix"`
}

// FetchShim returns a <script> element for index.html that sends the web app's
// calls to routes over the Wails bridge to a [Fetcher], instead of letting the
// Android web view mangle them. routes use the same http.ServeMux patterns as
// [Config.Routes]: a trailing slash matches a whole subtree, anything else one
// exact path, and a leading method such as "GET " is ignored. The shim does
// nothing where window.wails is missing, so it is safe on desktop.
func FetchShim(routes []string) string {
	list := make([]shimRoute, 0, len(routes))
	for _, pattern := range routes {
		path := pattern
		if _, after, found := strings.Cut(pattern, " "); found {
			path = after
		}
		path = strings.TrimSpace(path)
		list = append(list, shimRoute{Path: path, Prefix: strings.HasSuffix(path, "/")})
	}
	encoded, err := json.Marshal(list)
	if err != nil {
		encoded = []byte("[]")
	}
	// "</" cannot end the script block early inside the JSON.
	safe := strings.ReplaceAll(string(encoded), "</", `<\/`)

	return "<script>" + strings.Replace(fetchShimJS, "__ROUTES__", safe, 1) + "</script>"
}
