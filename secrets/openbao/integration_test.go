package openbao_test

import (
	"os"
	"testing"

	"go.ralva.dev/lib/secrets"
	"go.ralva.dev/lib/secrets/openbao"
	"go.ralva.dev/lib/secrets/storetest"
)

// TestAgainstARealServer runs the contract against a live OpenBao. It is skipped unless
// OPENBAO_TEST_ADDR, OPENBAO_TEST_ROLE_ID_FILE and OPENBAO_TEST_SECRET_ID_FILE are set; the role's
// policy needs create, read, update and delete on secret/data/lib-secrets-test/*.
func TestAgainstARealServer(t *testing.T) {
	addr := os.Getenv("OPENBAO_TEST_ADDR")
	if addr == "" {
		t.Skip("OPENBAO_TEST_ADDR is not set")
	}
	t.Parallel()
	storetest.Run(t, func(t *testing.T) secrets.Store {
		t.Helper()
		store, err := openbao.New(openbao.Config{
			Address:      addr,
			RoleIDFile:   os.Getenv("OPENBAO_TEST_ROLE_ID_FILE"),
			SecretIDFile: os.Getenv("OPENBAO_TEST_SECRET_ID_FILE"),
			Prefix:       "lib-secrets-test/" + t.Name(),
		})
		if err != nil {
			t.Fatal(err)
		}

		return store
	})
}
