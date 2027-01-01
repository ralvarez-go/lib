// Package httpcache is an http.RoundTripper that serves GET responses from a
// local cache using HTTP cache semantics. A response is reused while it is
// fresh (Cache-Control: max-age, or a configured fallback), revalidated with a
// conditional GET (If-None-Match) once it carries an ETag, and a 304 reuses the
// stored body. Storage is pluggable through Store, so the package stays
// standard library only.
package httpcache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	headerAuthorization = "Authorization"
	headerCacheControl  = "Cache-Control"
	headerContentType   = "Content-Type"
	headerETag          = "ETag"
	headerIfNoneMatch   = "If-None-Match"

	directiveMaxAge  = "max-age"
	directiveNoStore = "no-store"

	// fingerprintBytes is how many bytes of the Authorization hash the default
	// key keeps: enough to separate credentials, not to reconstruct one.
	fingerprintBytes = 16

	// defaultContentType is assumed for a cached body whose origin response
	// carried no Content-Type, so a decoded cache hit matches a decoded fetch.
	defaultContentType = "application/json"

	// DefaultMaxBodyBytes caps the response body size eligible for caching when
	// Config.MaxBodyBytes is zero or negative (16 MiB, matching rest/client).
	DefaultMaxBodyBytes int64 = 16 << 20
)

const (
	// ModeNormal serves a fresh cached response, revalidates a stale one, and
	// otherwise fetches from the origin. It is the zero value.
	ModeNormal Mode = iota
	// ModeOffline serves the cache regardless of age and never contacts the
	// origin. A miss returns ErrOfflineMiss.
	ModeOffline
	// ModeRefresh always fetches from the origin, ignoring and then overwriting
	// any cached response.
	ModeRefresh
)

const (
	// EventMiss means the request went to the origin.
	EventMiss EventKind = iota
	// EventHit means the response was served from the cache without a
	// network call.
	EventHit
	// EventRevalidated means a conditional request got a 304 and the
	// stored body was reused.
	EventRevalidated
	// EventOfflineMiss means an offline request found nothing cached.
	EventOfflineMiss
)

var (
	// ErrOfflineMiss is returned by RoundTrip in ModeOffline when no stored
	// response exists for a request.
	ErrOfflineMiss = errors.New("httpcache: no cached response (offline)")
	// ErrStoreRequired is returned by New when Config.Store is nil.
	ErrStoreRequired = errors.New("httpcache: Store is required")
)

// Mode selects how a Transport uses its Store.
type Mode uint8

// String returns the stable name of m, or "unknown" for an unrecognized value.
func (m Mode) String() string {
	switch m {
	case ModeNormal:
		return "normal"
	case ModeOffline:
		return "offline"
	case ModeRefresh:
		return "refresh"
	default:
		return "unknown"
	}
}

// EventKind classifies a cache decision.
type EventKind uint8

// Event is one cache decision. Key is the request's cache key.
type Event struct {
	Key  string
	Kind EventKind
}

// Entry is one stored response.
type Entry struct {
	// FetchedAt is when the response was last fetched or revalidated.
	FetchedAt time.Time
	// ETag is the response's ETag, or empty.
	ETag string
	// ContentType is the response's Content-Type, or empty.
	ContentType string
	// Header is the response's headers, or nil when a store does not persist
	// them. cachedResponse restores it on a cache hit or revalidation so a
	// consumer's pagination or rate-limit headers survive a 304.
	Header http.Header
	// Body is the raw response body.
	Body []byte
	// MaxAge is the response's own Cache-Control freshness lifetime; zero when
	// it carried none, in which case Config.DefaultMaxAge applies.
	MaxAge time.Duration
}

// Store persists responses under an opaque key. Implementations must be safe
// for concurrent use. A Get error never fails a request in ModeNormal — it
// degrades to a fetch — but is returned in ModeOffline, where there is no
// origin to fall back to.
type Store interface {
	Get(ctx context.Context, key string) (Entry, bool, error)
	Put(ctx context.Context, key string, entry Entry) error
	Delete(ctx context.Context, key string) error
}

// directives is the subset of Cache-Control the cache reacts to.
type directives struct {
	maxAge  time.Duration
	noStore bool
}

