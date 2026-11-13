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
