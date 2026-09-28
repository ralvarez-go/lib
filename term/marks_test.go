package termkit

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestDividerWidth(t *testing.T) {
	t.Parallel()

	if got := Width(Divider()); got != DividerWidth {
		t.Fatalf("Width(Divider()) = %d, want %d", got, DividerWidth)
	}
}

func TestWriteHeader(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	WriteHeader(&buf, "Title")

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("WriteHeader produced %d lines, want 2 (title + divider)", len(lines))
	}
	if !strings.Contains(lines[0], "Title") {
		t.Fatalf("WriteHeader title line = %q, want it to contain %q", lines[0], "Title")
	}
	if Width(lines[1]) != DividerWidth {
		t.Fatalf("WriteHeader divider line width = %d, want %d", Width(lines[1]), DividerWidth)
	}
}

func TestWriteSectionHeader(t *testing.T) {
	t.Parallel()

	var withSubtitle bytes.Buffer
	WriteSectionHeader(&withSubtitle, "Title", "subtitle")
	lines := strings.Split(strings.TrimRight(withSubtitle.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("WriteSectionHeader produced %d lines, want 2", len(lines))
	}
	if !strings.Contains(lines[0], "Title") || !strings.Contains(lines[0], "subtitle") {
		t.Fatalf("WriteSectionHeader title line = %q, want title and subtitle both present", lines[0])
	}

	var noSubtitle bytes.Buffer
	WriteSectionHeader(&noSubtitle, "Title", "")
	firstLine, _, _ := strings.Cut(noSubtitle.String(), "\n")
	if strings.Contains(firstLine, "  ") {
		t.Fatalf("WriteSectionHeader with no subtitle = %q, want no subtitle padding", firstLine)
	}
}

func TestLastRunLine(t *testing.T) {
	t.Parallel()

	c := Capability{Color: false}

	ok := c.LastRunLine("install", nil)
	if !strings.Contains(ok, "install") || !strings.Contains(ok, "ok") {
		t.Fatalf("LastRunLine(nil err) = %q, want it to mention the command and ok", ok)
	}

	failed := c.LastRunLine("install", errors.New("boom"))
	if !strings.Contains(failed, "install") || !strings.Contains(failed, "boom") {
		t.Fatalf("LastRunLine(err) = %q, want it to mention the command and the error", failed)
	}
}

func TestMarksAreNonEmpty(t *testing.T) {
	t.Parallel()

	for name, mark := range map[string]string{
		"SuccessMark": SuccessMark,
		"WarnMark":    WarnMark,
		"ErrorMark":   ErrorMark,
		"ArrowMark":   ArrowMark,
	} {
		if mark == "" {
			t.Fatalf("%s is empty", name)
		}
	}
}
