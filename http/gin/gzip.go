package ginkit

import (
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

// GzipConfig tunes Gzip. The zero value compresses every compressible response
// at the default level with gin-contrib/gzip's default excluded extensions.
type GzipConfig struct {
	// ExcludeExtensions skips responses whose path ends with one of these
	// extensions, for example ".png" or ".webp". Nil means
	// gzip.DefaultExcludedExtentions.
	ExcludeExtensions []string

	// MinLength is the smallest response body, in bytes, gzip bothers
	// compressing; below it the compression overhead can exceed the savings.
	// Zero or negative means gin-contrib/gzip's own default.
	MinLength int

	// Level is the compression level, from gzip.BestSpeed to
	// gzip.BestCompression. Zero means gzip.DefaultCompression.
	Level int
}

// Gzip returns middleware that compresses responses over the configured
// minimum length. It leaves 4xx/5xx bodies, already-encoded responses and a
// 304's empty body untouched — see gin-contrib/gzip for the exact rules.
func Gzip(cfg GzipConfig) gin.HandlerFunc {
	level := cfg.Level
	if level == 0 {
		level = gzip.DefaultCompression
	}

	opts := make([]gzip.Option, 0, 2)
	if cfg.MinLength > 0 {
		opts = append(opts, gzip.WithMinLength(cfg.MinLength))
	}
	if cfg.ExcludeExtensions != nil {
		opts = append(opts, gzip.WithExcludedExtensions(cfg.ExcludeExtensions))
	}

	return gzip.Gzip(level, opts...)
}
