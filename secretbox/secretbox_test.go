package secretbox_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"go.ralva.dev/lib/secretbox"
)

func testKey(seed byte) []byte {
	key := make([]byte, 32)
	for i := range key {
		key[i] = seed + byte(i)
	}

	return key
}

func TestSealOpenRoundTripAndAADBinding(t *testing.T) {
	t.Parallel()
	box, err := secretbox.New(testKey(1))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if box.CurrentVersion() != 1 {
		t.Fatalf("CurrentVersion = %d, want 1", box.CurrentVersion())
	}
	aad := secretbox.AAD("ralvadocket", "github-connection", "ws-1")
	sealed, err := box.Seal([]byte("gho_secret"), aad)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if !strings.HasPrefix(sealed, "enc:v1:aes256gcm-aad:") || strings.Contains(sealed, "gho_secret") {
		t.Fatalf("sealed = %q, want labelled envelope without plaintext", sealed)
	}
	plain, err := box.Open(sealed, aad)
	if err != nil || string(plain) != "gho_secret" {
		t.Fatalf("Open = (%q, %v), want gho_secret", plain, err)
	}

	for name, wrongAAD := range map[string][]byte{
		"nil":            nil,
		"another owner":  secretbox.AAD("ralvadocket", "github-connection", "ws-2"),
		"another domain": secretbox.AAD("ralvafi", "github-connection", "ws-1"),
		"shifted fields": secretbox.AAD("ralvadocket", "github-connectionws-1"),
	} {
		if _, openErr := box.Open(sealed, wrongAAD); !errors.Is(openErr, secretbox.ErrInvalidCiphertext) {
			t.Errorf("Open with %s AAD = %v, want ErrInvalidCiphertext", name, openErr)
		}
	}

	second, err := box.Seal([]byte("gho_secret"), aad)
	if err != nil || second == sealed {
		t.Fatalf("second Seal = (%q, %v), want a fresh nonce", second, err)
	}
}

func TestTamperedAndMalformedEnvelopes(t *testing.T) {
	t.Parallel()
	box, err := secretbox.New(testKey(1))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	aad := secretbox.AAD("workspace", "ws-1")
	sealed, err := box.Seal([]byte("payload"), aad)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}

	prefix, payload, ok := strings.Cut(sealed, "aes256gcm-aad:")
	if !ok {
		t.Fatalf("sealed = %q", sealed)
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	raw[len(raw)-1] ^= 0xff
	tampered := prefix + "aes256gcm-aad:" + base64.RawURLEncoding.EncodeToString(raw)
	if _, openErr := box.Open(tampered, aad); !errors.Is(openErr, secretbox.ErrInvalidCiphertext) {
		t.Fatalf("Open(tampered) = %v, want ErrInvalidCiphertext", openErr)
	}

	malformed := []string{
		"",
		"plain",
		"enc:v1:aes256gcm-aad:",
		"enc:v0:aes256gcm-aad:AAAA",
		"enc:v01:aes256gcm-aad:AAAA",
		"enc:vx:aes256gcm-aad:AAAA",
		"enc:v1:aes256gcm-aad:not-base64!",
		"enc:v1:aes256gcm-aad:AAAA",
	}
	for _, value := range malformed {
		if _, openErr := box.Open(value, aad); !errors.Is(openErr, secretbox.ErrMalformed) {
			t.Errorf("Open(%q) = %v, want ErrMalformed", value, openErr)
		}
	}
	unknownScheme := "enc:v1:future-pqc:" + payload
	if _, openErr := box.Open(unknownScheme, aad); !errors.Is(openErr, secretbox.ErrUnsupportedScheme) {
		t.Errorf("Open(unknown scheme) = %v, want ErrUnsupportedScheme", openErr)
	}
}

