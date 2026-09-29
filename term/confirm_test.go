package termkit

import (
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestConfirm pins the non-TTY rule: a scripted run proceeds without asking, a
// terminal run reads the answer, and --yes or an in-session run always proceeds.
//
//nolint:paralleltest // swaps the package-level stdioIsTerminal
func TestConfirm(t *testing.T) {
	prev := stdioIsTerminal
	t.Cleanup(func() { stdioIsTerminal = prev })

	cmd := &cobra.Command{Use: "x"}
	cmd.SetErr(&strings.Builder{})

	stdioIsTerminal = func() bool { return false }
	if !Confirm(cmd, false, "Proceed?") {
		t.Fatal("Confirm on a non-terminal should proceed without asking")
	}

	stdioIsTerminal = func() bool { return true }
	cmd.SetIn(strings.NewReader("y\n"))
	if !Confirm(cmd, false, "Proceed?") {
		t.Fatal("Confirm should proceed on y")
	}

	cmd.SetIn(strings.NewReader("n\n"))
	if Confirm(cmd, false, "Proceed?") {
		t.Fatal("Confirm should not proceed on n")
	}

	cmd.SetIn(strings.NewReader(""))
	if !Confirm(cmd, true, "Proceed?") {
		t.Fatal("Confirm with --yes should proceed without reading")
	}

	cmd.SetContext(WithCapture(context.Background(), &Capture{}))
	if !Confirm(cmd, false, "Proceed?") {
		t.Fatal("Confirm inside a session should proceed without asking")
	}
}
