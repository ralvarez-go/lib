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
