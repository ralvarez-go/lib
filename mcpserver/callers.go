package mcpkit

import (
	"context"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

// Callers holds mutable per-caller state of type V, keyed by the verified
// TokenInfo.UserID of the request context. A single server process can serve
// many callers at once, so state must not be shared between them. A context
// with no verified caller maps to one shared key. State is in-memory only.
// It is safe for concurrent use; create it with NewCallers.
type Callers[V any] struct {
	state map[string]V
	mu    sync.RWMutex
}

// NewCallers returns an empty Callers.
func NewCallers[V any]() *Callers[V] {
	return &Callers[V]{state: map[string]V{}}
}

// callerKey identifies the caller ctx belongs to, or "" when ctx carries no
// verified caller.
func callerKey(ctx context.Context) string {
	if ti := auth.TokenInfoFromContext(ctx); ti != nil {
		return ti.UserID
	}

	return ""
}

// Get returns ctx's caller's value and whether one was set.
//
//nolint:ireturn // V is the caller's own type parameter, returning it is the point of a generic container
func (s *Callers[V]) Get(ctx context.Context) (V, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	v, ok := s.state[callerKey(ctx)]

	return v, ok
}

// Set stores v as ctx's caller's value.
func (s *Callers[V]) Set(ctx context.Context, v V) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state[callerKey(ctx)] = v
}

// Delete removes ctx's caller's value, so a caller that logs out or whose
// session ends does not leave state behind. It is a no-op when none was set.
func (s *Callers[V]) Delete(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.state, callerKey(ctx))
}
