// Package memory is an in-memory secrets.Store for tests and for a service run without a vault.
package memory

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"go.ralva.dev/lib/secrets"
)

// Store is a secrets.Store held in memory. Values are copied in and out, so a caller cannot change
// what is stored by keeping the slice.
type Store struct {
	values map[string][]byte
	mu     sync.RWMutex
}

var _ secrets.Store = (*Store)(nil)

// New returns an empty store.
func New() *Store {
	return &Store{values: map[string][]byte{}}
}

// Put stores value under name.
func (s *Store) Put(_ context.Context, name string, value []byte) error {
	if !secrets.ValidName(name) {
		return fmt.Errorf("%w: %q", secrets.ErrInvalidName, name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[name] = append([]byte(nil), value...)

	return nil
}

// Get returns the value stored under name.
func (s *Store) Get(_ context.Context, name string) ([]byte, error) {
	if !secrets.ValidName(name) {
		return nil, fmt.Errorf("%w: %q", secrets.ErrInvalidName, name)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.values[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", secrets.ErrNotFound, name)
	}

	return append([]byte(nil), value...), nil
}

// Delete removes the value stored under name.
func (s *Store) Delete(_ context.Context, name string) error {
	if !secrets.ValidName(name) {
		return fmt.Errorf("%w: %q", secrets.ErrInvalidName, name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, name)

	return nil
}

// Names returns the stored names, for assertions in tests.
func (s *Store) Names() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	names := make([]string, 0, len(s.values))
	for name := range maps.Keys(s.values) {
		names = append(names, name)
	}

	return names
}
