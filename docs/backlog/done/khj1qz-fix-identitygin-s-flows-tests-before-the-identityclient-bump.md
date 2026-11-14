---
title: Fix identitygin's flows tests before the identityclient bump
priority: p2
section: consumers
blocked_by:
    - 4yha4d
---
`identityclient` v0.20.0 removed its `rest/` subpackage (`623345c refactor!: move the gin adapter to
identitygin`). `identitygin` still pins `identityclient v0.19.0`, and its `flows/rest_test.go` imports
`go.ralva.dev/identityclient/rest`, so the moment identitygin is bumped to v0.20 its `flows` test
package stops compiling. `flows/rest.go` also names the package in an error string.

Fix it in the same change that moves both into the identity repository (`identity/client`,
`identity/gin`): in one repo and one workspace, the compiler catches it immediately.

Gate: `task test` green in identitygin against identityclient v0.20.
