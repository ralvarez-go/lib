package termkit

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// confirmYes is the affirmative answer Confirm accepts (alongside "y").
const confirmYes = "yes"

// stdioIsTerminal reports whether both stdin and stdout are terminals. It is a
// variable so tests can stand in for a terminal.
var stdioIsTerminal = func() bool {
	return IsTTY() && isCharDevice(os.Stdin)
}

// Confirm asks a yes/no question before a destructive action and reports
// whether to proceed. It proceeds without asking when yes is set, when running
// inside an interactive session (whose own confirmation already happened), or
// when stdin and stdout are not both terminals (scripts, pipes, CI) — so a
// scripted run never hangs on a prompt it cannot answer. On a terminal it
// writes prompt to stderr and reads the answer from stdin, treating anything
// but y/yes as no.
func Confirm(cmd *cobra.Command, yes bool, prompt string) bool {
	if yes || InCapture(cmd.Context()) || !stdioIsTerminal() {
		return true
	}
	if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "%s [y/N] ", prompt); err != nil {
		return false
	}
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", confirmYes:
		return true
	default:
		return false
	}
}

// isCharDevice reports whether f is a character device (an interactive TTY).
func isCharDevice(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
