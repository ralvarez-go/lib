package termkit_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ralvarezdev/termkit"
)

type projectItem struct {
	Name string
	ID   int
}

// TestWriteTableWritesHeadersAndCells pins the plain write path.
func TestWriteTableWritesHeadersAndCells(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	termkit.WriteTable(&buf, []string{"ID", "Name"}, [][]any{{7, "seven"}}, false, nil, termkit.TokyoNight)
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
	termkit.WriteTable(&buf, []string{"Status"}, [][]any{{"failed"}}, false, nil, termkit.TokyoNight)
	if strings.ContainsRune(buf.String(), '\x1b') {
		t.Fatalf("color-excluded output contains ANSI escape: %q", buf.String())
	}
}

// TestWriteTableColorizesKnownStatus pins that color=true colorizes keywords.
func TestWriteTableColorizesKnownStatus(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	termkit.WriteTable(&buf, []string{"Status"}, [][]any{{"failed"}}, true, nil, termkit.TokyoNight)
	if !strings.ContainsRune(buf.String(), '\x1b') {
		t.Fatalf("color output has no ANSI escape: %q", buf.String())
	}
}

// TestWriteTableHeaderUsesAccentColor pins that the header is styled from the
// given Theme (TitleStyle), not a fixed go-pretty style, and
// survives go-pretty's upper-casing without corrupting the ANSI codes.
func TestWriteTableHeaderUsesAccentColor(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	termkit.WriteTable(&buf, []string{"status"}, [][]any{{"ok"}}, true, nil, termkit.TokyoNight)
	out := buf.String()
	if !strings.Contains(out, termkit.TokyoNight.TitleStyle().Render("STATUS")) {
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

		got := termkit.SortRows(header, rows, &termkit.Sort{Column: "name"})
		if got[0][0] != "apple" || got[1][0] != "banana" || got[2][0] != "Cherry" {
			t.Fatalf("SortRows(asc) = %v, want apple, banana, Cherry", got)
		}
	})

	t.Run("descending reverses", func(t *testing.T) {
		t.Parallel()

		got := termkit.SortRows(header, rows, &termkit.Sort{Column: "name", Desc: true})
		if got[0][0] != "Cherry" || got[2][0] != "apple" {
			t.Fatalf("SortRows(desc) = %v, want Cherry first and apple last", got)
		}
	})

	t.Run("nil sort returns rows unchanged", func(t *testing.T) {
		t.Parallel()

		got := termkit.SortRows(header, rows, nil)
		if len(got) != len(rows) || got[0][0] != "banana" {
			t.Fatalf("SortRows(nil) = %v, want original order", got)
		}
	})
}

// TestSortRowsDurationNumeric pins that a duration-shaped column sorts by
// actual elapsed time, not alphabetically: "45min", "1h 30min", "2h" sort in
// that order numerically (45, 90, 120 minutes), but alphabetically "1h
// 30min" would sort before "2h" before "45min" — a real, different order,
// not just a coincidental match.
func TestSortRowsDurationNumeric(t *testing.T) {
	t.Parallel()

	header := []string{"Task", "Duration"}
	rows := [][]any{
		{"a", "2h"},
		{"b", "45min"},
		{"c", "1h 30min"},
	}

	got := termkit.SortRows(header, rows, &termkit.Sort{Column: "Duration"})
	want := []string{"45min", "1h 30min", "2h"}
	for i, w := range want {
		if got[i][1] != w {
			t.Fatalf("SortRows(duration asc) = %v, want order %v", got, want)
		}
	}

	gotDesc := termkit.SortRows(header, rows, &termkit.Sort{Column: "Duration", Desc: true})
	wantDesc := []string{"2h", "1h 30min", "45min"}
	for i, w := range wantDesc {
		if gotDesc[i][1] != w {
			t.Fatalf("SortRows(duration desc) = %v, want order %v", gotDesc, wantDesc)
		}
	}
}

