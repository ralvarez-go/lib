package memory_test

import (
	"testing"

	"go.ralva.dev/lib/secrets"
	"go.ralva.dev/lib/secrets/memory"
	"go.ralva.dev/lib/secrets/storetest"
)

func TestContract(t *testing.T) {
	t.Parallel()
	storetest.Run(t, func(*testing.T) secrets.Store { return memory.New() })
}

func TestACallerCannotChangeWhatIsStored(t *testing.T) {
	t.Parallel()
	store := memory.New()
	value := []byte("secret")
	_ = store.Put(t.Context(), "a/b", value)
	value[0] = 'X'

	got, _ := store.Get(t.Context(), "a/b")
	if string(got) != "secret" {
		t.Fatalf("stored value changed to %q", got)
	}
	got[0] = 'Y'
	again, _ := store.Get(t.Context(), "a/b")
	if string(again) != "secret" {
		t.Fatalf("a returned slice aliased the store: %q", again)
	}
}
