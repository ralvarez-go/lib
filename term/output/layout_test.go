package output_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ralvarezdev/termkit"
	"github.com/ralvarezdev/termkit/output"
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
			Layout:  termkit.TableBorderless,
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
			Layout:  termkit.TableHeaderless,
		}).Table(header, rows)

		return buf.String()
	}()
	if strings.Contains(strings.ToUpper(headerless), "NAME") {
		t.Fatalf("headerless table = %q, want no header row", headerless)
	}
}
