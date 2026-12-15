package cli_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/cli"
	"go.ralva.dev/lib/term/output"
)

// runFlag registers the flag on a throwaway command, sets it, and executes, so
// the PreRunE that validates the value actually runs.
func runFlag(t *testing.T, p *cli.Printer, value string, extra ...output.OutputFormat) error {
	t.Helper()

	ran := false
	cmd := &cobra.Command{
		Use: "x",
		RunE: func(*cobra.Command, []string) error {
			ran = true

			return nil
		},
	}
	p.AddFlag(cmd, extra...)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetErr(io.Discard)
	cmd.SetOut(io.Discard)
	if err := cmd.Flags().Set(cli.OutputFlag, value); err != nil {
		t.Fatalf("set --%s=%q: %v", cli.OutputFlag, value, err)
	}
	err := cmd.Execute()
	if err == nil && !ran {
		t.Fatal("RunE did not run")
	}

	return err //nolint:wrapcheck // the test asserts the command's own error
}

func TestAddFlag(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cli.NewPrinter(cli.OutputConfig{}).AddFlag(cmd, output.FormatCSV)

	flag := cmd.Flags().Lookup(cli.OutputFlag)
	if flag == nil {
		t.Fatal("no --output flag")
	}
	if flag.DefValue != string(output.FormatTable) {
		t.Errorf("default = %q, want table", flag.DefValue)
	}
	if !strings.Contains(flag.Usage, "table|json|yaml|csv") {
		t.Errorf("usage = %q, want the supported formats", flag.Usage)
	}
	if short := cmd.Flags().ShorthandLookup("o"); short == nil || short.Name != cli.OutputFlag {
		t.Error("missing -o shorthand on --output")
	}
	if !term.FormExcluded(cmd, cli.OutputFlag) {
		t.Error("--output should be excluded from session forms by default")
	}
}

func TestAddFlagKeepsFormFlag(t *testing.T) {
	t.Parallel()

	keep := false
	cmd := &cobra.Command{Use: "x"}
	cli.NewPrinter(cli.OutputConfig{ExcludeForm: &keep}).AddFlag(cmd)

	if term.FormExcluded(cmd, cli.OutputFlag) {
		t.Error("--output should stay in session forms when ExcludeForm is false")
	}
}

func TestAddFlagValidatesOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		extra   []output.OutputFormat
		wantErr bool
	}{
		{name: "table", value: "table"},
		{name: "json", value: "json"},
		{name: "yaml", value: "yaml"},
		{name: "empty", value: ""},
		{name: "legacy text", value: "text"},
		{name: "csv when added", value: "csv", extra: []output.OutputFormat{output.FormatCSV}},
		{name: "chart when added", value: "chart", extra: []output.OutputFormat{output.FormatChart}},
		{name: "csv when not added", value: "csv", wantErr: true},
		{name: "chart when not added", value: "chart", wantErr: true},
		{name: "unknown", value: "xml", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := runFlag(t, cli.NewPrinter(cli.OutputConfig{}), tt.value, tt.extra...)
			if (err != nil) != tt.wantErr {
				t.Fatalf("--output %q: err = %v, wantErr %v", tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestAddFlagUnknownOutputIsUsageError(t *testing.T) {
	t.Parallel()

	err := runFlag(t, cli.NewPrinter(cli.OutputConfig{}), "xml")
	if code := cli.ExitCode(err); code != cli.ExitUsage {
		t.Fatalf("ExitCode(%v) = %d, want %d", err, code, cli.ExitUsage)
	}
}

func TestAddFlagUsesErrorf(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("custom output error")
	p := cli.NewPrinter(cli.OutputConfig{
		Errorf: func(*cobra.Command, string, []output.OutputFormat) error {
			return sentinel
		},
	})

	if err := runFlag(t, p, "xml"); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want the Errorf error", err)
	}
}

func TestFormat(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	p := cli.NewPrinter(cli.OutputConfig{})
	p.AddFlag(cmd)

	if got := p.Format(cmd); got != output.FormatTable {
		t.Errorf("unset format = %q, want table", got)
	}
	if err := cmd.Flags().Set(cli.OutputFlag, string(output.FormatJSON)); err != nil {
		t.Fatal(err)
	}
	if got := p.Format(cmd); got != output.FormatJSON {
		t.Errorf("format = %q, want json", got)
	}
	if err := cmd.Flags().Set(cli.OutputFlag, "bogus"); err != nil {
		t.Fatal(err)
	}
	if got := p.Format(cmd); got != output.FormatTable {
		t.Errorf("unparseable format = %q, want the table fallback", got)
	}
}

func TestPrintUsesContextFormatter(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	f := output.NewWithOptions(io.Discard, output.FormatTable, output.Options{})
	cmd.SetContext(cli.WithFormatter(context.Background(), f))

	if got := cli.FormatterFromContext(cmd.Context()); got != f {
		t.Fatal("FormatterFromContext did not return the stored formatter")
	}

	called := false
	if err := cli.NewPrinter(cli.OutputConfig{}).Print(cmd, nil, func(*output.Formatter) {
		called = true
	}); err != nil || !called {
		t.Fatalf("Print: called = %v, err = %v", called, err)
	}
}

func TestWithFormatterNilIsNoop(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	if got := cli.WithFormatter(ctx, nil); got != ctx {
		t.Fatal("WithFormatter(ctx, nil) should return ctx unchanged")
	}
	//nolint:staticcheck // a nil ctx is the case under test
	if got := cli.FormatterFromContext(nil); got != nil {
		t.Fatal("FormatterFromContext(nil) should be nil")
	}
}