func TestKeyRotationAndReseal(t *testing.T) {
	t.Parallel()
	oldBox, err := secretbox.NewKeyring(1, map[int][]byte{1: testKey(1)})
	if err != nil {
		t.Fatalf("old box: %v", err)
	}
	aad := secretbox.AAD("ralvadocket", "github-connection", "ws-1")
	sealedV1, err := oldBox.Seal([]byte("refresh-token"), aad)
	if err != nil {
		t.Fatalf("Seal v1: %v", err)
	}

	rotated, err := secretbox.NewKeyring(2, map[int][]byte{1: testKey(1), 2: testKey(9)})
	if err != nil {
		t.Fatalf("rotated box: %v", err)
	}
	if rotated.CurrentVersion() != 2 {
		t.Fatalf("CurrentVersion = %d, want 2", rotated.CurrentVersion())
	}
	if plain, openErr := rotated.Open(sealedV1, aad); openErr != nil || string(plain) != "refresh-token" {
		t.Fatalf("Open old version = (%q, %v)", plain, openErr)
	}
	resealed, changed, err := rotated.Reseal(sealedV1, aad)
	if err != nil || !changed || !strings.HasPrefix(resealed, "enc:v2:aes256gcm-aad:") {
		t.Fatalf("Reseal = (%q, %v, %v), want enc:v2 changed", resealed, changed, err)
	}
	if plain, openErr := rotated.Open(resealed, aad); openErr != nil || string(plain) != "refresh-token" {
		t.Fatalf("Open resealed = (%q, %v)", plain, openErr)
	}
	if same, again, err := rotated.Reseal(resealed, aad); err != nil || again || same != resealed {
		t.Fatalf("second Reseal = (%q, %v, %v), want unchanged", same, again, err)
	}
	if _, _, err := rotated.Reseal(resealed, nil); !errors.Is(err, secretbox.ErrInvalidCiphertext) {
		t.Fatalf("Reseal with wrong AAD = %v, want ErrInvalidCiphertext", err)
	}
	if _, _, err := rotated.Reseal("bad", aad); !errors.Is(err, secretbox.ErrMalformed) {
		t.Fatalf("Reseal malformed = %v, want ErrMalformed", err)
	}
}

func TestUnknownKeyVersion(t *testing.T) {
	t.Parallel()
	newBox, err := secretbox.NewKeyring(2, map[int][]byte{2: testKey(9)})
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	aad := secretbox.AAD("workspace", "ws-1")
	sealedV2, err := newBox.Seal([]byte("value"), aad)
	if err != nil {
		t.Fatalf("Seal v2: %v", err)
	}
	oldBox, err := secretbox.NewKeyring(1, map[int][]byte{1: testKey(1)})
	if err != nil {
		t.Fatalf("old box: %v", err)
	}
	if _, openErr := oldBox.Open(sealedV2, aad); !errors.Is(openErr, secretbox.ErrUnknownKeyVersion) {
		t.Fatalf("Open retired version = %v, want ErrUnknownKeyVersion", openErr)
	}
	if _, _, resealErr := oldBox.Reseal(sealedV2, aad); !errors.Is(resealErr, secretbox.ErrUnknownKeyVersion) {
		t.Fatalf("Reseal retired version = %v, want ErrUnknownKeyVersion", resealErr)
	}
	if _, openErr := oldBox.Open(
		"enc:v7:aes256gcm-aad:AAAA",
		aad,
	); !errors.Is(
		openErr,
		secretbox.ErrUnknownKeyVersion,
	) {
		t.Fatalf("Open missing version = %v, want ErrUnknownKeyVersion", openErr)
	}
}

func TestNewKeyringValidation(t *testing.T) {
	t.Parallel()
	check := func(name string, current int, keys map[int][]byte, want error) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := secretbox.NewKeyring(current, keys)
			if !errors.Is(err, want) {
				t.Fatalf("NewKeyring = %v, want %v", err, want)
			}
		})
	}
	check("empty keyring", 1, nil, secretbox.ErrInvalidKeyVersion)
	check("zero version", 0, map[int][]byte{0: testKey(1)}, secretbox.ErrInvalidKeyVersion)
	check("negative key version", 1, map[int][]byte{-1: testKey(1), 1: testKey(2)}, secretbox.ErrInvalidKeyVersion)
	check("current missing", 2, map[int][]byte{1: testKey(1)}, secretbox.ErrInvalidKeyVersion)
	check("short key", 1, map[int][]byte{1: make([]byte, 31)}, secretbox.ErrInvalidKey)
	check("AES-128 key", 1, map[int][]byte{1: make([]byte, 16)}, secretbox.ErrInvalidKey)
	check("valid", 1, map[int][]byte{1: testKey(1)}, nil)
	if _, err := secretbox.New(make([]byte, 16)); !errors.Is(err, secretbox.ErrInvalidKey) {
		t.Fatalf("New with 16-byte key = %v, want ErrInvalidKey", err)
	}
}

func TestAADIsLengthPrefixed(t *testing.T) {
	t.Parallel()
	if bytes.Equal(secretbox.AAD("ab", "c"), secretbox.AAD("a", "bc")) {
		t.Fatal("AAD collided across field boundaries")
	}
	if len(secretbox.AAD("ab", "c")) != 4+2+4+1 {
		t.Fatalf("AAD length = %d", len(secretbox.AAD("ab", "c")))
	}
}
