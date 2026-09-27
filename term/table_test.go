package termkit

import (
	"bytes"
	"strings"
	"testing"
)

type projectItem struct {
	ID   int
	Name string
}

// TestWriteTableWritesHeadersAndCells pins the plain write path.
func TestWriteTableWritesHeadersAndCells(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	WriteTable(&buf, []string{"ID", "Name"}, [][]any{{7, "seven"}}, false, nil)
	out := buf.String()
	for _, want := range []string{"ID", "NAME", "seven"} {
		if !strings.Contains(out, want) {
			t.Fatalf("WriteTable() output %q missing %q", out, want)
		}
	}
}

// TestWriteTableColorExcludedHasNoANSI pins that color=false never emits codes.
func TestWriteTableColorExcludedHasNoANSI(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	WriteTable(&buf, []string{"Status"}, [][]any{{"failed"}}, false, nil)
	if strings.ContainsRune(buf.String(), '\x1b') {
		t.Fatalf("color-excluded output contains ANSI escape: %q", buf.String())
	}
}

// TestWriteTableColorizesKnownStatus pins that color=true colorizes keywords.
func TestWriteTableColorizesKnownStatus(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	WriteTable(&buf, []string{"Status"}, [][]any{{"failed"}}, true, nil)
	if !strings.ContainsRune(buf.String(), '\x1b') {
		t.Fatalf("color output has no ANSI escape: %q", buf.String())
	}
}

// TestWriteTableHeaderUsesAccentColor pins that the header is styled from the
// active Palette (TitleStyle/ColorAccent), not a fixed go-pretty style, and
// survives go-pretty's upper-casing without corrupting the ANSI codes.
func TestWriteTableHeaderUsesAccentColor(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	WriteTable(&buf, []string{"status"}, [][]any{{"ok"}}, true, nil)
	out := buf.String()
	if !strings.Contains(out, TitleStyle.Render("STATUS")) {
		t.Fatalf("WriteTable() header not styled with TitleStyle: %q", out)
	}
}

// TestSortRows pins ascending, descending, and case-insensitive ordering.
func TestSortRows(t *testing.T) {
	t.Parallel()

	header := []string{"Name", "N"}
	rows := [][]any{{"banana", 2}, {"apple", 3}, {"Cherry", 1}}

	t.Run("ascending is case-insensitive", func(t *testing.T) {
		t.Parallel()

		got := SortRows(header, rows, &Sort{Column: "name"})
		if got[0][0] != "apple" || got[1][0] != "banana" || got[2][0] != "Cherry" {
			t.Fatalf("SortRows(asc) = %v, want apple, banana, Cherry", got)
		}
	})

	t.Run("descending reverses", func(t *testing.T) {
		t.Parallel()

		got := SortRows(header, rows, &Sort{Column: "name", Desc: true})
		if got[0][0] != "Cherry" || got[2][0] != "apple" {
			t.Fatalf("SortRows(desc) = %v, want Cherry first and apple last", got)
		}
	})

	t.Run("nil sort returns rows unchanged", func(t *testing.T) {
		t.Parallel()

		got := SortRows(header, rows, nil)
		if len(got) != len(rows) || got[0][0] != "banana" {
			t.Fatalf("SortRows(nil) = %v, want original order", got)
		}
	})
}

// TestSortRowsDoesNotMutateInput pins the clone-before-sort behavior.
func TestSortRowsDoesNotMutateInput(t *testing.T) {
	t.Parallel()

	header := []string{"Name"}
	rows := [][]any{{"b"}, {"a"}}
	_ = SortRows(header, rows, &Sort{Column: "Name"})
	if rows[0][0] != "b" || rows[1][0] != "a" {
		t.Fatalf("SortRows mutated its input: %v", rows)
	}
}

// TestRowsProjectsItems pins the Row projection.
func TestRowsProjectsItems(t *testing.T) {
	t.Parallel()

	items := []projectItem{{ID: 1, Name: "a"}, {ID: 2, Name: "b"}}
	got := Rows(items, Table[projectItem]{
		Headers: []string{"ID", "Name"},
		Row:     func(it projectItem) []any { return []any{it.ID, it.Name} },
	})
	if len(got) != 2 || got[0][0] != 1 || got[1][1] != "b" {
		t.Fatalf("Rows() = %v, want [[1 a] [2 b]]", got)
	}
}

// TestWriteTableStyledBorderless pins that the borderless style drops the box
// while still emitting headers and cells.
func TestWriteTableStyledBorderless(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	WriteTableStyled(&buf, []string{"ID", "Name"}, [][]any{{7, "seven"}}, false, nil, true, false)
	out := buf.String()
	for _, want := range []string{"ID", "NAME", "seven"} {
		if !strings.Contains(out, want) {
			t.Fatalf("borderless output %q missing %q", out, want)
		}
	}
	if strings.ContainsAny(out, "│├┼┌┐└┘─") {
		t.Fatalf("borderless output still has box drawing: %q", out)
	}
}

// TestWriteTableStyledHeaderless pins that headerless drops the header row
// (its text never appears) while cells still render, for a bare name+
// description list with no column titles.
func TestWriteTableStyledHeaderless(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	WriteTableStyled(&buf, []string{"ID", "Name"}, [][]any{{7, "seven"}}, false, nil, true, true)
	out := buf.String()
	if strings.Contains(out, "ID") || strings.Contains(out, "NAME") {
		t.Fatalf("headerless output %q should not contain header text", out)
	}
	if !strings.Contains(out, "7") || !strings.Contains(out, "seven") {
		t.Fatalf("headerless output %q missing cells", out)
	}
}
