package fileio_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.ralva.dev/lib/fileio"
)

func TestWriteFileAtomicCreatesFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := fileio.WriteFileAtomic(path, []byte("port = 8080\n"), 0o600); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if string(data) != "port = 8080\n" {
		t.Fatalf("data = %q", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat written file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
	assertNoTempFiles(t, dir)
}

func TestWriteFileAtomicReplacesFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	//nolint:gosec // test seeds non-0600 file to verify atomic replacement sets 0600
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	if err := fileio.WriteFileAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read replaced file: %v", err)
	}
	if string(data) != "new" {
		t.Fatalf("data = %q, want new", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat replaced file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
	assertNoTempFiles(t, dir)
}

func TestWriteFileAtomicMissingDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "missing", "state.json")
	if err := fileio.WriteFileAtomic(path, []byte("data"), 0o600); err == nil {
		t.Fatal("expected an error for a missing parent directory")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file should not exist, stat err = %v", err)
	}
}

func TestWriteFileAtomicCleansUpAfterRenameFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "target")
	if err := os.Mkdir(path, 0o750); err != nil {
		t.Fatalf("seed target directory: %v", err)
	}
	if err := fileio.WriteFileAtomic(path, []byte("data"), 0o600); err == nil {
		t.Fatal("expected an error replacing a directory")
	}
	assertNoTempFiles(t, dir)
}

func TestWriteFileFuncStreamsWithCustomPattern(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	err := fileio.WriteFileFunc(path, func(w io.Writer) error {
		return writeAll(w, "{\"a\":1}\n", "second line\n")
	}, fileio.Options{Perm: 0o640, TempPattern: ".example-*.tmp"})
	if err != nil {
		t.Fatalf("WriteFileFunc: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if string(data) != "{\"a\":1}\nsecond line\n" {
		t.Fatalf("data = %q", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat written file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("mode = %o, want 640", got)
	}
	assertNoTempFiles(t, dir)
}

func TestWriteFileFuncDefaultPerm(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "default-perm")
	if err := fileio.WriteFileFunc(path, func(w io.Writer) error {
		return writeAll(w, "data")
	}, fileio.Options{}); err != nil {
		t.Fatalf("WriteFileFunc: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat written file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
}

func TestWriteFileFuncPreserveExisting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.md")
	//nolint:gosec // test asserts PreserveExisting keeps 0644 mode
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	if err := fileio.WriteFileFunc(path, func(w io.Writer) error {
		return writeAll(w, "new")
	}, fileio.Options{Perm: 0o600, PreserveExisting: true}); err != nil {
		t.Fatalf("WriteFileFunc: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat replaced file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o644 {
		t.Fatalf("mode = %o, want 644 preserved", got)
	}
	fresh := filepath.Join(dir, "fresh.md")
	if err := fileio.WriteFileFunc(fresh, func(w io.Writer) error {
		return writeAll(w, "new")
	}, fileio.Options{Perm: 0o640, PreserveExisting: true}); err != nil {
		t.Fatalf("WriteFileFunc fresh: %v", err)
	}
	freshInfo, err := os.Stat(fresh)
	if err != nil {
		t.Fatalf("stat fresh file: %v", err)
	}
	if got := freshInfo.Mode().Perm(); got != 0o640 {
		t.Fatalf("fresh mode = %o, want 640", got)
	}
}

func TestWriteFileFuncWriteErrorLeavesTargetUntouched(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "untouched.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	wantErr := errors.New("writer failed")
	err := fileio.WriteFileFunc(path, func(w io.Writer) error {
		_, _ = io.WriteString(w, "partial")
		return wantErr
	}, fileio.Options{Perm: 0o600})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(data) != "original\n" {
		t.Fatalf("target changed to %q", data)
	}
	assertNoTempFiles(t, dir)
}

func writeAll(w io.Writer, parts ...string) error {
	for _, part := range parts {
		if _, err := io.WriteString(w, part); err != nil {
			return fmt.Errorf("write test content: %w", err)
		}
	}
	return nil
}

func TestWriteFileFuncRejectsNilWrite(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "unused")
	if err := fileio.WriteFileFunc(path, nil, fileio.Options{}); err == nil {
		t.Fatal("expected an error for a nil write callback")
	}
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Fatalf("leftover temp file %q in %s", entry.Name(), dir)
		}
	}
}
