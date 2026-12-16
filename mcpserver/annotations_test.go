package mcpserver_test

import (
	"testing"

	"go.ralva.dev/lib/mcpserver"
)

func TestReadOnlyAnnotations(t *testing.T) {
	t.Parallel()

	got := mcpserver.ReadOnlyAnnotations("List days", true)
	if got.Title != "List days" || !got.ReadOnlyHint || got.DestructiveHint == nil || *got.DestructiveHint ||
		!got.IdempotentHint || got.OpenWorldHint == nil || !*got.OpenWorldHint {
		t.Fatalf("ReadOnlyAnnotations() = %+v", got)
	}
}

func TestWriteAnnotations(t *testing.T) {
	t.Parallel()

	got := mcpserver.WriteAnnotations("Close day", false, true, false)
	if got.Title != "Close day" || got.ReadOnlyHint || got.DestructiveHint == nil || *got.DestructiveHint ||
		!got.IdempotentHint || got.OpenWorldHint == nil || *got.OpenWorldHint {
		t.Fatalf("WriteAnnotations() = %+v", got)
	}
}
