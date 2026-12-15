# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Unreleased

## [0.2.0] - 2026-12-15
### Added
- `WriteFileFunc` and `Options`: streaming writer callback, custom temp pattern, optional
  `PreserveExisting` mode preservation and zero-perm default (0o600); `WriteFileAtomic` now shares
  the same implementation.

## [0.1.0] - 2026-12-15
### Added
- `WriteFileAtomic`: write data through a synced temporary file in the destination directory,
  apply permissions, rename it into place and sync the directory.
