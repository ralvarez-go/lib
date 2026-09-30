package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenMissingFileIsEmpty(t *testing.T) {
	t.Parallel()

	store, err := Open(filepath.Join(t.TempDir(), "prefs.json"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if store.Theme() != "" || len(store.Values("app sync")) != 0 {
		t.Fatalf("a missing file should open empty, got %+v", store.data)
	}
}

func TestSetThemeAndValuesPersist(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "prefs.json")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.SetTheme("catppuccin")
	store.SetValue("app sync", "from", "2026-01-01")
	store.SetValue("app sync", "to", "+1w")
	if saveErr := store.Err(); saveErr != nil {
		t.Fatalf("save: %v", saveErr)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened.Theme() != "catppuccin" {
		t.Fatalf("Theme = %q, want catppuccin", reopened.Theme())
	}
	values := reopened.Values("app sync")
	if values["from"] != "2026-01-01" || values["to"] != "+1w" {
		t.Fatalf("Values = %v", values)
	}
	if !filepath.IsAbs(path) {
		t.Fatalf("path %q should be absolute", path)
	}
}

func TestSetValueEmptyForgets(t *testing.T) {
	t.Parallel()

	store, err := Open(filepath.Join(t.TempDir(), "prefs.json"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.SetValue("app", "x", "1")
	store.SetValue("app", "x", "")
	if got := store.Values("app"); len(got) != 0 {
		t.Fatalf("an empty value should forget the field, got %v", got)
	}
}

func TestValuesIsACopy(t *testing.T) {
	t.Parallel()

	store, err := Open(filepath.Join(t.TempDir(), "prefs.json"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.SetValue("app", "x", "1")
	values := store.Values("app")
	values["x"] = "mutated"
	if got := store.Values("app")["x"]; got != "1" {
		t.Fatalf("Values should return a copy, got %q", got)
	}
}

func TestOpenRejectsMalformedFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "prefs.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("Open should reject a malformed file")
	}
}

func TestDefaultPathUsesTheAppDir(t *testing.T) {
	t.Parallel()

	path, err := DefaultPath("devtrack")
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if filepath.Base(path) != "prefs.json" || filepath.Base(filepath.Dir(path)) != "devtrack" {
		t.Fatalf("DefaultPath = %q, want <config>/devtrack/prefs.json", path)
	}
}
