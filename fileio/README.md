# fileio

Atomic file writes shared by the house CLIs and stores, so a crash cannot leave a half-written
state or registry file. Stdlib-only.

## What it provides

- **`WriteFileAtomic(path, data, perm)`**: creates a temporary file in the destination directory,
  applies `perm`, writes and fsyncs the data, closes and renames it over `path`, then syncs the
  directory.

## Usage

```go
if err := fileio.WriteFileAtomic(path, data, 0o600); err != nil {
	return fmt.Errorf("save state: %w", err)
}
```

The parent directory must already exist; the helper does not create it or choose its mode. The
temporary file lives beside the destination so the rename stays on one filesystem, and failures
remove it before returning.
