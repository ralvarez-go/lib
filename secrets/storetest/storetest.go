// Package storetest is the contract every secrets.Store must satisfy, run against an adapter by
// its own tests.
package storetest

import (
	"bytes"
	"errors"
	"testing"

	"go.ralva.dev/lib/secrets"
)

// Run runs the contract against stores made by newStore; each subtest gets a fresh, empty store.
func Run(t *testing.T, newStore func(t *testing.T) secrets.Store) {
	t.Helper()

	t.Run("a stored value is read back", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		if err := store.Put(t.Context(), "app/key", []byte("private")); err != nil {
			t.Fatalf("Put: %v", err)
		}
		got, err := store.Get(t.Context(), "app/key")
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
		_ = store.Put(t.Context(), "app/key", []byte("one"))
		_ = store.Put(t.Context(), "app/key", []byte("two"))
		if got, _ := store.Get(t.Context(), "app/key"); string(got) != "two" {
			t.Fatalf("Get = %q, want two", got)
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
		_ = store.Put(t.Context(), "app/key", []byte("x"))
		if err := store.Delete(t.Context(), "app/key"); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := store.Get(t.Context(), "app/key"); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("Get after Delete err = %v, want ErrNotFound", err)
		}
		if err := store.Delete(t.Context(), "app/key"); err != nil {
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
