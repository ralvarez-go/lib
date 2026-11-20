---
title: Move GOMODCACHE off the btrfs secondary disk
priority: p2
section: tooling
---
`GOMODCACHE=/mnt/secondary/dev-cache/go-mod` answers

    go.ralva.dev/lib/config/viper: module go.ralva.dev/lib/config@v0.5.0 found,
    but does not contain package go.ralva.dev/lib/config/viper

for a module whose zip, extracted directory and tag all contain `viper/`. The same module, same
version, resolves correctly from a cache created under `/tmp`. It cost hours: every hypothesis about
tags, vanity paths and `go.sum` was wrong, and the code was fine.

Either move the cache to a Linux-native path (`~/go/pkg/mod`, `/var/cache/go`) or find what makes the
btrfs mount answer differently. Then add a check: `GOMODCACHE=$(mktemp -d) go list -m <module>@<version>`
for each published module, which is how this would have been caught on day one.

### Done 2026-11-20
- `GOMODCACHE` is `/home/ralvarezdev/go/pkg/mod`, copied from
  `/mnt/secondary/dev-cache/go-mod` (6.0 GB). All 26 modules build from it.
- The reproducer from this item now passes: a scratch module that imports
  `go.ralva.dev/lib/config/viper` with `require go.ralva.dev/lib/config v0.6.0` builds.
- The old cache is still on the secondary disk as `/mnt/secondary/dev-cache/go-mod`; delete it once a
  full `task test:short` has run on the new one.
- Still open from the item: the per-module `GOMODCACHE=$(mktemp -d) go list -m` check in CI.
