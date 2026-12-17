package nethttp

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const (
	cacheControlNoCache   = "no-cache"
	cacheControlImmutable = "public, max-age=31536000, immutable"
	// spaIndex is the app's entry document.
	spaIndex = "index.html"
	// spaAssetsDir is where a bundler puts content-hashed files.
	spaAssetsDir = "assets/"
)

// SinglePageApp serves a built single-page app from fsys: a file when it exists, index.html for any
// other path without an extension (so a deep link loads the app), and 404 for a missing asset. The
// index is sent with no-cache so a new build is picked up at once, and files under assets/ (named by
// content hash) are cached forever. Only GET and HEAD are allowed. Without an index.html it answers
// 503, so a binary built without the app says so instead of showing a blank page.
//
// Deprecated: use go.ralva.dev/lib/http/rest/staticui, which serves the same shell fallback with
// ETag revalidation, optional compression, security headers and an API-prefix 404. This primitive
// stays for callers that cannot import the rest module.
func SinglePageApp(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		if _, err := fs.Stat(fsys, spaIndex); err != nil {
			http.Error(w, "the app has not been built into this binary", http.StatusServiceUnavailable)

			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = spaIndex
		}
		if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
			switch {
			case name == spaIndex:
				w.Header().Set(headerCacheControl, cacheControlNoCache)
			case strings.HasPrefix(name, spaAssetsDir):
				w.Header().Set(headerCacheControl, cacheControlImmutable)
			}
			files.ServeHTTP(w, r)

			return
		}

		if path.Ext(name) != "" {
			http.NotFound(w, r)

			return
		}

		w.Header().Set(headerCacheControl, cacheControlNoCache)
		r.URL.Path = "/"
		files.ServeHTTP(w, r)
	})
}
