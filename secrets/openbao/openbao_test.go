package openbao_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.ralva.dev/lib/secrets"
	"go.ralva.dev/lib/secrets/openbao"
	"go.ralva.dev/lib/secrets/storetest"
)

// fakeServer is a minimal OpenBao: AppRole login and KV v2 data endpoints.
type fakeServer struct {
	data     map[string]string
	valid    map[string]bool
	roleID   string
	secretID string
	lease    int
	nextTok  int
	logins   atomic.Int32
	mu       sync.Mutex
	sealed   bool
}

func newFake() *fakeServer {
	return &fakeServer{
		data:     map[string]string{},
		valid:    map[string]bool{},
		lease:    3600,
		roleID:   "role",
		secretID: "secret",
	}
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sealed {
		http.Error(w, `{"errors":["Vault is sealed"]}`, http.StatusServiceUnavailable)

		return
	}
	if r.URL.Path == "/v1/auth/approle/login" {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["role_id"] != f.roleID || in["secret_id"] != f.secretID {
			http.Error(w, `{"errors":["invalid role or secret ID"]}`, http.StatusBadRequest)

			return
		}
		f.logins.Add(1)
		f.nextTok++
		token := "tok-" + strconv.Itoa(f.nextTok)
		f.valid[token] = true
		_ = json.NewEncoder(w).
			Encode(map[string]any{"auth": map[string]any{"client_token": token, "lease_duration": f.lease}})

		return
	}
	if !f.valid[r.Header.Get("X-Vault-Token")] {
		http.Error(w, `{"errors":["permission denied"]}`, http.StatusForbidden)

		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/v1/secret/data/")
	switch r.Method {
	case http.MethodPost:
		var in struct {
			Data map[string]string `json:"data"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.data[key] = in.Data["value"]
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{}}`))
	case http.MethodGet:
		value, ok := f.data[key]
		if !ok {
			http.Error(w, `{"errors":[]}`, http.StatusNotFound)

			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": map[string]string{"value": value}}})
	case http.MethodDelete:
		delete(f.data, key)
		w.WriteHeader(http.StatusNoContent)
	}
}

func setup(t *testing.T, fake *fakeServer, cfg openbao.Config) *openbao.Store {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	dir := t.TempDir()
	cfg.Address = server.URL
	cfg.RoleIDFile = filepath.Join(dir, "role-id")
	cfg.SecretIDFile = filepath.Join(dir, "secret-id")
	if err := os.WriteFile(cfg.RoleIDFile, []byte(fake.roleID+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.SecretIDFile, []byte(fake.secretID+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := openbao.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return store
}

func TestContract(t *testing.T) {
	t.Parallel()
	storetest.Run(t, func(t *testing.T) secrets.Store {
		t.Helper()

		return setup(t, newFake(), openbao.Config{Prefix: "notifier"})
	})
}

func TestTheValueLivesUnderThePrefix(t *testing.T) {
	t.Parallel()
	fake := newFake()
	store := setup(t, fake, openbao.Config{Prefix: "notifier"})

	if err := store.Put(t.Context(), "repuestos/vapid", []byte("k")); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.data["notifier/repuestos/vapid"]; !ok {
		t.Fatalf("stored under %v, want notifier/repuestos/vapid", fake.data)
	}
}

func TestOneLoginServesManyCalls(t *testing.T) {
	t.Parallel()
	fake := newFake()
	store := setup(t, fake, openbao.Config{})
	for range 5 {
		if err := store.Put(t.Context(), "a/b", []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if got := fake.logins.Load(); got != 1 {
		t.Fatalf("logins = %d, want 1", got)
	}
}

func TestATokenNearExpiryIsRenewed(t *testing.T) {
	t.Parallel()
	fake := newFake()
	fake.lease = 100
	now := time.Now()
	store := setup(t, fake, openbao.Config{Now: func() time.Time { return now }})

	_ = store.Put(t.Context(), "a/b", []byte("x"))
	now = now.Add(79 * time.Second)
	_ = store.Put(t.Context(), "a/b", []byte("x"))
	if got := fake.logins.Load(); got != 1 {
		t.Fatalf("logins before 80%% of the lease = %d, want 1", got)
	}
	now = now.Add(2 * time.Second)
	_ = store.Put(t.Context(), "a/b", []byte("x"))
	if got := fake.logins.Load(); got != 2 {
		t.Fatalf("logins after 80%% of the lease = %d, want 2", got)
	}
}

func TestARevokedTokenIsReplacedOnce(t *testing.T) {
	t.Parallel()
	fake := newFake()
	store := setup(t, fake, openbao.Config{})
	_ = store.Put(t.Context(), "a/b", []byte("x"))

	fake.mu.Lock()
	clear(fake.valid)
	fake.mu.Unlock()

	if _, err := store.Get(t.Context(), "a/b"); err != nil {
		t.Fatalf("Get after revocation: %v", err)
	}
	if got := fake.logins.Load(); got != 2 {
		t.Fatalf("logins = %d, want 2", got)
	}
}

func TestASealedServerIsUnavailable(t *testing.T) {
	t.Parallel()
	fake := newFake()
	fake.sealed = true
	store := setup(t, fake, openbao.Config{})

	if _, err := store.Get(t.Context(), "a/b"); !errors.Is(err, secrets.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestABadSecretIDIsUnavailableAndNamesNoSecret(t *testing.T) {
	t.Parallel()
	fake := newFake()
	store := setup(t, fake, openbao.Config{})
	fake.secretID = "rotated"

	err := store.Put(t.Context(), "a/b", []byte("x"))
	if !errors.Is(err, secrets.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if strings.Contains(err.Error(), "secret") && strings.Contains(err.Error(), "role") {
		t.Fatalf("error leaks credential text: %v", err)
	}
}

func TestARenewalWithAStaleSecretIDIsUnavailable(t *testing.T) {
	t.Parallel()
	fake := newFake()
	fake.lease = 1
	now := time.Now()
	store := setup(t, fake, openbao.Config{Now: func() time.Time { return now }})
	_ = store.Put(t.Context(), "a/b", []byte("x"))

	fake.mu.Lock()
	fake.secretID = "rotated"
	fake.mu.Unlock()
	now = now.Add(time.Minute)
	// the secret-id file still holds the old value, so the renewal fails ...
	if err := store.Put(t.Context(), "a/b", []byte("x")); !errors.Is(err, secrets.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestNewRejectsABadConfig(t *testing.T) {
	t.Parallel()
	for name, cfg := range map[string]openbao.Config{
		"no address":     {RoleIDFile: "r", SecretIDFile: "s"},
		"not a URL":      {Address: "openbao", RoleIDFile: "r", SecretIDFile: "s"},
		"no role file":   {Address: "http://x", SecretIDFile: "s"},
		"no secret file": {Address: "http://x", RoleIDFile: "r"},
	} {
		if _, err := openbao.New(cfg); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
