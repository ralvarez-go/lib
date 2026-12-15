package fileio

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Options configures [WriteFileFunc].
type Options struct {
	// TempPattern is passed to os.CreateTemp in the destination directory;
	// empty uses ".<base>.tmp-*".
	TempPattern string
	// Perm is the mode for a newly created file; zero defaults to 0o600.
	Perm fs.FileMode
	// PreserveExisting keeps the permission bits of an existing target file
	// instead of applying Perm.
	PreserveExisting bool
}

// WriteFileAtomic writes data to path by creating a temporary file in the same
// directory, applying perm, syncing, closing and renaming it over path, then
// syncing the directory. The parent directory must already exist.
func WriteFileAtomic(path string, data []byte, perm fs.FileMode) error {
	return WriteFileFunc(path, func(w io.Writer) error {
		if _, err := w.Write(data); err != nil {
			return fmt.Errorf("write data: %w", err)
		}
		return nil
	}, Options{Perm: perm})
}

// WriteFileFunc writes to path atomically through a temporary file in the same
// directory. It calls write, applies the permission mode, syncs, closes and
// renames over path, then syncs the directory. The parent directory must
// already exist.
func WriteFileFunc(path string, write func(io.Writer) error, opts Options) (err error) {
	if write == nil {
		return errors.New("fileio: nil write callback")
	}
	perm := opts.Perm.Perm()
	if perm == 0 {
		perm = 0o600
	}
	if opts.PreserveExisting {
		if info, statErr := os.Stat(path); statErr == nil {
			perm = info.Mode().Perm()
		}
	}
	pattern := opts.TempPattern
	if pattern == "" {
		pattern = "." + filepath.Base(path) + ".tmp-*"
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if err = write(tmp); err != nil {
		return fmt.Errorf("write temporary file: %w", err)
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("set permissions: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("flush temporary file: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}
	if err = os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	if dirFile, openErr := os.Open(dir); openErr == nil {
		_ = dirFile.Sync()
		_ = dirFile.Close()
	}
	return nil
}
