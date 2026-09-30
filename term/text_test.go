package termkit_test

import (
	"strings"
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

func TestPadLeft(t *testing.T) {
	t.Parallel()

	if got := termkit.PadLeft("ab", 5); got != "   ab" {
		t.Fatalf("PadLeft(ab, 5) = %q, want \"   ab\"", got)
	}
	if got := termkit.PadLeft("abcdef", 3); got != "abcdef" {
		t.Fatalf("PadLeft should not truncate, got %q", got)
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()

	got := termkit.Truncate("hello", 4)
	if termkit.Width(got) != 4 || !strings.HasSuffix(got, "…") {
		t.Fatalf("Truncate(hello, 4) = %q, want a 4-wide ellipsized string", got)
	}
	if got := termkit.Truncate("hi", 4); got != "hi" {
		t.Fatalf("Truncate should leave a short string alone, got %q", got)
	}
	if got := termkit.Truncate("hello", 0); got != "" {
		t.Fatalf("Truncate(hello, 0) = %q, want empty", got)
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()

	for line := range strings.SplitSeq(termkit.Wrap("one two three", 7), "\n") {
		if termkit.Width(line) > 7 {
			t.Fatalf("Wrap line %q exceeds 7 columns", line)
		}
	}
}
