// Package storetest is the contract every secrets.Store must satisfy, run against an adapter by
// its own tests.
package storetest

import (
	"bytes"
	"errors"
	"testing"

	"go.ralva.dev/lib/secrets"
)

// testSecretName is the shared valid secret key used across contract subtests.
const testSecretName = "app/key"

// Run runs the contract against stores made by newStore; each subtest gets a fresh, empty store.
func Run(t *testing.T, newStore func(t *testing.T) secrets.Store) {
	t.Helper()

	t.Run("a stored value is read back", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		if err := store.Put(t.Context(), testSecretName, []byte("private")); err != nil {
			t.Fatalf("Put: %v", err)
		}
		got, err := store.Get(t.Context(), testSecretName)
		if err != nil || !bytes.Equal(got, []byte("private")) {
			t.Fatalf("Get = %q, %v; want private", got, err)
		}
	})

	t.Run("binary values survive", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		value := []byte{0x00, 0xff, '\n', 0x7f, 0x80}
		if err := store.Put(t.Context(), "app/bin", value); err != nil {
			t.Fatalf("Put: %v", err)
		}
		if got, err := store.Get(t.Context(), "app/bin"); err != nil || !bytes.Equal(got, value) {
			t.Fatalf("Get = %v, %v; want %v", got, err, value)
		}
	})

	t.Run("put replaces", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		if err := store.Put(t.Context(), testSecretName, []byte("one")); err != nil {
			t.Fatalf("Put one: %v", err)
		}
		if err := store.Put(t.Context(), testSecretName, []byte("two")); err != nil {
			t.Fatalf("Put two: %v", err)
		}
		if got, err := store.Get(t.Context(), testSecretName); err != nil || string(got) != "two" {
			t.Fatalf("Get = %q, %v; want two", got, err)
		}
	})

	t.Run("a missing name is ErrNotFound", func(t *testing.T) {
		t.Parallel()
		if _, err := newStore(t).Get(t.Context(), "app/none"); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("Get err = %v, want ErrNotFound", err)
		}
	})

	t.Run("delete removes, and deleting nothing is fine", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		if err := store.Put(t.Context(), testSecretName, []byte("x")); err != nil {
			t.Fatalf("Put: %v", err)
		}
		if err := store.Delete(t.Context(), testSecretName); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := store.Get(t.Context(), testSecretName); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("Get after Delete err = %v, want ErrNotFound", err)
		}
		if err := store.Delete(t.Context(), testSecretName); err != nil {
			t.Fatalf("second Delete: %v", err)
		}
	})

	t.Run("bad names are refused", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		for _, name := range []string{"", "/abs", "trail/", "a//b", "a/../b", "."} {
			if err := store.Put(t.Context(), name, []byte("x")); !errors.Is(err, secrets.ErrInvalidName) {
				t.Errorf("Put(%q) err = %v, want ErrInvalidName", name, err)
			}
		}
	})
}
