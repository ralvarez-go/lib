// Package cli holds the cobra plumbing shared by termkit-based CLIs: the
// --output/-o flag, the format it selects, and the formatter a command renders
// through. A command implements one render path and every CLI that uses this
// package gets the same flag, validation, completion and session integration.
package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
	"github.com/ralvarezdev/termkit/output"
)

// OutputConfig configures a Printer.
type OutputConfig struct {
	// Options returns the formatter options for a command (palette, color
	// mode, chart sizing). Nil means zero Options.
	Options func(cmd *cobra.Command) output.Options
	// Errorf builds the error returned for a --output value the command does
	// not support. Nil builds a plain error. allowed is the command's set,
	// BaseFormats plus whatever AddFlag added.
	Errorf func(cmd *cobra.Command, value string, allowed []output.OutputFormat) error
	// ExcludeForm excludes the flag from a generated session form, so a form
	// cannot offer a format a session renders as pages. Nil means true.
	ExcludeForm *bool
}

// Printer owns one --output configuration and resolves a command's Formatter.
// It keeps no per-command state, so one Printer can be shared by every command
// in a binary.
type Printer struct{ cfg OutputConfig }

// formatterKey is the context key WithFormatter and FormatterFromContext share.
type formatterKey struct{}

const (
	// OutputFlag is the shared output-format flag name.
	OutputFlag = "output"
	// outputShort is the flag's shorthand.
	outputShort = "o"
)

// BaseFormats are the formats every --output flag accepts. A command adds
// output.FormatCSV and/or output.FormatChart through AddFlag.
var BaseFormats = []output.OutputFormat{output.FormatTable, output.FormatJSON, output.FormatYAML}

// NewPrinter returns a Printer for cfg.
func NewPrinter(cfg OutputConfig) *Printer { return &Printer{cfg: cfg} }

// AddFlag registers --output/-o on cmd. extra lists the formats this command
// supports on top of BaseFormats. A value outside that set — except the legacy
// "text" spelling of table — is rejected before the command runs.
func (p *Printer) AddFlag(cmd *cobra.Command, extra ...output.OutputFormat) {
	formats := append(slices.Clone(BaseFormats), extra...)
	cmd.Flags().StringP(
		OutputFlag, outputShort, string(output.FormatTable),
		"output format: "+strings.Join(output.Names(formats), "|"),
	)
	if p.excludeForm() {
		termkit.ExcludeFormFlags(cmd, OutputFlag)
	}
	_ = cmd.RegisterFlagCompletionFunc(
		OutputFlag,
		func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return output.Names(append(slices.Clone(formats), output.FormatText)), cobra.ShellCompDirectiveNoFileComp
		},
	)

	prev := cmd.PreRunE
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := p.check(cmd, formats); err != nil {
			return err
		}
		if prev != nil {
			return prev(cmd, args)
		}

		return nil
	}
}

// Format returns the format selected for cmd, or FormatTable when unset.
func (p *Printer) Format(cmd *cobra.Command) output.OutputFormat {
	raw, ok := outputValue(cmd)
	if !ok {
		return output.FormatTable
	}
	format, err := output.Parse(raw)
	if err != nil {
		return output.FormatTable
	}

	return format
}

// FormatterFor returns the formatter for cmd: the one a session stored in the
// context, or a new one writing to cmd's stdout with the configured options.
func (p *Printer) FormatterFor(cmd *cobra.Command) *output.Formatter {
	if f := FormatterFromContext(cmd.Context()); f != nil {
		return f
	}

	return output.NewWithOptions(cmd.OutOrStdout(), p.Format(cmd), p.options(cmd))
}

// Print renders data through the command's formatter: machine formats are
// encoded and table mode calls tableFn. Errors are wrapped as "render output".
func (p *Printer) Print(cmd *cobra.Command, data any, tableFn func(*output.Formatter)) error {
	if err := p.FormatterFor(cmd).Auto(data, tableFn); err != nil {
		return fmt.Errorf("render output: %w", err)
	}

	return nil
}

// FormatterFromContext returns the formatter a session stored with
// WithFormatter, or nil for a normal run.
func FormatterFromContext(ctx context.Context) *output.Formatter {
	if ctx == nil {
		return nil
	}
	f, ok := ctx.Value(formatterKey{}).(*output.Formatter)
	if !ok {
		return nil
	}

	return f
}

// WithFormatter returns a context carrying f, so a session can hand a
// formatter to a command it runs in-process. A nil f leaves ctx unchanged.
func WithFormatter(ctx context.Context, f *output.Formatter) context.Context {
	if f == nil {
		return ctx
	}

	return context.WithValue(ctx, formatterKey{}, f)
}

// outputValue returns the current --output value and whether cmd has the flag.
func outputValue(cmd *cobra.Command) (string, bool) {
	flag := cmd.Flags().Lookup(OutputFlag)
	if flag == nil {
		return "", false
	}

	return flag.Value.String(), true
}

// options returns the configured formatter options for cmd.
func (p *Printer) options(cmd *cobra.Command) output.Options {
	if p.cfg.Options == nil {
		return output.Options{}
	}

	return p.cfg.Options(cmd)
}

// excludeForm reports whether the flag should be omitted from session forms.
func (p *Printer) excludeForm() bool {
	return p.cfg.ExcludeForm == nil || *p.cfg.ExcludeForm
}

// check rejects a --output value cmd does not support.
func (p *Printer) check(cmd *cobra.Command, formats []output.OutputFormat) error {
	raw, ok := outputValue(cmd)
	if !ok {
		return nil
	}
	switch format := output.OutputFormat(raw); {
	case raw == "" || format == output.FormatText || slices.Contains(formats, format):
		return nil
	case p.cfg.Errorf != nil:
		return p.cfg.Errorf(cmd, raw, formats)
	default:
		return fmt.Errorf(
			"unknown --output format %q for %q (want %s)",
			raw, cmd.CommandPath(), strings.Join(output.Names(formats), "|"),
		)
	}
}
