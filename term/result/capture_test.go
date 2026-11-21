package result_test

import (
	"testing"

	"go.ralva.dev/lib/term/result"
)

// TestCaptureRecordsTablesAndMessages pins order and accessors.
func TestCaptureRecordsTablesAndMessages(t *testing.T) {
	t.Parallel()

	capture := &result.Capture{}
	capture.AddTable(result.Data{Headers: []string{"ID"}, Rows: [][]any{{1}}})
	capture.AddMessage("first")
	capture.AddMessage("second")

	if got := capture.Tables(); len(got) != 1 || got[0].Headers[0] != "ID" {
		t.Fatalf("Tables() = %v, want one table with header ID", got)
	}
	if got := capture.Messages(); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("Messages() = %v, want [first second]", got)
	}
}

// TestCaptureRecordsRaw pins the Raw accessor, including the unset default.
func TestCaptureRecordsRaw(t *testing.T) {
	t.Parallel()

	capture := &result.Capture{}
	if got := capture.Raw(); got != "" {
		t.Fatalf("Raw() = %q before SetRaw, want empty", got)
	}

	capture.SetRaw(`{"a":1}`)
	if got := capture.Raw(); got != `{"a":1}` {
		t.Fatalf(`Raw() = %q, want {"a":1}`, got)
	}
}
