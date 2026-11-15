package secrets_test

import (
	"testing"

	"go.ralva.dev/lib/secrets"
)

func TestValidName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"app/key": true, "a": true, "notifier/repuestos/vapid": true,
		"": false, "/a": false, "a/": false, "a//b": false, "a/./b": false, "a/../b": false, "..": false,
	} {
		if got := secrets.ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}
