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
