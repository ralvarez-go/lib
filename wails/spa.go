package wailskit

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// SPA serves a built single-page app from root. A request for an existing file
// gets that file. A request for a path with no file extension gets index.html,
// so client-side routes survive a reload. A request for a missing file that has
// an extension, such as a stale /assets/app.js, is a 404 rather than HTML the
// browser would try to run as a script.
func SPA(root fs.FS) http.Handler {
	return spa(root, "")
}

// spa is [SPA] with head markup injected into index.html, if any.
func spa(root fs.FS, head string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if info, err := fs.Stat(root, name); err == nil && !info.IsDir() {
			serve(w, r, root, name, head)

			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)

			return
		}
		serve(w, r, root, "index.html", head)
	})
}

// serve writes one file. It avoids http.ServeFileFS, which redirects any
// request that ends in /index.html to "./".
func serve(w http.ResponseWriter, r *http.Request, root fs.FS, name, head string) {
	data, err := fs.ReadFile(root, name)
	if err != nil {
		http.NotFound(w, r)

		return
	}
	if head != "" && name == "index.html" {
		data = injectHead(data, head)
	}
	var modTime time.Time
	if info, err := fs.Stat(root, name); err == nil {
		modTime = info.ModTime()
	}
	http.ServeContent(w, r, name, modTime, bytes.NewReader(data))
}

// injectHead puts markup at the start of <head>, so it runs before the app's
// own scripts. A page with no <head> gets it prepended.
func injectHead(page []byte, markup string) []byte {
	lower := bytes.ToLower(page)
	if i := bytes.Index(lower, []byte("<head")); i >= 0 {
		if end := bytes.IndexByte(lower[i:], '>'); end >= 0 {
			at := i + end + 1

			return append(append(append([]byte{}, page[:at]...), markup...), page[at:]...)
		}
	}

	return append([]byte(markup), page...)
}
