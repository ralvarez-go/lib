# auth

Verify-only authentication for a service that receives access tokens but must
never mint one. It wraps `go.ralva.dev/identity/v3/auth/jwt`, so the token
format, the EdDSA-only rule and the key-rotation behaviour are the identity
library's, not a second implementation.

## What it provides

- **`NewVerifier(Config)`** — builds a verifier over one key source. It makes no
  network call.
- **`Verifier.Validate(ctx, token)`** — checks signature, key id, issuer,
  audience, `exp`/`nbf` and returns the claim set (`Subject`, `UserID`,
  `ClientID`, `Actor`, `TokenID`). It does not check revocation: a local
  verifier cannot, and that gap is documented per deployment.
- **`KeyConfig.Pinned`** — an offline `kid → ed25519.PublicKey` set. No network,
  no issuer availability; rotating a key is a release.
- **`KeyConfig.JWKSURL`** — the issuer's JWKS, cached with a TTL, refreshed on
  an unknown `kid`, and refused after `MaxStale` without a successful fetch.
- **`Config.RequireApplication`** — refuse a token without the application
  claims the request is scoped to.

## Usage

```go
verifier, err := auth.NewVerifier(auth.Config{
    Keys:      auth.KeyConfig{JWKSURL: cfg.JWKSURL, MaxStale: 30 * time.Minute},
    Issuer:    cfg.Issuer,
    Audiences: []string{"uns"},
})
if err != nil {
    return err
}

claims, err := verifier.Validate(ctx, token)
if err != nil {
    return err // missing, forged, expired or for another audience
}
```

An edge node that cannot reach the issuer pins the key instead:

```go
verifier, err := auth.NewVerifier(auth.Config{
    Keys:   auth.KeyConfig{Pinned: map[string]ed25519.PublicKey{kid: publicKey}},
    Issuer: cfg.Issuer,
})
```

The transport adapters take the shape the callers already have:
`grpc.BearerUnary(func(ctx context.Context, token string) (context.Context, error) { … })`
from `go.ralva.dev/lib/rpc/grpc`, and the matching interceptor in
`go.ralva.dev/lib/rpc/connectrpc`.

## Why not `ralvapass/client`

The ralvapass client is an RPC client: it needs `ClientID`, `ClientSecret` and a
base URL, and it is built to call the issuer. A gateway holds none of that — it
receives a token and answers a request. This package therefore wraps the
verifier the client itself uses, and leaves the credentials where they belong.
The dependency direction stays `lib/auth → identity/v3`; nothing here imports
ralvapass or `uns/*`.

---

## Stability

Pre-1.0: the module path is permanent, the API may grow. A breaking change gets
a minor bump and a CHANGELOG note.