// Config configures a Transport. Store is required; every other field has a
// sensible zero default.
type Config struct {
	// Store is the cache backend.
	Store Store
	// Next performs the actual round trip on a miss or a revalidation. Nil
	// uses http.DefaultTransport.
	Next http.RoundTripper
	// Key derives the cache key for a request. Nil uses DefaultKey.
	Key func(*http.Request) string
	// Cacheable reports whether a request may be served from and stored in the
	// cache. Nil caches every GET. The method is still checked separately: a
	// non-GET is never cached.
	Cacheable func(*http.Request) bool
	// OnEvent, when set, is called for each cache decision. It is for
	// tracing; it must not block.
	OnEvent func(Event)
	// DefaultMaxAge is the freshness lifetime for a response that carries no
	// Cache-Control: max-age. Zero means such a response is never served from
	// the fresh window and is always revalidated or refetched.
	DefaultMaxAge time.Duration
	// MaxBodyBytes caps the response body size eligible for caching. Larger
	// responses stream through without being stored. Zero or negative means
	// DefaultMaxBodyBytes.
	MaxBodyBytes int64
	// Mode selects normal, offline or refresh behavior.
	Mode Mode
}

// Transport is an http.RoundTripper that serves GET responses from a Store. It
// is safe for concurrent use when the Store is.
type Transport struct {
	store         Store
	next          http.RoundTripper
	key           func(*http.Request) string
	cacheable     func(*http.Request) bool
	onEvent       func(Event)
	defaultMaxAge time.Duration
	maxBodyBytes  int64
	mode          Mode
}

// New returns a Transport over cfg. It fails only when Config.Store is nil; a
// nil Next, Key or Cacheable is replaced by its documented default.
func New(cfg Config) (*Transport, error) {
	if cfg.Store == nil {
		return nil, ErrStoreRequired
	}
	next := cfg.Next
	if next == nil {
		next = http.DefaultTransport
	}
	key := cfg.Key
	if key == nil {
		key = DefaultKey
	}
	cacheable := cfg.Cacheable
	if cacheable == nil {
		cacheable = isGET
	}
	maxBodyBytes := cfg.MaxBodyBytes
	if maxBodyBytes <= 0 {
		maxBodyBytes = DefaultMaxBodyBytes
	}

	return &Transport{
		store:         cfg.Store,
		next:          next,
		key:           key,
		cacheable:     cacheable,
		onEvent:       cfg.OnEvent,
		defaultMaxAge: cfg.DefaultMaxAge,
		maxBodyBytes:  maxBodyBytes,
		mode:          cfg.Mode,
	}, nil
}

// DefaultKey returns the default cache key for req: the method, the full URL
// including its query string, and a fingerprint of the Authorization header, so
// two credentials never share a response even when they share a Store. A
// request with no Authorization header uses an empty fingerprint.
func DefaultKey(req *http.Request) string {
	return req.Method + " " + req.URL.String() + " " + authFingerprint(req)
}

func authFingerprint(req *http.Request) string {
	sum := sha256.Sum256([]byte(req.Header.Get(headerAuthorization)))

	return hex.EncodeToString(sum[:fingerprintBytes])
}

func isGET(req *http.Request) bool {
	return req.Method == http.MethodGet
}

// RoundTrip implements http.RoundTripper. It does not modify req. A Store
// error never fails a request in ModeNormal: the request falls through to the
// origin and the cache is skipped. In ModeOffline the origin is never
// contacted: a request that cannot be served from the cache — including one
// the Cacheable predicate rejects — returns ErrOfflineMiss.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.mode == ModeOffline {
		return t.serveOffline(req)
	}
	if !isGET(req) || !t.cacheable(req) {
		return t.roundTrip(req)
	}
	key := t.key(req)

	if t.mode == ModeRefresh {
		return t.fetch(req, key)
	}

	entry, ok, err := t.store.Get(req.Context(), key)
	if err != nil || !ok {
		return t.fetch(req, key)
	}
	if t.fresh(entry) {
		t.emit(EventHit, key)

		return cachedResponse(req, entry), nil
	}
	if entry.ETag != "" {
		return t.revalidate(req, key, entry)
	}

	return t.fetch(req, key)
}

// serveOffline serves the stored response whatever its age, or ErrOfflineMiss.
// It never contacts the origin.
func (t *Transport) serveOffline(req *http.Request) (*http.Response, error) {
	if !isGET(req) || !t.cacheable(req) {
		return nil, ErrOfflineMiss
	}
	key := t.key(req)
	entry, ok, err := t.store.Get(req.Context(), key)
	if err != nil {
		return nil, fmt.Errorf("httpcache: get %q: %w", key, err)
	}
	if !ok {
		t.emit(EventOfflineMiss, key)

		return nil, ErrOfflineMiss
	}
	t.emit(EventHit, key)

	return cachedResponse(req, entry), nil
}

// revalidate issues a conditional GET for a stale entry and reuses its body on
// a 304.
func (t *Transport) revalidate(req *http.Request, key string, entry Entry) (*http.Response, error) {
	resp, err := t.roundTrip(cloneWithETag(req, entry.ETag))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusNotModified {
		t.emit(EventMiss, key)

		return t.storeResponse(req, key, resp)
	}

	// The stored body is still current. Close the empty 304, then refresh the
	// entry so it is fresh again; a failed cache write must not fail the read.
	_ = resp.Body.Close()
	entry.FetchedAt = t.now()
	_ = t.store.Put(req.Context(), key, entry)
	t.emit(EventRevalidated, key)

	return cachedResponse(req, entry), nil
}

