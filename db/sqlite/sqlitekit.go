// Package sqlitekit is the one way to open SQLite databases with the pure Go
// modernc.org/sqlite driver (no cgo) and sane per-connection pragmas.
//
// PRAGMAs run through db.Exec only affect the single pooled connection that
// happened to execute them. sqlitekit instead encodes every pragma in the DSN
// as modernc "_pragma=name(value)" parameters, which the driver applies to
// every connection it opens. The mattn-style shorthands ("_journal_mode=WAL")
// are silently ignored by older modernc releases (up to at least v1.52.0) and
// only honored from a later one (verified on v1.60.1); see DSN.
//
// The package has no dependency besides the driver. Embedded goose migrations
// live in the migrate subpackage so consumers that never migrate do not
// import goose.
package sqlitekit

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// DriverName is the database/sql driver name registered by modernc.org/sqlite.
const DriverName = "sqlite"

const (
	// DefaultBusyTimeout is the busy timeout used when Config.BusyTimeout is zero.
	DefaultBusyTimeout = 5 * time.Second

	// memoryNameBytes is the random byte count of a shared in-memory database name.
	memoryNameBytes = 8
)

// Journal modes. JournalWAL is the zero value.
const (
	// JournalWAL is write-ahead logging: readers do not block the writer.
	JournalWAL JournalMode = iota
	// JournalDelete is SQLite's rollback-journal default.
	JournalDelete
	// JournalTruncate truncates the rollback journal instead of deleting it.
	JournalTruncate
	// JournalPersist keeps the rollback journal file between transactions.
	JournalPersist
	// JournalMemory keeps the rollback journal in memory.
	JournalMemory
	// JournalOff disables the rollback journal; a crash can corrupt the database.
	JournalOff
)

// Synchronous levels. SynchronousNormal is the zero value.
const (
	// SynchronousNormal syncs at the most critical moments; safe with WAL.
	SynchronousNormal Synchronous = iota
	// SynchronousFull syncs after every transaction.
	SynchronousFull
	// SynchronousExtra is FULL plus an extra directory sync.
	SynchronousExtra
	// SynchronousOff never syncs; fastest, unsafe on power loss.
	SynchronousOff
)

// ErrPathEmpty is returned by Open and DSN-based helpers when path is empty.
var ErrPathEmpty = errors.New("sqlitekit: path is required")

// JournalMode selects the journal_mode pragma. The zero value is WAL.
type JournalMode uint8

// Synchronous selects the synchronous pragma. The zero value is NORMAL, the
// recommended pairing with WAL.
type Synchronous uint8

// Config tunes how a database is opened. Every zero value is the safe choice,
// so Config{} is a good default: WAL, synchronous NORMAL, foreign keys on, a
// 5 second busy timeout and a single connection.
type Config struct {
	// BusyTimeout is how long a connection waits on a locked database before
	// SQLITE_BUSY. Zero means DefaultBusyTimeout; a negative value disables
	// the wait (busy_timeout 0). It is rounded down to whole milliseconds.
	BusyTimeout time.Duration
	// MaxOpenConns caps the pool. Zero means 1, which serializes access and
	// sidesteps SQLITE_BUSY for single-process use. Raise it for read-heavy
	// WAL workloads.
	MaxOpenConns int
	// Journal is the journal_mode. The zero value is JournalWAL. It is ignored
	// by OpenMemory, where only MEMORY or OFF are meaningful.
	Journal JournalMode
	// Synchronous is the synchronous level. The zero value is SynchronousNormal.
	Synchronous Synchronous
	// DisableForeignKeys turns foreign_keys off. The field is negative-named so
	// the zero value keeps foreign-key enforcement on; SQLite's own default is off.
	DisableForeignKeys bool
}

// String returns the SQLite keyword for m, for example "WAL".
func (m JournalMode) String() string {
	switch m {
	case JournalWAL:
		return "WAL"
	case JournalDelete:
		return "DELETE"
	case JournalTruncate:
		return "TRUNCATE"
	case JournalPersist:
		return "PERSIST"
	case JournalMemory:
		return "MEMORY"
	case JournalOff:
		return "OFF"
	default:
		return "WAL"
	}
}

