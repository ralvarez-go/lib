package commonv1_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	commonv1 "go.ralva.dev/lib/protobuf/gen/go/ralvarezdev/common/v1"
)

// TestDateRoundTrip imports the generated package and moves one message through
// the codec. Importing it is the assertion: the package's init panicked when its
// descriptor was inconsistent, and nothing here ran it.
func TestDateRoundTrip(t *testing.T) {
	t.Parallel()

	in := &commonv1.Date{Year: 2026, Month: 11, Day: 20}
	raw, err := proto.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var out commonv1.Date
	if err := proto.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.GetYear() != 2026 || out.GetMonth() != 11 || out.GetDay() != 20 {
		t.Fatalf("round trip lost the day: %+v", &out)
	}
}
