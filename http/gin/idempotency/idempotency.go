package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	ginlib "go.ralva.dev/lib/http/gin"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/rest/idempotency"
	"go.ralva.dev/lib/http/rest/problem"
)

const (

	// DefaultBodyLimit caps the request body read to hash it.
	DefaultBodyLimit = 1 << 20
	// DefaultResponseLimit caps the response body stored for replay.
	DefaultResponseLimit = 1 << 20

	defaultStoreTimeout = 5 * time.Second

	maxIdempotencyKeyLen = 255

	opComplete = "complete"
	opRelease  = "release"

	msgKeyRequired  = "the Idempotency-Key header is required"
	msgKeyInvalid   = "the Idempotency-Key header must be 1 to 255 printable ASCII characters"
	msgKeyReused    = "the Idempotency-Key was already used with a different request"
	msgKeyInFlight  = "a request with this Idempotency-Key is still in progress"
	msgStoreDown    = "the idempotency store is unavailable"
	msgNoOwner      = "the request has no authenticated owner"
	logResponseSize = "idempotent response too large to store; released the key so a retry runs again"
)

// Config configures Idempotency. Store and Owner are required.
type Config[C any] struct {
	// Store remembers claims and responses.
	Store idempotency.Store[C]
	// Owner returns the id the key is scoped to, normally the authenticated
	// user. ok=false means the caller is not identified and the request is
	// rejected with 401, so Idempotency must run after authentication.
	Owner func(*gin.Context) (owner string, ok bool)
	// Logger receives store failures. Nil means slog.Default().
	Logger *slog.Logger
	// Release reports whether a response must not be replayed, so the key is
	// dropped and a retry runs the handler again. Nil means 401, 403, 429, or
	// status >= 500.
	Release func(status int) bool
	// Header is the request header carrying the key. Empty means
	// DefaultIdempotencyHeader.
	Header string
	// BodyLimit caps the request body read for hashing; a larger body gets a
	// 413. Zero means DefaultBodyLimit.
	BodyLimit int64
	// ResponseLimit caps the response body stored for replay. A larger
	// response releases the key instead, because it could not be replayed.
	// Zero means DefaultResponseLimit.
	ResponseLimit int
	// Required rejects a request without the header with 400. When false, a
	// request without the header is handled normally and not deduplicated.
	Required bool
}

// captureWriter records the response body up to limit bytes while passing it
// through to the client.
type captureWriter struct {
	gin.ResponseWriter
	body     bytes.Buffer
	limit    int
	overflow bool
}

// New makes non-safe requests (anything but GET, HEAD and OPTIONS)
// replay-safe when they carry an New-Key header.
//
// The first request with a key runs the handler and its response is stored.
// A retry gets that response back with New-Replayed: true. A retry
// while the first is still running gets 409. A key reused with a different
// method, route or body gets 422. A 401, 403, 429 or 5xx response, or a panic,
// releases the key so a retry runs fresh. Store failures answer 503 and never
// let the handler run, because running it could duplicate a payment.
//
// Install it after RequestID and authentication. The key is scoped to
// (key, owner, method and route pattern).
func New[C any](cfg Config[C]) gin.HandlerFunc {
	cfg = cfg.withDefaults()

	return func(c *gin.Context) {
		if safeMethod(c.Request.Method) {
			c.Next()

			return
		}
		key := c.GetHeader(cfg.Header)
		if key == "" {
			if cfg.Required {
				ginlib.AbortProblem(c, problem.FromStatus(http.StatusBadRequest, msgKeyRequired))

				return
			}
			c.Next()

			return
		}
		if !validIdempotencyKey(key) {
			ginlib.AbortProblem(c, problem.FromStatus(http.StatusBadRequest, msgKeyInvalid))

			return
		}
		owner, ok := cfg.Owner(c)
		if !ok {
			ginlib.AbortProblem(c, problem.FromStatus(http.StatusUnauthorized, msgNoOwner))

			return
		}

		route := c.Request.Method + " " + c.FullPath()
		hash, err := requestHash(c, route, cfg.BodyLimit)
		if err != nil {
			ginlib.AbortProblem(c, ginlib.ValidationProblem(err, http.StatusBadRequest))

			return
		}

		claim, existing, err := cfg.Store.Reserve(c.Request.Context(), key, owner, route, hash)
		if err != nil {
			cfg.Logger.ErrorContext(c.Request.Context(), "idempotency reserve failed",
				"error", err, problem.CorrelationIDKey, ginlib.CorrelationID(c))
			ginlib.AbortProblem(c, problem.FromStatus(http.StatusServiceUnavailable, msgStoreDown))

			return
		}
		if existing != nil {
			replayOrReject(c, existing, hash)

			return
		}

		cfg.run(c, claim)
	}
}

