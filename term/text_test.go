package termkit_test

import (
	"testing"

	"github.com/ralvarezdev/termkit"
)

func TestPadRight(t *testing.T) {
	t.Parallel()

	if got := termkit.PadRight("ab", 4); got != "ab  " {
		t.Fatalf("PadRight(ab,4) = %q, want %q", got, "ab  ")
	}
	if got := termkit.PadRight("abcd", 2); got != "abcd" {
		t.Fatalf("PadRight truncating = %q, want unchanged", got)
	}
	// ANSI-aware: a styled 2-char string pads by visible width, not byte length.
	styled := "\x1b[1mab\x1b[0m"
	if got := termkit.PadRight(styled, 4); got != styled+"  " {
		t.Fatalf("PadRight(styled,4) = %q, want styled + two spaces", got)
	}
}

func TestMaxWidthAndWidth(t *testing.T) {
	t.Parallel()

	if got := termkit.MaxWidth([]string{"a", "abc", "ab"}); got != 3 {
		t.Fatalf("MaxWidth = %d, want 3", got)
	}
	if got := termkit.Width("\x1b[1mabc\x1b[0m"); got != 3 {
		t.Fatalf("Width(styled) = %d, want 3", got)
	}
	if got := termkit.MaxWidth(nil); got != 0 {
		t.Fatalf("MaxWidth(nil) = %d, want 0", got)
	}
}
