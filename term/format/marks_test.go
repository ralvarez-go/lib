package format_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"go.ralva.dev/lib/term/format"
)

func TestDividerWidth(t *testing.T) {
	t.Parallel()

	if got := format.Width(format.TokyoNight.Divider()); got != format.DividerWidth {
		t.Fatalf("Width(Divider()) = %d, want %d", got, format.DividerWidth)
	}
}

func TestWriteHeader(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	format.TokyoNight.WriteHeader(&buf, "Title")

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("WriteHeader produced %d lines, want 2 (title + divider)", len(lines))
	}
	if !strings.Contains(lines[0], "Title") {
		t.Fatalf("WriteHeader title line = %q, want it to contain %q", lines[0], "Title")
	}
	if format.Width(lines[1]) != format.DividerWidth {
		t.Fatalf("WriteHeader divider line width = %d, want %d", format.Width(lines[1]), format.DividerWidth)
	}
}

func TestWriteSectionHeader(t *testing.T) {
	t.Parallel()

	var withSubtitle bytes.Buffer
	format.TokyoNight.WriteSectionHeader(&withSubtitle, "Title", "subtitle")
	lines := strings.Split(strings.TrimRight(withSubtitle.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("WriteSectionHeader produced %d lines, want 2", len(lines))
	}
	if !strings.Contains(lines[0], "Title") || !strings.Contains(lines[0], "subtitle") {
		t.Fatalf("WriteSectionHeader title line = %q, want title and subtitle both present", lines[0])
	}

	var noSubtitle bytes.Buffer
	format.TokyoNight.WriteSectionHeader(&noSubtitle, "Title", "")
	firstLine, _, _ := strings.Cut(noSubtitle.String(), "\n")
	if strings.Contains(firstLine, "  ") {
		t.Fatalf("WriteSectionHeader with no subtitle = %q, want no subtitle padding", firstLine)
	}
}

func TestLastRunLine(t *testing.T) {
	t.Parallel()

	c := format.Capability{Color: false}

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
		"SuccessMark": format.TokyoNight.SuccessMark(),
		"WarnMark":    format.TokyoNight.WarnMark(),
		"ErrorMark":   format.TokyoNight.ErrorMark(),
		"ArrowMark":   format.TokyoNight.ArrowMark(),
	} {
		if mark == "" {
			t.Fatalf("%s is empty", name)
		}
	}
}

func TestDividerN(t *testing.T) {
	t.Parallel()

	if got := format.Width(format.TokyoNight.DividerN(10)); got != 10 {
		t.Fatalf("DividerN(10) width = %d, want 10", got)
	}
	if got := format.TokyoNight.DividerN(0); got != "" {
		t.Fatalf("DividerN(0) = %q, want empty", got)
	}
}
