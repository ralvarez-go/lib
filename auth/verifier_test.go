package auth_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	iauth "go.ralva.dev/identity/v3/auth"
	"go.ralva.dev/identity/v3/auth/jwt"

	"go.ralva.dev/lib/auth"
)

const (
	testIssuer   = "https://issuer.test"
	testAudience = "uns"
	testKID      = "test-key"
)

// newIssuer returns a keyed issuer and the public half of its signing key, so a
// test can pin the key without a JWKS.
func newIssuer(t *testing.T) (*jwt.KeyedIssuer, ed25519.PublicKey) {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	issuer, err := jwt.NewKeyedIssuer(jwt.KeyedConfig{
		Active:     jwt.SigningKey{KID: testKID, Private: priv},
		Issuer:     testIssuer,
		Audience:   []string{testAudience},
		AccessTTL:  time.Hour,
		RefreshTTL: time.Hour,
	})
	if err != nil {
		t.Fatalf("new issuer: %v", err)
	}

	return issuer, pub
}

// mint signs one access token for subject.
func mint(t *testing.T, issuer *jwt.KeyedIssuer, subject string) string {
	t.Helper()

	token, err := issuer.IssueAccess(t.Context(), subject, iauth.Claims{UserID: subject})
	if err != nil {
		t.Fatalf("issue access: %v", err)
	}

	return token.Raw
}

func TestVerifier_PinnedKey(t *testing.T) {
	t.Parallel()

	issuer, pub := newIssuer(t)
	verifier, err := auth.NewVerifier(auth.Config{
		Keys:      auth.KeyConfig{Pinned: map[string]ed25519.PublicKey{testKID: pub}},
		Issuer:    testIssuer,
		Audiences: []string{testAudience},
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	claims, err := verifier.Validate(t.Context(), mint(t, issuer, "user-1"))
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if claims.Subject != "user-1" || claims.UserID != "user-1" {
		t.Fatalf("subject = %q, user id = %q", claims.Subject, claims.UserID)
	}
}

func TestVerifier_RejectsUnknownKey(t *testing.T) {
	t.Parallel()

	issuer, _ := newIssuer(t)
	_, other := newIssuer(t)

	verifier, err := auth.NewVerifier(auth.Config{
		Keys:   auth.KeyConfig{Pinned: map[string]ed25519.PublicKey{testKID: other}},
		Issuer: testIssuer,
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	if _, err := verifier.Validate(t.Context(), mint(t, issuer, "user-1")); err == nil {
		t.Fatal("a token signed by another key was accepted")
	}
}

func TestVerifier_RejectsWrongAudience(t *testing.T) {
	t.Parallel()

	issuer, pub := newIssuer(t)
	verifier, err := auth.NewVerifier(auth.Config{
		Keys:      auth.KeyConfig{Pinned: map[string]ed25519.PublicKey{testKID: pub}},
		Issuer:    testIssuer,
		Audiences: []string{"another-application"},
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	if _, err := verifier.Validate(t.Context(), mint(t, issuer, "user-1")); err == nil {
		t.Fatal("a token for another audience was accepted")
	}
}

func TestVerifier_JWKS(t *testing.T) {
	t.Parallel()

	issuer, _ := newIssuer(t)
	document, err := issuer.JWKS().JSON()
	if err != nil {
		t.Fatalf("marshal jwks: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(document)
	}))
	t.Cleanup(srv.Close)

	verifier, err := auth.NewVerifier(auth.Config{
		Keys:      auth.KeyConfig{JWKSURL: srv.URL},
		Issuer:    testIssuer,
		Audiences: []string{testAudience},
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	claims, err := verifier.Validate(t.Context(), mint(t, issuer, "user-2"))
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if claims.Subject != "user-2" {
		t.Fatalf("subject = %q", claims.Subject)
	}
}

func TestVerifier_AcceptAndPreflight(t *testing.T) {
	t.Parallel()

	_, pub := newIssuer(t)
	verifier, err := auth.NewVerifier(auth.Config{
		Keys: auth.KeyConfig{Pinned: map[string]ed25519.PublicKey{testKID: pub}},
		Accept: []jwt.Algorithm{
			jwt.AlgorithmEdDSA,
			jwt.AlgorithmMLDSA65,
		},
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/preflight", http.NoBody)
	jwt.PreflightHandler(verifier.PreflightVerifier()).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("preflight status = %d, want 200", rec.Code)
	}
	var report jwt.PreflightReport
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatalf("decode preflight: %v", err)
	}
	if len(report.Accepted) != 2 || report.Accepted[0] != jwt.AlgorithmEdDSA ||
		report.Accepted[1] != jwt.AlgorithmMLDSA65 {
		t.Fatalf("accepted = %v, want [EdDSA ML-DSA-65]", report.Accepted)
	}
}

func TestNewVerifier_KeySourceRequired(t *testing.T) {
	t.Parallel()

	if _, err := auth.NewVerifier(auth.Config{}); !errors.Is(err, auth.ErrNoKeySource) {
		t.Fatalf("err = %v, want ErrNoKeySource", err)
	}
}

func TestNewVerifier_KeySourceAmbiguous(t *testing.T) {
	t.Parallel()

	_, err := auth.NewVerifier(auth.Config{Keys: auth.KeyConfig{
		JWKSURL: "https://issuer.test/jwks",
		Pinned:  map[string]ed25519.PublicKey{testKID: make(ed25519.PublicKey, ed25519.PublicKeySize)},
	}})
	if !errors.Is(err, auth.ErrAmbiguousKeySource) {
		t.Fatalf("err = %v, want ErrAmbiguousKeySource", err)
	}
}

// TestVerifier_RevokedKeyIsNotPublished proves the JWKS path is authoritative:
// a token whose key id the issuer no longer publishes is refused rather than
// accepted on trust.
func TestVerifier_RevokedKeyIsNotPublished(t *testing.T) {
	t.Parallel()

	issuer, _ := newIssuer(t)
	empty, err := jwt.NewJWKS().JSON()
	if err != nil {
		t.Fatalf("marshal jwks: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(empty)
	}))
	t.Cleanup(srv.Close)

	verifier, err := auth.NewVerifier(auth.Config{
		Keys:   auth.KeyConfig{JWKSURL: srv.URL, MinRefresh: time.Nanosecond},
		Issuer: testIssuer,
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	if _, err := verifier.Validate(context.Background(), mint(t, issuer, "user-3")); err == nil {
		t.Fatal("a token whose key is not published was accepted")
	}
}
