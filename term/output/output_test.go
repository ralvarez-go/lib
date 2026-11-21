package output_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"go.ralva.dev/lib/term/chart"
	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/output"
	termresult "go.ralva.dev/lib/term/result"
)

// row is a minimal table item for the render tests.
type row struct {
	Name string
	N    int
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    output.OutputFormat
		wantErr bool
	}{
		{name: "empty means table", in: "", want: output.FormatTable},
		{name: "table", in: "table", want: output.FormatTable},
		{name: "legacy text", in: "text", want: output.FormatText},
		{name: "json", in: "json", want: output.FormatJSON},
		{name: "yaml", in: "yaml", want: output.FormatYAML},
		{name: "csv", in: "csv", want: output.FormatCSV},
		{name: "chart", in: "chart", want: output.FormatChart},
		{name: "unknown", in: "xml", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := output.Parse(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) = %q, want error", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("Parse(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNames(t *testing.T) {
	t.Parallel()

	got := output.Names([]output.OutputFormat{output.FormatTable, output.FormatJSON})
	if want := []string{"table", "json"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Names = %v, want %v", got, want)
	}
}

func TestJSONAndYAML(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	f := output.New(&buf, output.FormatJSON, "never", true, false)
	if err := f.JSON(map[string]int{"a": 1}); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if !strings.Contains(buf.String(), `"a": 1`) {
		t.Fatalf("JSON output = %q", buf.String())
	}

	buf.Reset()
	f = output.New(&buf, output.FormatYAML, "never", true, false)
	if err := f.YAML(map[string]int{"a": 1}); err != nil {
		t.Fatalf("YAML: %v", err)
	}
	if !strings.Contains(buf.String(), "a: 1") {
		t.Fatalf("YAML output = %q", buf.String())
	}
}

func TestAutoCSV(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	f := output.New(&buf, output.FormatCSV, "never", true, false)
	err := f.Auto(nil, func(out *output.Formatter) {
		out.Table([]string{"A", "B"}, [][]any{{1, 2}})
	})
	if err != nil {
		t.Fatalf("Auto csv: %v", err)
	}
	if got := buf.String(); got != "A,B\n1,2\n" {
		t.Fatalf("CSV = %q, want header and row", got)
	}

	// A table function that never emits a table is a CSV error.
	f = output.New(io.Discard, output.FormatCSV, "never", true, false)
	if err := f.Auto(nil, func(*output.Formatter) {}); !errors.Is(err, output.ErrCSVUnsupported) {
		t.Fatalf("Auto with no table = %v, want ErrCSVUnsupported", err)
	}
	if err := f.Auto(nil, nil); !errors.Is(err, output.ErrCSVUnsupported) {
		t.Fatalf("Auto nil tableFn = %v, want ErrCSVUnsupported", err)
	}
}

func TestCaptureRecordsTablesAndMessages(t *testing.T) {
	t.Parallel()

	f := output.New(io.Discard, output.FormatTable, "never", true, false)
	capture := &termresult.Capture{}
	f.SetCapture(capture)
	if !f.Captured() {
		t.Fatal("Captured() = false after SetCapture")
	}

	f.Table([]string{"A"}, [][]any{{1}})
	f.Println("note")

	if tables := capture.Tables(); len(tables) != 1 || tables[0].Headers[0] != "A" {
		t.Fatalf("captured tables = %+v", capture.Tables())
	}
	if msgs := capture.Messages(); len(msgs) != 1 || msgs[0] != "note" {
		t.Fatalf("captured messages = %v", msgs)
	}
}

func TestChartIsNoOpForMachineFormats(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	f := output.New(&buf, output.FormatJSON, "never", true, false)
	if f.Chart("t", []chart.Series{{Name: "x", Values: []float64{1, 2}}}) {
		t.Fatal("Chart under json should be a no-op")
	}
	if buf.Len() != 0 {
		t.Fatalf("Chart wrote %q under json", buf.String())
	}
}

func TestRenderSortKeepsIDsAligned(t *testing.T) {
	t.Parallel()

	f := output.New(io.Discard, output.FormatTable, "never", true, false)
	capture := &termresult.Capture{}
	f.SetCapture(capture)

	tbl := output.Table[row]{
		Headers: []string{"NAME", "N"},
		Row:     func(r row) []any { return []any{r.Name, r.N} },
		ID:      func(r row) string { return r.Name },
		Sort:    &termformat.Sort{Column: "N"},
	}
	if err := output.Render(f, []row{{Name: "b", N: 2}, {Name: "a", N: 1}}, tbl); err != nil {
		t.Fatalf("Render: %v", err)
	}

	tables := capture.Tables()
	if len(tables) != 1 {
		t.Fatalf("captured tables = %d, want 1", len(tables))
	}
	if got := tables[0].IDs; len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("IDs = %v, want [a b] aligned with the sort", got)
	}
}

func TestRenderRowsWithRecordsIDsAndActions(t *testing.T) {
	t.Parallel()

	f := output.New(io.Discard, output.FormatTable, "never", true, false)
	capture := &termresult.Capture{}
	f.SetCapture(capture)

	rows := [][]any{{"a", 1}, {"b", 2}}
	actions := []termresult.RowAction{{Key: "x", Label: "do"}}
	if err := output.RenderRowsWith(f, nil, []string{"NAME", "N"}, rows, []string{"a", "b"}, actions); err != nil {
		t.Fatalf("RenderRowsWith: %v", err)
	}

	tables := capture.Tables()
	if len(tables) != 1 {
		t.Fatalf("captured tables = %d, want 1", len(tables))
	}
	if got := tables[0].IDs; len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("IDs = %v, want [a b]", got)
	}
	if got := tables[0].Actions; len(got) != 1 || got[0].Key != "x" {
		t.Fatalf("Actions = %+v, want one x", got)
	}
}
