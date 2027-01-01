// Package staticui serves an embedded single-page app from the API process.
//
// A build is a directory of files plus two rules: a content-hashed asset is
// immutable, a stable name (the shell, the icons) is revalidated, and a path
// without an extension is a client-side route that the shell answers. A miss
// under the API prefix is a real 404, never the shell, so a typo in an endpoint
// does not answer with HTML.
//
// This is the one SPA handler: nethttp.SinglePageApp is deprecated in its favor.
package staticui

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// ErrNoIndex is returned by [New] when the filesystem holds no shell, as a Go
// build that ran before the frontend. The caller serves the API alone and says
// so in its log.
var ErrNoIndex = errors.New("staticui: no index.html in the build")

const (
	// immutableCache fits a file whose name carries its content hash: a new build
	// never reuses the URL, so the browser may keep it for a year.
	immutableCache    = "public, max-age=31536000, immutable"
	headerContentType = "Content-Type"
	// revalidateCache fits a stable name: the deploy must be seen, so every load
	// asks and usually gets a 304.
	revalidateCache = "no-cache"
	// edgeCacheHeader keeps Cloudflare from storing the shell. Left to its
	// defaults the edge caches by extension and rewrites the browser's max-age to
	// its Browser Cache TTL, so a new deploy would reach clients hours later.
	edgeCacheHeader = "Cloudflare-CDN-Cache-Control"
	// problemJSON is the body of the 404, matching the house RFC 9457 shape.
	problemJSON = `{"title":"Not Found","status":404}`
	// methodJSON is the body of the 405.
	methodJSON = `{"title":"Method Not Allowed","status":405}`
	// indexDefault is the shell name when the caller names none.
	indexDefault = "index.html"
	// immutableDefault is the content-hashed directory when the caller names none.
	immutableDefault = "assets"
	// filesHint is the initial capacity of the file map, a typical build's order.
	filesHint = 64
)

// contentTypes covers what Go's mime table lacks.
var contentTypes = map[string]string{
	".woff2":       "font/woff2",
	".webmanifest": "application/manifest+json",
}

// Options tunes a handler. The zero value serves the files as they are: no CSP,
// no edge header, no compression, and every miss is a 404.
type Options struct {
	Session               *http.Cookie
	ContentTypes          map[string]string
	Index                 string
	APIPrefix             string
	ImmutableDir          string
	ContentSecurityPolicy string
	EdgeCache             bool
	Compress              bool
}

// Handler serves one embedded build.
type Handler struct {
	files        map[string]file
	session      *http.Cookie
	types        map[string]string
	indexName    string
	immutableDir string
	apiPrefix    string
	csp          string
	edgeCache    bool
}

// file is one build file, read once at start-up.
type file struct {
	etag        string
	contentType string
	gzip        []byte
	data        []byte
}

// New reads the build once and returns the handler. It returns [ErrNoIndex] when
// fsys holds no shell.
func New(fsys fs.FS, opts Options) (*Handler, error) {
	h := &Handler{
		files:        make(map[string]file, filesHint),
		session:      opts.Session,
		types:        make(map[string]string, len(contentTypes)+len(opts.ContentTypes)),
		indexName:    orDefault(opts.Index, indexDefault),
		immutableDir: orDefault(opts.ImmutableDir, immutableDefault),
		apiPrefix:    strings.TrimSuffix(opts.APIPrefix, "/"),
		csp:          opts.ContentSecurityPolicy,
		edgeCache:    opts.EdgeCache,
	}
	maps.Copy(h.types, contentTypes)
	maps.Copy(h.types, opts.ContentTypes)
	if err := h.load(fsys, opts.Compress); err != nil {
		return nil, err
	}
	return h, nil
}

// load reads every regular file of fsys and fails when the shell is missing.
func (h *Handler) load(fsys fs.FS, compress bool) error {
	walkErr := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, readErr := fs.ReadFile(fsys, name)
		if readErr != nil {
			return fmt.Errorf("staticui: read %s: %w", name, readErr)
		}
		cached := file{data: data, contentType: contentTypeOf(name, h.types), etag: tagOf(data)}
		if compress && isText(cached.contentType) {
			if packed, err := pack(data); err == nil {
				cached.gzip = packed
			}
		}
		h.files[path.Clean(name)] = cached
		return nil
	})
	if walkErr != nil {
		return fmt.Errorf("staticui: walk the build: %w", walkErr)
	}
	if _, ok := h.files[h.indexName]; !ok {
		return ErrNoIndex
	}
	return nil
}

