// Package prefs is an optional file-backed store for the small settings a
// session remembers between runs: the chosen palette, and the last value
// entered per command field. It is a subpackage (like history) so only CLIs
// that want a prefs file pull in the code; the session depends on the small
// interfaces it satisfies, not on this package.
//
// It is the store, not the loader: declarative settings a user edits in a file
// are settings, which reads them from viper. This package writes what the user
// chose at the prompt and hands it back on the next run.
package prefs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sync"
)

// dirMode keeps the config directory private to the user and their group.
const dirMode = 0o750

type (
	// Store is a file-backed prefs store: the chosen theme name and the last
	// value entered per command field, saved atomically. Its zero value is not
	// usable; call Open.
	Store struct {
		data file
		err  error
		path string
		mu   sync.Mutex
	}

	// file is the on-disk shape: a struct, not a map, so fields can be added
	// later without a migration. Values is keyed by command path, then field.
	file struct {
		Values map[string]map[string]string `json:"values,omitempty"`
		Theme  string                       `json:"theme,omitempty"`
	}
)

// Open loads the store at path. A missing file is an empty store; an unreadable
// or malformed file is an error. The file and its parent directory are created
// on the first write.
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: file{Values: map[string]map[string]string{}}}
	if err := s.load(); err != nil {
		return nil, err
	}

	return s, nil
}

// DefaultPath returns the conventional store path for app,
// <user config dir>/<app>/prefs.json.
func DefaultPath(app string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config dir: %w", err)
	}

	return filepath.Join(dir, app, "prefs.json"), nil
}

// Theme returns the remembered theme name, or "".
func (s *Store) Theme() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.data.Theme
}

// SetTheme remembers name and saves. Saving is best-effort because the session
// interfaces have no error to return; a failure is kept for Err.
func (s *Store) SetTheme(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Theme = name
	s.err = s.save()
}

// Values returns a copy of the values remembered for command, keyed by field
// name. The result is safe to mutate.
func (s *Store) Values(command string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make(map[string]string, len(s.data.Values[command]))
	maps.Copy(out, s.data.Values[command])

	return out
}

// SetValue remembers value for command's field, creating the command entry as
// needed. An empty value forgets the field instead. Saving is best-effort.
func (s *Store) SetValue(command, field, value string) {
	if command == "" || field == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if value == "" {
		s.forget(command, field)
		s.err = s.save()

		return
	}
	if s.data.Values == nil {
		s.data.Values = map[string]map[string]string{}
	}
	if s.data.Values[command] == nil {
		s.data.Values[command] = map[string]string{}
	}
	s.data.Values[command][field] = value
	s.err = s.save()
}

// Err returns the last save error, or nil. It exists because SetTheme/SetValue
// cannot report one.
func (s *Store) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.err
}

// forget drops command's entry for field, and the command itself when empty.
func (s *Store) forget(command, field string) {
	fields, ok := s.data.Values[command]
	if !ok {
		return
	}
	delete(fields, field)
	if len(fields) == 0 {
		delete(s.data.Values, command)
	}
}

// load reads the file, treating a missing one as empty.
func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read prefs %s: %w", s.path, err)
	}

	var stored file
	if err := json.Unmarshal(data, &stored); err != nil {
		return fmt.Errorf("parse prefs %s: %w", s.path, err)
	}
	if stored.Values == nil {
		stored.Values = map[string]map[string]string{}
	}
	s.data = stored

	return nil
}

// save writes the store atomically, via a temp file and rename, so a crash
// can't leave a half-written file.
func (s *Store) save() error {
	data, err := json.Marshal(s.data)
	if err != nil {
		return fmt.Errorf("encode prefs: %w", err)
	}

	dir := filepath.Dir(s.path)
	if mkdirErr := os.MkdirAll(dir, dirMode); mkdirErr != nil {
		return fmt.Errorf("create prefs dir %s: %w", dir, mkdirErr)
	}

	tmp, err := os.CreateTemp(dir, ".prefs-*.tmp")
	if err != nil {
		return fmt.Errorf("create prefs temp file: %w", err)
	}
	if _, writeErr := tmp.Write(data); writeErr != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write prefs: %w", writeErr)
	}
	if closeErr := tmp.Close(); closeErr != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("close prefs temp file: %w", closeErr)
	}
	if renameErr := os.Rename(tmp.Name(), s.path); renameErr != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("replace prefs %s: %w", s.path, renameErr)
	}

	return nil
}
