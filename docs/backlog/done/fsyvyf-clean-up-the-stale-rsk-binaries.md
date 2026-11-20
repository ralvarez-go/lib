---
title: Clean up the stale rsk binaries
priority: p3
section: tooling
---
Two stale installs shadow the pinned `github:ralvarez-ai/ralvaskills = "3.9.1"`:

- a `.../ralvaskills/3.6.0` directory at the front of a session's PATH (clears in a fresh shell);
- `~/.local/bin/rsk`, a manual build of `3.2.2-0.20261002...+dirty` from October.

`mise exec -- rsk --version` resolves 3.9.1 correctly, so this is hygiene rather than breakage.
Delete the manual binary and let the shim win.

### Done 2026-11-20
- `~/.local/bin/rsk` (22 MB, manual build of 3.2.2-0.20261002…+dirty) deleted.
- `which rsk` now resolves the pinned shim: `rsk 3.9.1 (rev e3cc191, built 2026-11-12)`.
- The stale `3.6.0` directory was in a session PATH and clears in a fresh shell; nothing to remove.
