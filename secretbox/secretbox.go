// Package secretbox seals secrets at rest with versioned AES-256-GCM and
// associated-data binding.
//
// The stored envelope is:
//
//	enc:v<N>:aes256gcm-aad:<base64url(nonce || ciphertext || tag)>
//
// AES-256-GCM is symmetric and remains appropriate post-quantum (Grover
// leaves about 128 bits of security on the 256-bit key, and Shor does not
// apply); the versioned scheme label reserves room for a future hybrid
// ML-KEM-768 envelope without breaking existing ciphertexts.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	envelopePrefix = "enc:v"
	schemeAESGCM   = "aes256gcm-aad"
	sealDomain     = "go.ralva.dev/lib/secretbox"
	keySize        = 32
)

// Sentinel errors, compared with errors.Is.
var (
	// ErrInvalidKey means a key is not 32 bytes for AES-256.
	ErrInvalidKey = errors.New("secretbox: key must be 32 bytes")
	// ErrInvalidKeyVersion means a key version is not positive or the current version is missing.
	ErrInvalidKeyVersion = errors.New("secretbox: invalid key version")
	// ErrUnknownKeyVersion means the envelope names a key version not in the keyring.
	ErrUnknownKeyVersion = errors.New("secretbox: unknown or retired key version")
	// ErrMalformed means the envelope or its payload is not in the expected form.
	ErrMalformed = errors.New("secretbox: malformed sealed value")
	// ErrUnsupportedScheme means the envelope names a sealing scheme this package does not implement.
	ErrUnsupportedScheme = errors.New("secretbox: unsupported sealing scheme")
	// ErrInvalidCiphertext means authentication failed: tampered ciphertext or wrong AAD.
	ErrInvalidCiphertext = errors.New("secretbox: sealed value failed authentication")
)

// Box seals and opens values with a versioned keyring. It is safe for concurrent use.
type Box struct {
	keys    map[int]cipher.AEAD
	current int
}

// New returns a Box over a single key at version 1. key must be 32 bytes.
func New(key []byte) (*Box, error) {
	return NewKeyring(1, map[int][]byte{1: key})
}

// NewKeyring returns a Box over versioned keys. Seal writes with currentVersion;
// Open and Reseal accept any version still in keys. Every key must be 32 bytes
// and every version must be positive. Rotate by adding the new key and making
// it current, resealing stored values, then dropping the old key.
func NewKeyring(currentVersion int, keys map[int][]byte) (*Box, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: keyring is empty", ErrInvalidKeyVersion)
	}
	if currentVersion < 1 {
		return nil, fmt.Errorf("%w: current version %d", ErrInvalidKeyVersion, currentVersion)
	}
	aeads := make(map[int]cipher.AEAD, len(keys))
	for version, key := range keys {
		if version < 1 {
			return nil, fmt.Errorf("%w: version %d", ErrInvalidKeyVersion, version)
		}
		if len(key) != keySize {
			return nil, fmt.Errorf("%w: v%d has %d bytes", ErrInvalidKey, version, len(key))
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("secretbox: key v%d: %w", version, err)
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, fmt.Errorf("secretbox: gcm v%d: %w", version, err)
		}
		aeads[version] = aead
	}
	if _, ok := aeads[currentVersion]; !ok {
		return nil, fmt.Errorf("%w: current version %d not in keyring", ErrInvalidKeyVersion, currentVersion)
	}

	return &Box{keys: aeads, current: currentVersion}, nil
}

// CurrentVersion returns the key version Seal writes with.
func (b *Box) CurrentVersion() int {
	return b.current
}

// Seal encrypts plain with the current key, binding aad to the ciphertext.
func (b *Box) Seal(plain, aad []byte) (string, error) {
	aead, ok := b.keys[b.current]
	if !ok {
		return "", fmt.Errorf("%w: current version %d", ErrUnknownKeyVersion, b.current)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secretbox: nonce: %w", err)
	}
	sealed := aead.Seal(nonce, nonce, plain, associatedData(b.current, aad))

	return envelopePrefix + strconv.Itoa(b.current) + ":" + schemeAESGCM + ":" +
		base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value sealed by Seal with the same aad. It returns
// ErrUnknownKeyVersion for a retired version, ErrMalformed for a broken
// envelope, and ErrInvalidCiphertext when authentication fails.
func (b *Box) Open(sealed string, aad []byte) ([]byte, error) {
	h, err := parseEnvelope(sealed)
	if err != nil {
		return nil, err
	}
	aead, ok := b.keys[h.version]
	if !ok {
		return nil, fmt.Errorf("%w: v%d", ErrUnknownKeyVersion, h.version)
	}
	raw, err := base64.RawURLEncoding.DecodeString(h.payload)
	if err != nil || len(raw) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrMalformed
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], associatedData(h.version, aad))
	if err != nil {
		return nil, ErrInvalidCiphertext
	}

	return plain, nil
}

// Reseal validates sealed against aad and rewrites it under the current key
// version. changed is false when the value already uses the current version.
// A malformed, tampered, or retired value fails and nothing is rewritten.
func (b *Box) Reseal(sealed string, aad []byte) (resealed string, changed bool, err error) {
	h, err := parseEnvelope(sealed)
	if err != nil {
		return "", false, err
	}
	if _, ok := b.keys[h.version]; !ok {
		return "", false, fmt.Errorf("%w: v%d", ErrUnknownKeyVersion, h.version)
	}
	plain, err := b.Open(sealed, aad)
	if err != nil {
		return "", false, err
	}
	if h.version == b.current {
		return sealed, false, nil
	}
	resealed, err = b.Seal(plain, aad)
	if err != nil {
		return "", false, err
	}

	return resealed, true, nil
}

// AAD encodes fields as length-prefixed bytes for use as associated data, so
// field boundaries cannot be shifted. Put a domain string first to separate
// unrelated uses of the same key.
func AAD(fields ...string) []byte {
	var out []byte
	for _, field := range fields {
		out = binary.BigEndian.AppendUint32(out, uint32(min(len(field), math.MaxUint32)))
		out = append(out, field...)
	}

	return out
}

type envelope struct {
	payload string
	version int
}

func parseEnvelope(sealed string) (env envelope, err error) {
	rest, ok := strings.CutPrefix(sealed, envelopePrefix)
	if !ok {
		return envelope{}, ErrMalformed
	}
	num, rest, ok := strings.Cut(rest, ":")
	if !ok || num == "" {
		return envelope{}, ErrMalformed
	}
	version, err := strconv.Atoi(num)
	if err != nil || version < 1 || strconv.Itoa(version) != num {
		return envelope{}, ErrMalformed
	}
	scheme, payload, ok := strings.Cut(rest, ":")
	if !ok || payload == "" {
		return envelope{}, ErrMalformed
	}
	if scheme != schemeAESGCM {
		return envelope{}, fmt.Errorf("%w: %q", ErrUnsupportedScheme, scheme)
	}

	return envelope{version: version, payload: payload}, nil
}

func associatedData(version int, aad []byte) []byte {
	var out []byte
	for _, field := range []string{sealDomain, schemeAESGCM, strconv.Itoa(version)} {
		out = binary.BigEndian.AppendUint32(out, uint32(min(len(field), math.MaxUint32)))
		out = append(out, field...)
	}
	out = binary.BigEndian.AppendUint32(out, uint32(min(len(aad), math.MaxUint32)))
	out = append(out, aad...)

	return out
}
