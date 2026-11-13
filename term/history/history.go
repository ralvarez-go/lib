// Package history is an optional file-backed session.History: it remembers the
// commands a user ran in a small JSON file, most recent first and capped, so a
// CLI doesn't hand-roll the same store. It is a subpackage so only CLIs that
// want the file store pull in the extra code.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// dirMode keeps the config directory private to the user and their group.
const dirMode = 0o750

type (
	// Store is a session.History backed by a JSON file: Recent and Record, with
	// every change saved atomically. Its zero value is not usable; call Open.
	Store struct {
		path   string
		err    error
		recent []string
		mu     sync.Mutex
		max    int
	}

	// Option tunes a Store.
	Option func(*Store)

	// file is the on-disk shape: a struct, not a bare array, so fields can be
	// added later without a migration.
	file struct {
		Recent []string `json:"recent"`
	}
)

// DefaultMax is how many commands the store keeps when no WithMax is given.
const DefaultMax = 20

// WithMax caps how many entries the store keeps; n <= 0 keeps every entry.
func WithMax(n int) Option {
	return func(s *Store) { s.max = max(n, 0) }
}

// Open loads the store at path. A missing file is an empty store; an unreadable
// or malformed file is an error. The file and its parent directory are created
// on the first Record.
func Open(path string, opts ...Option) (*Store, error) {
	s := &Store{path: path, max: DefaultMax}
	for _, opt := range opts {
		opt(s)
	}
	if err := s.load(); err != nil {
		return nil, err
	}

	return s, nil
}

// DefaultPath returns the conventional store path for app,
// <user config dir>/<app>/history.json.
func DefaultPath(app string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config dir: %w", err)
	}

	return filepath.Join(dir, app, "history.json"), nil
}

// Recent returns the remembered command paths, most recent first. The result is
// a copy, safe to mutate, and safe to call alongside Record.
func (s *Store) Recent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.recent)
}

// Record notes that path was run: it moves path to the front, drops a previous
// occurrence, caps the list, and saves. Saving is best-effort because
// session.History has no error to return; a failure is kept for Err.
func (s *Store) Record(path string) {
	if path == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.recent = s.trim(append([]string{path}, s.recent...))
	s.err = s.save()
}

// Err returns the last save error, or nil. It exists because Record cannot
// report one.
func (s *Store) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.err
}

// load reads and trims the file, treating a missing one as empty.
func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read history %s: %w", s.path, err)
	}

	var stored file
	if err := json.Unmarshal(data, &stored); err != nil {
		return fmt.Errorf("parse history %s: %w", s.path, err)
	}
	s.recent = s.trim(stored.Recent)

	return nil
}

// save writes the store atomically, via a temp file and rename, so a crash
// can't leave a half-written file.
func (s *Store) save() error {
	data, err := json.Marshal(file{Recent: s.recent})
	if err != nil {
		return fmt.Errorf("encode history: %w", err)
	}

	dir := filepath.Dir(s.path)
	if mkdirErr := os.MkdirAll(dir, dirMode); mkdirErr != nil {
		return fmt.Errorf("create history dir %s: %w", dir, mkdirErr)
	}

	tmp, err := os.CreateTemp(dir, ".history-*.tmp")
	if err != nil {
		return fmt.Errorf("create history temp file: %w", err)
	}
	if _, writeErr := tmp.Write(data); writeErr != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write history: %w", writeErr)
	}
	if closeErr := tmp.Close(); closeErr != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("close history temp file: %w", closeErr)
	}
	if renameErr := os.Rename(tmp.Name(), s.path); renameErr != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("replace history %s: %w", s.path, renameErr)
	}

	return nil
}

// trim removes empties and duplicates (keeping the first occurrence), then caps
// the list.
func (s *Store) trim(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
		if s.max > 0 && len(out) == s.max {
			break
		}
	}

	return out
}
