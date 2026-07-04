# webplatform

A knowledge base of framework-agnostic web-platform integration guides —
WebAuthn/passkeys, PWA push notifications, and future additions like
OAuth/OIDC frontend flows or service-worker caching strategies. Reused across
every project in `../` the same way [`email`](../email) is a reused code
module, except this repo ships knowledge, not a package.

## Scope

A guide belongs here when it answers "how do you integrate browser capability
X into a web app," independent of any one project's stack or domain model.

It does **not** belong here when:
- It only makes sense with a specific domain model — e.g. exactly how
  WebAuthn credentials are stored as ports/adapters in
  [`identity`](../identity) lives in that repo's own docs, not here.
- It's specific to one running application's config, routes, or file layout.

When in doubt: if pasting the guide into an unrelated project's `docs/`
folder would still make sense verbatim, it belongs here.

## Guides

- [WebAuthn / passkeys web integration](docs/2026-07-04-webauthn-passkeys.md)
- [PWA OS-level push notifications](docs/2026-07-04-pwa-push-notifications.md)

## Using a guide

These are references, not a library — there's nothing to import. Read the
relevant guide, adapt the pluggable bits (backend library, DB schema types)
to your stack, and where a guide has a concrete worked example in a sibling
repo (e.g. `identity`'s WebAuthn extension), it's linked from a "see also" at
the top.

## Adding a guide

One Markdown file per topic in `docs/`, named `YYYY-MM-DD-topic.md`. Keep
stack-specific bits presented as *examples among options*, not the only way
— see the existing guides for the pattern. No `go.mod` — this repo is
documentation only; if a guide ever needs a runnable example, put it in an
`examples/<topic>/` folder rather than making the whole repo a buildable
package.
