---
title: Move the identity and notifier clients onto lib
priority: p1
section: consumers
---
The last blocker for the consumer migration. The published `identitygin` v0.10.0, `identityclient`
v0.18.0 and `notifierclient` still import `go.ralva.dev/restkit`, `go.ralva.dev/email` and the other
retired paths, so a consumer that imports both them and `lib` gets two distinct types:

    cannot use serviceError (func(error) (lib/http/rest/problem.Problem, bool))
        as func(error) (go.ralva.dev/restkit/problem.Problem, bool)      // identitygin
    cannot use from (lib/email.Address) as go.ralva.dev/email.Address     // notifierclient

No consumer-side rewrite can fix that. In order:

1. `identityclient` -> `identity/client`, `identitygin` -> `identity/gin`, `identityotel` ->
   `identity/otel` (three modules, not one: the client must stay framework-free, the gin adapter
   carries gin, and otel adapts the library's Observer port).
2. `notifierclient` -> `notifier/client`.
3. Rewrite all four onto `go.ralva.dev/lib` (the script works on libraries too), keeping the published
   identity/v3 and notifier modules as the only outside dependency.
4. Release them, then re-run `scripts/adopt-lib.sh` on the eight blocked consumers: ralvafi,
   ralvagym, ralvapass, ralvasend, repuestos-edge-insiders, identity, notifier, ralvafi/shell.
5. Fix `identitygin`'s `flows` test here too — it imports `identityclient/rest`, removed in v0.20
   (`khj1qz`).

Gate: every consumer builds and tests against `lib` with no `go.ralva.dev/<kit>` in its graph.

### Corrected homes, 2026-11-13

The client belongs with the **deployment that implements the API**, not with the framework:

| Surface | Home | Why |
|---|---|---|
| `identityclient` | `ralvapass/client` | speaks `identityv1`, which only ralvapass implements |
| `identitygin` root | `identity/gin` | middleware over the domain: no client, no contracts |
| `identitygin/flows` | `ralvapass/gin` | the sign-in routes an app mounts; the only part that calls the client |
| `identityotel` | `identity/otel` | adapts the library's `Observer` port; means nothing without the framework |
| `notifierclient` | `ralvasend/client` | speaks `notifierv1`, which only ralvasend implements |

`ralvasend` is the notifier deployment — "one deployable that delivers email and web push", serving
`notifierv1connect` and `notifieradminv1connect`. `notifier` itself is the framework library (channel,
health, memory, postgres, notifiertest) with no `cmd/`.

The plan for the identity half is `identity/docs/plans/2026-11-13-identity-surfaces-onto-lib.md`.
`notifierclient` is a single package, so its half is one move plus a rewrite.

**Finding**: `ralvasend` does not import `go.ralva.dev/notifier` at all — the deployment predates the
extraction, or reimplements it. Adopting the library back is a separate cleanup, worth its own item.
