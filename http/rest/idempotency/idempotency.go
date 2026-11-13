// Package idempotency defines the contract between Idempotency-Key HTTP
// middleware and the store that remembers claims and responses, so a router
// adapter (gin) and a storage backend (postgres) agree on one shape without
// importing each other. It is stdlib only.
package idempotency

import (
	"context"
	"errors"
)

// Record states.
const (
	// StatusPending means a request holds the key and has not finished.
	StatusPending Status = "pending"
	// StatusCompleted means the response is stored and can be replayed.
	StatusCompleted Status = "completed"
)

// ErrLostClaim means a claim no longer owns its key: it completed or was
// released already, or it timed out and another request took the key over.
var ErrLostClaim = errors.New("idempotency: claim lost")

// Status is the state of a stored idempotency record.
type Status string

// Record describes an earlier attempt that holds the key.
type Record struct {
	Status              Status
	RequestHash         string
	ResponseContentType string
	ResponseBody        []byte
	ResponseStatus      int
}

// Store persists claims and outcomes. C is the store's own claim token, which
// the middleware only passes back to Complete or Release.
type Store[C any] interface {
	// Reserve claims (key, owner, route) for a new request. A nil Record means
	// the caller owns the key; otherwise the Record describes the attempt that
	// holds it.
	Reserve(ctx context.Context, key, owner, route, requestHash string) (C, *Record, error)
	// Complete stores the final response. It returns ErrLostClaim when the
	// claim no longer owns the key.
	Complete(ctx context.Context, claim C, status int, contentType string, body []byte) error
	// Release drops a pending claim so the next attempt runs fresh. It returns
	// ErrLostClaim when the claim no longer owns the key.
	Release(ctx context.Context, claim C) error
}
