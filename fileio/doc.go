// Package fileio provides atomic file writes shared by the house CLIs and
// stores: data goes to a temporary file in the destination directory, is
// synced and renamed over the target, and the directory is synced.
package fileio
