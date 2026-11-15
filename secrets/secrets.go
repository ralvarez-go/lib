// Package secrets is the contract for a store of secrets that a service creates or reads at run
// time: a VAPID private key generated when an application is registered, say. It is not for
// secrets an operator places by hand; those stay files read by reference.
//
// A Store holds one value per name. The OpenBao adapter is in the openbao package, an in-memory
// one for tests in memory, and the contract tests in storetest. The module imports only the
// standard library.
package secrets

import (
	"context"
	"errors"
)

// Store keeps named secret values. Names are slash-separated paths such as
// "notifier/repuestos/vapid"; the adapter decides where they live. Implementations are safe for
// concurrent use.
type Store interface {
	// Put stores value under name, replacing what was there.
	Put(ctx context.Context, name string, value []byte) error
	// Get returns the value stored under name, or ErrNotFound.
	Get(ctx context.Context, name string) ([]byte, error)
	// Delete removes the value stored under name. Deleting a name that holds nothing is not an
	// error, so a retry after a timeout is safe.
	Delete(ctx context.Context, name string) error
}

// Sentinel errors, compared with errors.Is.
var (
	// ErrNotFound is returned by Get when nothing is stored under the name.
	ErrNotFound = errors.New("secrets: not found")
	// ErrUnavailable is returned when the store cannot answer: it is unreachable, sealed, or
	// refused the credentials. The caller may retry later; the value's state is unknown.
	ErrUnavailable = errors.New("secrets: store unavailable")
	// ErrInvalidName is returned for a name that is empty, absolute, or climbs out of its prefix.
	ErrInvalidName = errors.New("secrets: invalid name")
)

// ValidName reports whether name is a usable secret name: non-empty, made of slash-separated
// segments, none of them empty, "." or "..", with no leading or trailing slash.
func ValidName(name string) bool {
	if name == "" || name[0] == '/' || name[len(name)-1] == '/' {
		return false
	}
	start := 0
	for i := 0; i <= len(name); i++ {
		if i < len(name) && name[i] != '/' {
			continue
		}
		segment := name[start:i]
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
		start = i + 1
	}

	return true
}
