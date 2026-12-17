# secretbox

`go.ralva.dev/lib/secretbox` — versioned AES-256-GCM sealing with AAD binding for credentials
stored at rest.

```go
box, _ := secretbox.NewKeyring(2, map[int][]byte{
    1: oldKey,
    2: newKey,
})
aad := secretbox.AAD("ralvadocket", "github-connection", workspaceID)
sealed, _ := box.Seal([]byte(accessToken), aad)
plain, err := box.Open(sealed, aad)
resealed, changed, err := box.Reseal(sealed, aad) // lazy key rotation
```

The envelope is `enc:v<N>:aes256gcm-aad:<base64url(nonce || ciphertext || tag)>`. The key version
is in the prefix; the scheme label leaves room for another scheme without breaking stored values.
`Open` and `Reseal` fail with strict sentinels (`ErrMalformed`, `ErrUnsupportedScheme`,
`ErrUnknownKeyVersion`, `ErrInvalidCiphertext`), and `Reseal` rewrites an older version under the
current key only after authenticating the value and its AAD. The module imports only the standard
library.

## Post-quantum posture

Sealing here is symmetric: AES-256-GCM is not broken by Shor's algorithm, and Grover leaves about
128 bits of security on the 256-bit key. The remaining PQC question is key distribution, not the
cipher: the versioned envelope and scheme label allow adding a future hybrid scheme (for example
an ML-KEM-768-wrapped data key) alongside `aes256gcm-aad` while keeping the existing keyring and
ciphertexts readable.
