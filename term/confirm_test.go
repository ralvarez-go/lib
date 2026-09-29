package termkit

import (
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestConfirm pins the rule: a non-terminal or in-session run proceeds without
// asking, --yes always proceeds, and a terminal run reads the answer.
func TestConfirm(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.SetErr(&strings.Builder{})

	if !Confirm(cmd, false, false, "Proceed?") {
		t.Fatal("Confirm on a non-terminal should proceed without asking")
	}

	cmd.SetIn(strings.NewReader("y\n"))
	if !Confirm(cmd, false, true, "Proceed?") {
		t.Fatal("Confirm should proceed on y")
	}

	cmd.SetIn(strings.NewReader("n\n"))
	if Confirm(cmd, false, true, "Proceed?") {
		t.Fatal("Confirm should not proceed on n")
	}

	cmd.SetIn(strings.NewReader(""))
	if !Confirm(cmd, true, true, "Proceed?") {
		t.Fatal("Confirm with --yes should proceed without reading")
	}

	cmd.SetContext(WithCapture(context.Background(), &Capture{}))
	if !Confirm(cmd, false, true, "Proceed?") {
		t.Fatal("Confirm inside a session should proceed without asking")
	}
}
