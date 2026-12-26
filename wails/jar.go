package wails

import (
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// Jar is a small cookie store for a shell that proxies one API. It keeps each
// cookie's name, value, path and expiry, and nothing else: the page talks to
// the shell and the shell talks to the API, so Domain, Secure and SameSite have
// nothing to decide. Cookies without an expiry last until the process ends.
// It is safe for concurrent use.
type Jar struct {
	cookies map[string]*http.Cookie
	now     func() time.Time
	mu      sync.Mutex
}

// NewJar returns an empty Jar.
func NewJar() *Jar {
	return &Jar{cookies: make(map[string]*http.Cookie), now: time.Now}
}

// Store records the cookies from an API response. A cookie with a negative
// MaxAge, or an Expires in the past, removes the stored one with the same name
// and path.
func (j *Jar) Store(cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.now()
	for _, c := range cookies {
		cookiePath := c.Path
		if cookiePath == "" {
			cookiePath = "/"
		}
		key := c.Name + "|" + cookiePath
		expires := c.Expires
		switch {
		case c.MaxAge < 0, c.MaxAge == 0 && !expires.IsZero() && expires.Before(now):
			delete(j.cookies, key)

			continue
		case c.MaxAge > 0:
			expires = now.Add(time.Duration(c.MaxAge) * time.Second)
		}
		j.cookies[key] = &http.Cookie{ //nolint:gosec // in-process client jar entry, never serialized as Set-Cookie
			Name: c.Name, Value: c.Value, Path: cookiePath, Expires: expires,
		}
	}
}

// Attach replaces the request's Cookie header with the stored cookies whose
// path covers the request path, longest path first. Expired cookies are dropped.
func (j *Jar) Attach(r *http.Request) {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.now()
	matched := make([]*http.Cookie, 0, len(j.cookies))
	for key, c := range j.cookies {
		if !c.Expires.IsZero() && !c.Expires.After(now) {
			delete(j.cookies, key)

			continue
		}
		if pathMatches(c.Path, r.URL.Path) {
			matched = append(matched, c)
		}
	}
	sort.Slice(matched, func(a, b int) bool {
		if len(matched[a].Path) != len(matched[b].Path) {
			return len(matched[a].Path) > len(matched[b].Path)
		}

		return matched[a].Name < matched[b].Name
	})
	r.Header.Del("Cookie")
	for _, c := range matched {
		//nolint:gosec // outbound Cookie header carries only Name/Value
		r.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
}

// Clear forgets every cookie, which signs the user out of the shell.
func (j *Jar) Clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	clear(j.cookies)
}

// Len reports how many cookies are stored.
func (j *Jar) Len() int {
	j.mu.Lock()
	defer j.mu.Unlock()

	return len(j.cookies)
}

// pathMatches is the RFC 6265 path-match: the cookie path equals the request
// path, or is a prefix of it that ends at a "/" boundary.
func pathMatches(cookiePath, requestPath string) bool {
	requestPath = path.Clean("/" + requestPath)
	if requestPath == cookiePath {
		return true
	}
	if !strings.HasPrefix(requestPath, cookiePath) {
		return false
	}

	return strings.HasSuffix(cookiePath, "/") || requestPath[len(cookiePath)] == '/'
}