func (cfg Config[C]) withDefaults() Config[C] {
	if cfg.Header == "" {
		cfg.Header = ginlib.DefaultIdempotencyHeader
	}
	if cfg.BodyLimit <= 0 {
		cfg.BodyLimit = DefaultBodyLimit
	}
	if cfg.ResponseLimit <= 0 {
		cfg.ResponseLimit = DefaultResponseLimit
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Release == nil {
		cfg.Release = defaultRelease
	}

	return cfg
}

func defaultRelease(status int) bool {
	return status == http.StatusUnauthorized ||
		status == http.StatusForbidden ||
		status == http.StatusTooManyRequests ||
		status >= http.StatusInternalServerError
}

// run executes the handler as the owner of claim, then stores or releases.
func (cfg Config[C]) run(c *gin.Context, claim C) {
	capture := &captureWriter{ResponseWriter: c.Writer, limit: cfg.ResponseLimit}
	c.Writer = capture

	finished := false
	defer func() {
		if !finished { // the handler panicked: free the key, let the panic continue
			cfg.release(c, claim)
		}
	}()
	c.Next()
	finished = true

	status := capture.Status()
	switch {
	case cfg.Release(status):
		cfg.release(c, claim)
	case capture.overflow:
		cfg.Logger.WarnContext(c.Request.Context(), logResponseSize,
			"limit", cfg.ResponseLimit, problem.CorrelationIDKey, ginlib.CorrelationID(c))
		cfg.release(c, claim)
	default:
		cfg.complete(c, claim, status, capture)
	}
}

func (cfg Config[C]) complete(c *gin.Context, claim C, status int, w *captureWriter) {
	// A client that hung up must not stop the outcome being recorded, but the
	// write itself must still be bounded.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), defaultStoreTimeout)
	defer cancel()
	err := cfg.Store.Complete(ctx, claim, status, w.Header().Get(ginlib.HeaderContentType), w.body.Bytes())
	cfg.logOutcome(c, opComplete, err)
}

func (cfg Config[C]) release(c *gin.Context, claim C) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), defaultStoreTimeout)
	defer cancel()
	err := cfg.Store.Release(ctx, claim)
	cfg.logOutcome(c, opRelease, err)
}

func (cfg Config[C]) logOutcome(c *gin.Context, op string, err error) {
	switch {
	case err == nil:
	case errors.Is(err, idempotency.ErrLostClaim):
		cfg.Logger.WarnContext(c.Request.Context(), "idempotency claim lost",
			"op", op, problem.CorrelationIDKey, ginlib.CorrelationID(c))
	case op == opComplete:
		cfg.Logger.ErrorContext(c.Request.Context(), "idempotency complete failed",
			"error", err, problem.CorrelationIDKey, ginlib.CorrelationID(c))
	default:
		cfg.Logger.ErrorContext(c.Request.Context(), "idempotency release failed",
			"error", err, problem.CorrelationIDKey, ginlib.CorrelationID(c))
	}
}

// replayOrReject answers a request whose key is already held.
func replayOrReject(c *gin.Context, rec *idempotency.Record, hash string) {
	switch {
	case rec.RequestHash != hash:
		ginlib.AbortProblem(c, problem.FromStatus(http.StatusUnprocessableEntity, msgKeyReused))
	case rec.Status == idempotency.StatusCompleted:
		c.Header(ginlib.HeaderIdempotencyReplayed, "true")
		if rec.ResponseContentType != "" {
			c.Header(ginlib.HeaderContentType, rec.ResponseContentType)
		}
		c.Abort()
		c.Writer.WriteHeader(rec.ResponseStatus)
		_, _ = c.Writer.Write(rec.ResponseBody)
	default:
		c.Header("Retry-After", "1")
		ginlib.AbortProblem(c, problem.FromStatus(http.StatusConflict, msgKeyInFlight))
	}
}

// requestHash fingerprints the route and body so a reused key with a different
// request is detected. It restores the body for the handler.
func requestHash(c *gin.Context, route string, limit int64) (string, error) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	if err != nil {
		return "", err //nolint:wrapcheck // ValidationProblem inspects it with errors.As
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))

	sum := sha256.New()
	sum.Write([]byte(route))
	sum.Write([]byte{0})
	sum.Write([]byte(strconv.Itoa(len(body))))
	sum.Write([]byte{0})
	sum.Write(body)

	return hex.EncodeToString(sum.Sum(nil)), nil
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func validIdempotencyKey(key string) bool {
	if key == "" || len(key) > maxIdempotencyKeyLen {
		return false
	}
	for i := range len(key) {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}

	return true
}

func (w *captureWriter) Write(b []byte) (int, error) {
	w.record(b)

	return w.ResponseWriter.Write(b) //nolint:wrapcheck // pass-through
}

func (w *captureWriter) WriteString(s string) (int, error) {
	w.record([]byte(s))

	return w.ResponseWriter.WriteString(s) //nolint:wrapcheck // pass-through
}

func (w *captureWriter) record(b []byte) {
	if w.overflow {
		return
	}
	if w.body.Len()+len(b) > w.limit {
		w.overflow = true
		w.body.Reset()

		return
	}
	w.body.Write(b)
}
