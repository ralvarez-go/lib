package termkit

import "testing"

// TestCaptureRecordsTablesAndMessages pins order and accessors.
func TestCaptureRecordsTablesAndMessages(t *testing.T) {
	t.Parallel()

	capture := &Capture{}
	capture.AddTable(Data{Headers: []string{"ID"}, Rows: [][]any{{1}}})
	capture.AddMessage("first")
	capture.AddMessage("second")

	if got := capture.Tables(); len(got) != 1 || got[0].Headers[0] != "ID" {
		t.Fatalf("Tables() = %v, want one table with header ID", got)
	}
	if got := capture.Messages(); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("Messages() = %v, want [first second]", got)
	}
}
