---
title: Name UUIDv7 byte offsets and remaining field indexes
priority: p3
section: libs
topics:
    - refactor
    - parsing
---
The hardcoded-index audit found semantic offsets in the library packages:

- `outbox/event.go:70-74` — `b[6]` and `b[8]` are the RFC 9562 version and variant byte offsets; name the constants or use a UUID helper so the layout is not magic.
- `ratelimit/valkey/result.go:41` — `fields[2]` selects `retry_after`; unpack or decode the reply into named fields.
- `term/datepicker/dates.go:124-129` — regex captures use `match[2]`/`match[3]`; use named regex groups.

Done when the semantic offsets use named fields/helpers and `go test ./...` passes. Leave Lua script `ARGV`/`KEYS` indexes and ordinary first/last access as they are.

## Done 2026-12-16

Named UUIDv7 offsets/masks in `outbox/event.go`, decoded the rate-limit reply into named fields, and named datepicker regex groups; targeted `go test` passes.
