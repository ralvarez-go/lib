package history

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ralvarezdev/termkit/session"
)

// Store must satisfy the interface the session expects.
var _ session.History = (*Store)(nil)

func TestOpenMissingFileIsEmpty(t *testing.T) {
	t.Parallel()

	store, err := Open(filepath.Join(t.TempDir(), "history.json"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := store.Recent(); len(got) != 0 {
		t.Fatalf("Recent = %v, want empty", got)
	}
}

func TestRecordPersistsMostRecentFirst(t *testing.T) {
	t.Parallel()

	// A nested path also exercises creating the parent directory.
	path := filepath.Join(t.TempDir(), "nested", "history.json")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for _, command := range []string{"a", "b", "c"} {
		store.Record(command)
	}
	if storeErr := store.Err(); storeErr != nil {
		t.Fatalf("Err: %v", storeErr)
	}
	if got := store.Recent(); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Fatalf("Recent = %v, want [c b a]", got)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := reopened.Recent(); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Fatalf("reopened Recent = %v, want [c b a]", got)
	}
}

func TestRecordDeduplicatesAndCaps(t *testing.T) {
	t.Parallel()

	store, err := Open(filepath.Join(t.TempDir(), "history.json"), WithMax(2))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.Record("a")
	store.Record("b")
	store.Record("a")
	store.Record("c")

	if got := store.Recent(); !slices.Equal(got, []string{"c", "a"}) {
		t.Fatalf("Recent = %v, want [c a]", got)
	}
}

func TestRecentIsACopy(t *testing.T) {
	t.Parallel()

	store, err := Open(filepath.Join(t.TempDir(), "history.json"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.Record("a")

	got := store.Recent()
	got[0] = "mutated"
	if next := store.Recent(); next[0] != "a" {
		t.Fatalf("store changed through Recent: %v", next)
	}
}

func TestOpenRejectsMalformedFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("Open should reject a malformed file")
	}
}

func TestRecordReportsSaveFailure(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "blocked")
	store, err := Open(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	// Put a regular file where the store's parent directory should be, so
	// MkdirAll fails and Record cannot persist.
	if writeErr := os.WriteFile(dir, []byte("x"), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	store.Record("a")

	if store.Err() == nil {
		t.Fatal("Record should record a save failure in Err")
	}
	if got := store.Recent(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("Recent = %v, want the in-memory value kept", got)
	}
}

func TestDefaultPathUsesTheAppDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)

	got, err := DefaultPath("devtrack")
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if !strings.HasSuffix(got, filepath.Join("devtrack", "history.json")) {
		t.Fatalf("DefaultPath = %q", got)
	}
}
