package mcpserver_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ralvarezdev/mcpkit/mcpserver"
)

func TestSchemaSet(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"tools/double_arguments.json": {Data: []byte(`{"type":"object"}`)},
		"tools/double_output.json":    {Data: []byte(`{"type":"object","properties":{}}`)},
	}
	set := mcpserver.NewSchemaSet(fsys, "tools")

	args, err := set.Arguments("double")
	if err != nil {
		t.Fatalf("Arguments: %v", err)
	}
	if string(args) != `{"type":"object"}` {
		t.Errorf("Arguments = %s", args)
	}

	out, err := set.Output("double")
	if err != nil {
		t.Fatalf("Output: %v", err)
	}
	if !strings.Contains(string(out), "properties") {
		t.Errorf("Output = %s", out)
	}

	if _, err := set.Arguments("missing"); err == nil {
		t.Error("Arguments(missing) = nil error, want a not-found error")
	}
}

func TestMessagesWithDefaults(t *testing.T) {
	t.Parallel()

	got := mcpserver.DefaultMessages()
	if got.NotFound == "" || got.Unavailable == "" {
		t.Fatalf("DefaultMessages() has an empty field: %+v", got)
	}
}