// String returns the SQLite keyword for s, for example "NORMAL".
func (s Synchronous) String() string {
	switch s {
	case SynchronousNormal:
		return "NORMAL"
	case SynchronousFull:
		return "FULL"
	case SynchronousExtra:
		return "EXTRA"
	case SynchronousOff:
		return "OFF"
	default:
		return "NORMAL"
	}
}

// busyMillis resolves BusyTimeout to milliseconds.
func (c Config) busyMillis() int64 {
	switch {
	case c.BusyTimeout == 0:
		return DefaultBusyTimeout.Milliseconds()
	case c.BusyTimeout < 0:
		return 0
	default:
		return c.BusyTimeout.Milliseconds()
	}
}

// maxConns resolves MaxOpenConns.
func (c Config) maxConns() int {
	if c.MaxOpenConns <= 0 {
		return 1
	}

	return c.MaxOpenConns
}

// pragmas returns the per-connection "_pragma" values in application order:
// busy_timeout first so later pragmas wait on a locked database.
func (c Config) pragmas(memory bool) []string {
	fk := "on"
	if c.DisableForeignKeys {
		fk = "off"
	}
	p := []string{"busy_timeout(" + strconv.FormatInt(c.busyMillis(), 10) + ")"}
	if !memory {
		p = append(p, "journal_mode("+c.Journal.String()+")")
	}
	p = append(p, "synchronous("+c.Synchronous.String()+")", "foreign_keys("+fk+")")

	return p
}

// query renders pragmas as a URL query string with unescaped parentheses,
// which the driver parses literally.
func query(pragmas []string, extra ...string) string {
	parts := make([]string, 0, len(pragmas)+len(extra))
	for _, p := range pragmas {
		parts = append(parts, "_pragma="+p)
	}

	return strings.Join(append(parts, extra...), "&")
}

// DSN builds the modernc DSN for the database file at path. It has the form
// "file:<path>?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&...". The
// driver runs each _pragma on every connection it opens, unlike a PRAGMA
// statement sent through db.Exec, which only affects one pooled connection.
//
// Only the _pragma spelling works on every modernc release. The mattn style
// "_journal_mode=WAL" and "_busy_timeout=5000" parameters are ignored without
// an error by modernc v1.52.0 and older, leaving SQLite's defaults (rollback
// journal, no busy timeout), while v1.60.1 honors them (see
// TestMattnStyleDSNOnCurrentDriver). path may be a plain file path; the
// characters '%', '?' and '#' are escaped.
func DSN(path string, cfg Config) string {
	return "file:" + escapePath(path) + "?" + query(cfg.pragmas(false))
}

// escapePath percent-encodes the characters that would end or alter the URI path.
func escapePath(path string) string {
	return strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(path)
}

// Open opens (creating it if absent) the SQLite database file at path with
// cfg's pragmas applied to every pooled connection, and verifies it with a
// ping so pragma or file errors surface here rather than on first use.
func Open(ctx context.Context, path string, cfg Config) (*sql.DB, error) {
	if path == "" {
		return nil, ErrPathEmpty
	}

	return openDSN(ctx, DSN(path, cfg), cfg)
}

// OpenMemory opens a private in-memory database for tests. It uses a uniquely
// named shared-cache in-memory database ("file:<random>?mode=memory&cache=shared"),
// so every pooled connection sees the same data while different OpenMemory
// calls stay isolated from each other. The data lives until db.Close, provided
// at least one connection stays open; with the default MaxOpenConns of 1 the
// single connection is kept for the life of the pool. Journal is ignored.
func OpenMemory(ctx context.Context, cfg Config) (*sql.DB, error) {
	var b [memoryNameBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, fmt.Errorf("sqlitekit: memory name: %w", err)
	}
	dsn := "file:" + url.PathEscape("sqlitekit-"+hex.EncodeToString(b[:])) + "?" +
		query(cfg.pragmas(true), "mode=memory", "cache=shared")

	return openDSN(ctx, dsn, cfg)
}

// openDSN opens dsn, sizes the pool and pings.
func openDSN(ctx context.Context, dsn string, cfg Config) (*sql.DB, error) {
	db, err := sql.Open(DriverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlitekit: open: %w", err)
	}
	n := cfg.maxConns()
	db.SetMaxOpenConns(n)
	db.SetMaxIdleConns(n)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("sqlitekit: ping: %w", err)
	}

	return db, nil
}
