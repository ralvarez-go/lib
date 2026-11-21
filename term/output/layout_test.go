package output_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/output"
	termresult "go.ralva.dev/lib/term/result"
)

func TestTableLayout(t *testing.T) {
	t.Parallel()

	header := []string{"Name", "Version"}
	rows := [][]any{{"caveman", "1.0.0"}}

	boxed := func() string {
		var buf bytes.Buffer
		output.New(&buf, output.FormatTable, "never", true, false).Table(header, rows)

		return buf.String()
	}()
	if !strings.ContainsAny(boxed, "┌│└") {
		t.Fatalf("default table = %q, want the boxed layout", boxed)
	}

	borderless := func() string {
		var buf bytes.Buffer
		output.NewWithOptions(&buf, output.FormatTable, output.Options{
			NoColor: true,
			Layout:  termformat.TableBorderless,
		}).Table(header, rows)

		return buf.String()
	}()
	if strings.ContainsAny(borderless, "┌│└├") {
		t.Fatalf("borderless table = %q, want no box characters", borderless)
	}
	if !strings.Contains(borderless, "caveman") {
		t.Fatalf("borderless table = %q, want the row", borderless)
	}

	headerless := func() string {
		var buf bytes.Buffer
		output.NewWithOptions(&buf, output.FormatTable, output.Options{
			NoColor: true,
			Layout:  termformat.TableHeaderless,
		}).Table(header, rows)

		return buf.String()
	}()
	if strings.Contains(strings.ToUpper(headerless), "NAME") {
		t.Fatalf("headerless table = %q, want no header row", headerless)
	}
}

func TestRenderHonorsLayout(t *testing.T) {
	t.Parallel()

	type row struct{ Name string }
	items := []row{{"caveman"}}

	var buf bytes.Buffer
	f := output.NewWithOptions(&buf, output.FormatTable, output.Options{NoColor: true})
	err := output.Render(f, items, output.Table[row]{
		Headers:    []string{"Name"},
		Borderless: true,
		Row:        func(r row) []any { return []any{r.Name} },
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(buf.String(), "\u250c\u2502\u2514") {
		t.Fatalf("Render with Borderless = %q, want no box", buf.String())
	}
}

func TestJSONCapturedAsRaw(t *testing.T) {
	t.Parallel()

	f := output.New(io.Discard, output.FormatJSON, "never", true, false)
	capture := &termresult.Capture{}
	f.SetCapture(capture)

	if err := f.JSON(map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if got := capture.Raw(); !strings.Contains(got, `"a": 1`) {
		t.Fatalf("captured raw = %q, want the JSON payload", got)
	}
}

func TestRenderSetsCaptureTitle(t *testing.T) {
	t.Parallel()

	type row struct{ Name string }
	capture := &termresult.Capture{}
	f := output.New(io.Discard, output.FormatTable, "never", true, false)
	f.SetCapture(capture)

	err := output.Render(f, []row{{"caveman"}}, output.Table[row]{
		Title:   "Project",
		Headers: []string{"Name"},
		Row:     func(r row) []any { return []any{r.Name} },
	})
	if err != nil {
		t.Fatal(err)
	}
	if tables := capture.Tables(); len(tables) != 1 || tables[0].Title != "Project" {
		t.Fatalf("captured tables = %+v, want Title=Project", capture.Tables())
	}
}