// fetch performs an unconditional round trip and caches a cacheable response.
func (t *Transport) fetch(req *http.Request, key string) (*http.Response, error) {
	t.emit(EventMiss, key)

	resp, err := t.roundTrip(req)
	if err != nil {
		return nil, err
	}

	return t.storeResponse(req, key, resp)
}

// readCloser pairs a composite Reader with the original response Body Closer.
type readCloser struct {
	io.Reader
	io.Closer
}

// storeResponse buffers and stores a 200 response that is storable and fits
// within maxBodyBytes, then returns it with a fresh body. Other responses pass
// through unread (or stitched back together when larger than maxBodyBytes).
func (t *Transport) storeResponse(req *http.Request, key string, resp *http.Response) (*http.Response, error) {
	if resp.StatusCode != http.StatusOK {
		return resp, nil
	}
	cacheControl := parseCacheControl(resp.Header.Get(headerCacheControl))
	if cacheControl.noStore {
		return resp, nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, t.maxBodyBytes+1))
	if err != nil {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("httpcache: read body: %w", err)
	}
	if int64(len(body)) > t.maxBodyBytes {
		resp.Body = readCloser{
			Reader: io.MultiReader(bytes.NewReader(body), resp.Body),
			Closer: resp.Body,
		}

		return resp, nil
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		return nil, fmt.Errorf("httpcache: close body: %w", closeErr)
	}

	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))

	entry := Entry{
		FetchedAt:   t.now(),
		MaxAge:      cacheControl.maxAge,
		ETag:        resp.Header.Get(headerETag),
		ContentType: resp.Header.Get(headerContentType),
		Header:      resp.Header.Clone(),
		Body:        body,
	}
	_ = t.store.Put(req.Context(), key, entry)

	return resp, nil
}

// roundTrip delegates to the wrapped transport, wrapping its error so callers
// see only one error family.
func (t *Transport) roundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("httpcache: round trip: %w", err)
	}

	return resp, nil
}

// emit reports a cache decision to Config.OnEvent, if set.
func (t *Transport) emit(kind EventKind, key string) {
	if t.onEvent != nil {
		t.onEvent(Event{Kind: kind, Key: key})
	}
}

// String returns the event kind's name.
func (k EventKind) String() string {
	switch k {
	case EventMiss:
		return "miss"
	case EventHit:
		return "hit"
	case EventRevalidated:
		return "revalidated"
	case EventOfflineMiss:
		return "offline-miss"
	default:
		return "unknown"
	}
}

// fresh reports whether entry is inside its freshness lifetime.
func (t *Transport) fresh(entry Entry) bool {
	maxAge := entry.MaxAge
	if maxAge <= 0 {
		maxAge = t.defaultMaxAge
	}

	return maxAge > 0 && t.now().Sub(entry.FetchedAt) < maxAge
}

func (t *Transport) now() time.Time {
	return time.Now().UTC()
}

// cloneWithETag returns a shallow request clone carrying If-None-Match, so the
// caller's request is never modified.
func cloneWithETag(req *http.Request, tag string) *http.Request {
	clone := req.Clone(req.Context())
	clone.Header = req.Header.Clone()
	clone.Header.Set(headerIfNoneMatch, tag)

	return clone
}

// cachedResponse synthesizes a 200 from a stored entry.
func cachedResponse(req *http.Request, entry Entry) *http.Response {
	contentType := entry.ContentType
	if contentType == "" {
		contentType = defaultContentType
	}
	header := make(http.Header)
	for name, values := range entry.Header {
		header[name] = append([]string(nil), values...)
	}
	if entry.ETag != "" {
		header.Set(headerETag, entry.ETag)
	}
	header.Set(headerContentType, contentType)

	return &http.Response{
		Status:        strconv.Itoa(http.StatusOK) + " " + http.StatusText(http.StatusOK),
		StatusCode:    http.StatusOK,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(entry.Body)),
		ContentLength: int64(len(entry.Body)),
		Request:       req,
	}
}

// parseCacheControl extracts the max-age and no-store directives.
func parseCacheControl(value string) directives {
	var d directives
	for part := range strings.SplitSeq(value, ",") {
		name, arg, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch strings.ToLower(name) {
		case directiveMaxAge:
			if seconds, err := strconv.Atoi(strings.Trim(arg, `"`)); err == nil && seconds >= 0 {
				d.maxAge = time.Duration(seconds) * time.Second
			}
		case directiveNoStore:
			d.noStore = true
		}
	}

	return d
}
