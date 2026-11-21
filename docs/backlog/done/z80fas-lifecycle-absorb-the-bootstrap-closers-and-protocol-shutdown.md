---
title: 'lifecycle: absorb the bootstrap closers and protocol shutdown'
priority: p2
section: libs
---
`ralvapass/internal/bootstrap/closers.go` (40 lines) and `ralvasend/internal/bootstrap/closers.go` are byte-identical, and so are their `protocols.go` (14 lines) and tests. They collect `io.Closer`s and stop the gRPC/REST listeners in order before the process ends.

Move the shape into `lib/lifecycle` (`lifecycle.Closers`, or a `Group` option that takes closers); each app keeps only its list of services.

Exit: both `internal/bootstrap` copies deleted; `ralvapass` and `ralvasend` on the module.

### Closed 2026-11-21
`lifecycle` v0.7.0 ships `Closers` (`Add`/`CloseAll`/`Release`) and `ServerProtocols` (HTTP/1.1 plus
cleartext HTTP/2). `ralvapass` (`2a2ed3a`) and `ralvasend` (`696188f`) deleted both files and their
tests and call the module; the order, the once-only release and the listener setup are unchanged.