// TestSortRowsPlainNumeric pins that a column of plain numeric strings sorts
// by value, not lexically: "2" before "10" before "33", not "10" before "2".
func TestSortRowsPlainNumeric(t *testing.T) {
	t.Parallel()

	header := []string{"Count"}
	rows := [][]any{{"33"}, {"2"}, {"10"}}

	got := termkit.SortRows(header, rows, &termkit.Sort{Column: "Count"})
	want := []string{"2", "10", "33"}
	for i, w := range want {
		if got[i][0] != w {
			t.Fatalf("SortRows(numeric asc) = %v, want order %v", got, want)
		}
	}
}

// TestWriteTableSortsDurationNumerically pins the same numeric-duration
// ordering through WriteTable's own render path (go-pretty's CustomLess),
// not just SortRows.
func TestWriteTableSortsDurationNumerically(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	termkit.WriteTable(&buf, []string{"Task", "Duration"},
		[][]any{{"a", "2h"}, {"b", "45min"}, {"c", "1h 30min"}},
		false, &termkit.Sort{Column: "Duration"}, termkit.TokyoNight)

	out := buf.String()
	posA, posB, posC := strings.Index(out, "a"), strings.Index(out, "b"), strings.Index(out, "c")
	if posB >= posC || posC >= posA {
		t.Fatalf("WriteTable sorted-by-duration output out of order (want b, c, a):\n%s", out)
	}
}

// TestSortRowsDoesNotMutateInput pins the clone-before-sort behavior.
func TestSortRowsDoesNotMutateInput(t *testing.T) {
	t.Parallel()

	header := []string{"Name"}
	rows := [][]any{{"b"}, {"a"}}
	_ = termkit.SortRows(header, rows, &termkit.Sort{Column: "Name"})
	if rows[0][0] != "b" || rows[1][0] != "a" {
		t.Fatalf("SortRows mutated its input: %v", rows)
	}
}

// TestRowsProjectsItems pins the Row projection.
func TestRowsProjectsItems(t *testing.T) {
	t.Parallel()

	items := []projectItem{{ID: 1, Name: "a"}, {ID: 2, Name: "b"}}
	got := termkit.Rows(items, termkit.Table[projectItem]{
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
	termkit.WriteTableStyled(
		&buf,
		[]string{"ID", "Name"},
		[][]any{{7, "seven"}},
		false,
		nil,
		termkit.TableBorderless,
		termkit.TokyoNight,
	)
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
	termkit.WriteTableStyled(
		&buf,
		[]string{"ID", "Name"},
		[][]any{{7, "seven"}},
		false,
		nil,
		termkit.TableHeaderless,
		termkit.TokyoNight,
	)
	out := buf.String()
	if strings.Contains(out, "ID") || strings.Contains(out, "NAME") {
		t.Fatalf("headerless output %q should not contain header text", out)
	}
	if !strings.Contains(out, "7") || !strings.Contains(out, "seven") {
		t.Fatalf("headerless output %q missing cells", out)
	}
}

func TestMatchHeaderAndColumnIndex(t *testing.T) {
	t.Parallel()

	header := []string{"ID", "Duration", "Status"}
	if got, ok := termkit.MatchHeader(header, "duration"); !ok || got != "Duration" {
		t.Fatalf("MatchHeader(duration) = %q, %v, want Duration", got, ok)
	}
	if idx, ok := termkit.ColumnIndex(header, "STATUS"); !ok || idx != 2 {
		t.Fatalf("ColumnIndex(STATUS) = %d, %v, want 2", idx, ok)
	}
	if _, ok := termkit.ColumnIndex(header, "nope"); ok {
		t.Fatal("ColumnIndex should reject an unknown header")
	}
}

func TestTableLayoutString(t *testing.T) {
	t.Parallel()

	cases := map[termkit.TableLayout]string{
		termkit.TableBoxed:      "boxed",
		termkit.TableBorderless: "borderless",
		termkit.TableHeaderless: "headerless",
	}
	for layout, want := range cases {
		if got := layout.String(); got != want {
			t.Errorf("TableLayout(%d).String() = %q, want %q", layout, got, want)
		}
	}
	if got := termkit.TableLayout(99).String(); got != "boxed" {
		t.Errorf("unknown TableLayout.String() = %q, want boxed", got)
	}
}