// ServeHTTP answers one request. Only GET and HEAD are served; anything else is
// a 404, because the API owns every other method on this origin.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.secure(w.Header())
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		h.writeProblem(w, http.StatusMethodNotAllowed, methodJSON)
		return
	}
	urlPath := path.Clean("/" + r.URL.Path)
	if h.apiPrefix != "" && (urlPath == h.apiPrefix || strings.HasPrefix(urlPath, h.apiPrefix+"/")) {
		h.notFound(w)
		return
	}
	name := path.Clean(strings.TrimPrefix(urlPath, "/"))
	if name == "." || name == "" || name == "/" {
		name = h.indexName
	}
	if cached, ok := h.files[name]; ok {
		h.serve(w, r, name, cached)
		return
	}
	// A missing asset must 404, not turn into the app shell.
	if path.Ext(name) == "" {
		h.serve(w, r, h.indexName, h.files[h.indexName])
		return
	}
	h.notFound(w)
}

// serve writes one cached file with its cache policy, validators and encoding.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, name string, cached file) {
	header := w.Header()
	header.Set("ETag", cached.etag)
	if h.isImmutable(name) {
		header.Set("Cache-Control", immutableCache)
	} else {
		header.Set("Cache-Control", revalidateCache)
		if h.edgeCache {
			header.Set(edgeCacheHeader, "no-store")
		}
	}
	header.Set(headerContentType, cached.contentType)
	// The shell refreshes the cookie on every load, including a 304: a session
	// that is revalidating must not silently expire.
	if name == h.indexName && h.session != nil {
		http.SetCookie(w, h.session)
	}
	if match(r.Header.Get("If-None-Match"), cached.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := cached.data
	if len(cached.gzip) > 0 {
		header.Add("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			header.Set("Content-Encoding", "gzip")
			body = cached.gzip
		}
	}
	if r.Method == http.MethodHead {
		header.Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		return
	}
	// No Content-Length on a GET: a gzip middleware in front decides whether to
	// compress and must be free to set the length of what it writes.
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// secure writes the headers every response carries.
func (h *Handler) secure(header http.Header) {
	if h.csp != "" {
		header.Set("Content-Security-Policy", h.csp)
	}
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "same-origin")
}

// notFound writes the house problem body.
func (h *Handler) notFound(w http.ResponseWriter) {
	h.writeProblem(w, http.StatusNotFound, problemJSON)
}

// writeProblem writes one problem body with its status.
func (h *Handler) writeProblem(w http.ResponseWriter, status int, body string) {
	w.Header().Set(headerContentType, "application/problem+json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// isImmutable reports whether name lives in the content-hashed directory.
func (h *Handler) isImmutable(name string) bool {
	return strings.HasPrefix(name, h.immutableDir+"/")
}

// contentTypeOf resolves the type from the extension, with the caller's map.
func contentTypeOf(name string, types map[string]string) string {
	if contentType, ok := types[strings.ToLower(path.Ext(name))]; ok {
		return contentType
	}
	return mimeOf(name)
}

// isText reports whether a type is worth compressing.
func isText(contentType string) bool {
	for _, prefix := range []string{"text/", "application/json", "text/javascript", "image/svg"} {
		if strings.HasPrefix(contentType, prefix) {
			return true
		}
	}
	return false
}

// pack gzips data at the default level.
func pack(data []byte) ([]byte, error) {
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		return nil, fmt.Errorf("staticui: gzip: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("staticui: gzip: %w", err)
	}
	return buffer.Bytes(), nil
}

// tagOf is a strong ETag from the content.
func tagOf(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// match reports whether an If-None-Match header names etag.
func match(header, etag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		if strings.TrimSpace(candidate) == etag {
			return true
		}
	}
	return false
}

// acceptsGzip reports whether the client accepts a gzip body.
func acceptsGzip(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		if strings.HasPrefix(strings.TrimSpace(part), "gzip") {
			return true
		}
	}
	return false
}

// mimeOf is the slice of net/http's table a web build needs.
func mimeOf(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json", ".map":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".ico":
		return "image/x-icon"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

// orDefault returns value, or fallback when value is empty.
func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
