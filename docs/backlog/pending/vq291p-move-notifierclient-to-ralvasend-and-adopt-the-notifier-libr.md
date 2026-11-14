---
title: Move notifierclient to ralvasend and adopt the notifier library
priority: p1
section: consumers
---
`ralvasend` is the notifier deployment — "one deployable that delivers email and web push", serving
`notifierv1connect` and `notifieradminv1connect`. `notifier` is the framework library it was extracted
from (channel, health, memory, postgres, notifiertest; no `cmd/`).

1. `notifierclient` -> `ralvasend/client` (single package: client.go, pusher.go, prune.go,
   tokenfunc.go), rewritten onto `lib/email`, `lib/webpush`, `lib/rpc/connectrpc`. Tag
   `ralvasend/client/vX.Y.Z`.
2. **`ralvasend` adopts `go.ralva.dev/notifier`.** It does not import the library today, so the
   delivery logic — idempotent enqueue, the worker with backoff, permanent-failure classification,
   rate limits, attempt history, dead letters, outbox events — lives twice. That is the largest
   duplication left in the estate.

Gate: `ralvasend` imports `notifier` for delivery, `ralvasend/client` is the only client of its API,
and the outbox events before and after match.

Plan: `docs/plans/2026-11-13-estate-surfaces-plan.md` workstream B.
