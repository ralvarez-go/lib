---
title: Archive the four superseded client repositories
priority: p2
section: tooling
---
`identityclient`, `identitygin`, `identityotel` and `notifierclient` are superseded: their content now
lives in `identity/{client,gin,otel}` and `ralvasend/client`, all published and adopted by the
consumers. Archive them like the twenty library repositories, so nothing resolves through a retired
path by accident.

Gate: no repository requires any of the four, and `go.ralva.dev/lib` plus the five new modules cover
every import.
