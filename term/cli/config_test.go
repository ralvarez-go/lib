package cli_test

import (
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit/cli"
	"github.com/ralvarezdev/termkit/output"
)

func TestAddFlagCustomFormats(t *testing.T) {
	t.Parallel()

	cfg := cli.OutputConfig{Formats: []output.OutputFormat{output.FormatText, output.FormatJSON}}

	cmd := &cobra.Command{Use: "x"}
	cli.NewPrinter(cfg).AddFlag(cmd)
	usage := cmd.Flags().Lookup(cli.OutputFlag).Usage
	if !strings.Contains(usage, "text|json") || strings.Contains(usage, "yaml") {
		t.Errorf("usage = %q, want text|json only", usage)
	}

	// table is not offered, so it is rejected.
	if err := runFlag(t, cli.NewPrinter(cfg), "table"); err == nil {
		t.Error("-o table should be rejected when only text|json are offered")
	}
	if err := runFlag(t, cli.NewPrinter(cfg), "json"); err != nil {
		t.Errorf("-o json: %v", err)
	}
}

func TestAddFlagUsage(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cli.NewPrinter(cli.OutputConfig{
		Usage: func([]output.OutputFormat) string { return "pick one" },
	}).AddFlag(cmd)

	if got := cmd.Flags().Lookup(cli.OutputFlag).Usage; got != "pick one" {
		t.Errorf("usage = %q, want the custom text", got)
	}
}

func TestFormatDefault(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	p := cli.NewPrinter(cli.OutputConfig{
		Default: func(*cobra.Command) output.OutputFormat { return output.FormatJSON },
	})
	p.AddFlag(cmd)

	if got := p.Format(cmd); got != output.FormatJSON {
		t.Errorf("Format = %q, want json from Default", got)
	}
	if err := cmd.Flags().Set(cli.OutputFlag, string(output.FormatYAML)); err != nil {
		t.Fatal(err)
	}
	if got := p.Format(cmd); got != output.FormatYAML {
		t.Errorf("Format = %q, want yaml: the flag wins over Default", got)
	}
}

func TestCheckRejectsDefaultOutsideFormats(t *testing.T) {
	t.Parallel()

	ran := false
	cmd := &cobra.Command{
		Use: "x",
		RunE: func(*cobra.Command, []string) error {
			ran = true

			return nil
		},
	}
	cli.NewPrinter(cli.OutputConfig{
		Formats: []output.OutputFormat{output.FormatTable, output.FormatJSON},
		Default: func(*cobra.Command) output.OutputFormat { return output.FormatCSV },
	}).AddFlag(cmd)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetErr(io.Discard)
	cmd.SetOut(io.Discard)

	if err := cmd.Execute(); err == nil {
		t.Error("a Default outside Formats should be rejected")
	}
	if ran {
		t.Error("RunE ran despite an invalid Default")
	}
}

func TestAddFlagPersistent(t *testing.T) {
	t.Parallel()

	var (
		loaded bool
		got    output.OutputFormat
	)
	p := cli.NewPrinter(cli.OutputConfig{
		Persistent: true,
		Default: func(*cobra.Command) output.OutputFormat {
			if loaded {
				return output.FormatJSON
			}

			return output.FormatTable
		},
	})
	root := &cobra.Command{Use: "root"}
	root.PersistentPreRunE = func(*cobra.Command, []string) error {
		loaded = true

		return nil
	}
	p.AddFlag(root, output.FormatCSV)

	if root.PersistentFlags().Lookup(cli.OutputFlag) == nil {
		t.Error("--output should be registered persistently")
	}

	child := &cobra.Command{
		Use: "child",
		RunE: func(cmd *cobra.Command, _ []string) error {
			got = p.Format(cmd)

			return nil
		},
	}
	root.AddCommand(child)
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetErr(io.Discard)
	root.SetOut(io.Discard)
	root.SetArgs([]string{"child"})

	if err := root.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got != output.FormatJSON {
		t.Errorf("Format = %q, want json: Default runs after PersistentPreRunE loaded config", got)
	}
}

func TestAddFlagPersistentValidatesAfterPreRunE(t *testing.T) {
	t.Parallel()

	var loaded, ran bool
	p := cli.NewPrinter(cli.OutputConfig{
		Persistent: true,
		Formats:    []output.OutputFormat{output.FormatTable, output.FormatJSON},
		Default: func(*cobra.Command) output.OutputFormat {
			if loaded {
				return output.FormatCSV // not in Formats
			}

			return output.FormatTable
		},
	})
	root := &cobra.Command{Use: "root"}
	root.PersistentPreRunE = func(*cobra.Command, []string) error {
		loaded = true

		return nil
	}
	p.AddFlag(root)

	child := &cobra.Command{
		Use: "child",
		RunE: func(*cobra.Command, []string) error {
			ran = true

			return nil
		},
	}
	root.AddCommand(child)
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetErr(io.Discard)
	root.SetOut(io.Discard)
	root.SetArgs([]string{"child"})

	if err := root.Execute(); err == nil {
		t.Error("validation should run after PersistentPreRunE and reject the loaded Default")
	}
	if ran {
		t.Error("RunE ran despite an invalid Default")
	}
}

func TestAddFlagStaticDefault(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	p := cli.NewPrinter(cli.OutputConfig{
		Formats:       []output.OutputFormat{output.FormatText, output.FormatJSON},
		DefaultFormat: output.FormatText,
	})
	p.AddFlag(cmd)

	if got := cmd.Flags().Lookup(cli.OutputFlag).DefValue; got != string(output.FormatText) {
		t.Errorf("DefValue = %q, want text", got)
	}
	if got := p.Format(cmd); got != output.FormatText {
		t.Errorf("Format = %q, want text from DefaultFormat", got)
	}
}
