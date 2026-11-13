package valkey

import (
	"context"
	"testing"
	"time"

	"github.com/valkey-io/valkey-go"
)

func scriptReply(t *testing.T, body string) valkey.ValkeyResult {
	t.Helper()
	return valkey.NewLuaScript(body).Exec(context.Background(), testClient, nil, nil)
}

func TestParseResult_ResetOptional(t *testing.T) {
	t.Parallel()
	old, err := parseResult(scriptReply(t, `return {1, "2", "0"}`), 5)
	if err != nil || old.Reset != 0 || old.Limit != 5 || !old.Allowed {
		t.Fatalf("old reply: %+v %v", old, err)
	}
	cur, err := parseResult(scriptReply(t, `return {1, "2", "0", "1.5"}`), 5)
	if err != nil || cur.Reset != 1500*time.Millisecond {
		t.Fatalf("new reply: %+v %v", cur, err)
	}
	bad, err := parseResult(scriptReply(t, `return {1, "2", "0", "junk"}`), 5)
	if err != nil || bad.Reset != 0 {
		t.Fatalf("bad reset: %+v %v", bad, err)
	}
}
