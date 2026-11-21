// Package auth verifies access tokens locally: a JWKS with bounded staleness
// for a gateway, or a pinned key for an edge node that cannot reach the issuer.
//
// It never mints a token and never calls the identity service per request. A
// service that holds a Verifier can check a token but cannot create one, which
// is the verifier-only side of the split a shared signing secret cannot
// provide. The underlying verifier is go.ralva.dev/identity/v3/auth/jwt; this
// package names the key sources and the claim set a resource server needs, and
// keeps callers off the issuer's client credentials (ralvapass's client is an
// RPC client and requires them).
package auth
