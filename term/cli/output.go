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

// OutputConfig configures a Printer. The zero value gives the common case:
// a local --output flag over BaseFormats, defaulting to table.
type OutputConfig struct {
	// Default returns the format when --output was not given, e.g. from a
	// config file. Nil means FormatTable. It runs per command, so it can read
	// state a PersistentPreRunE loaded or force a format under a capture.
	Default func(cmd *cobra.Command) output.OutputFormat
	// Usage overrides the flag's usage text. Nil builds the default from the
	// command's formats.
	Usage func(formats []output.OutputFormat) string
	// Options returns the formatter options for a command (palette, color
	// mode, chart sizing). Nil means zero Options.
	Options func(cmd *cobra.Command) output.Options
	// Errorf builds the error returned for a --output value the command does
	// not support. Nil builds a plain error. allowed is the command's set.
	Errorf func(cmd *cobra.Command, value string, allowed []output.OutputFormat) error
	// ExcludeForm excludes the flag from a generated session form. Nil means
	// true. With Persistent it marks cmd itself; a session that builds forms
	// for subcommands must exclude the inherited flag in its own code.
	ExcludeForm *bool
	// DefaultFormat is the static default when neither --output nor Default
	// supplies one. Nil-equivalent (the empty format) means FormatTable. It is
	// the flag's DefValue, so --help shows it.
	DefaultFormat output.OutputFormat
	// Formats is the base set the flag offers, before AddFlag's extras. Nil
	// means BaseFormats. Set it to offer a narrower set (e.g. text|json).
	Formats []output.OutputFormat
	// Persistent registers the flag on cmd's persistent flags, so every
	// subcommand inherits it, and validates from cmd's PersistentPreRunE
	// (after any existing one, which may load the config Default reads).
	Persistent bool
}

// Printer owns one --output configuration and resolves a command's Formatter.
// It keeps no per-command mutable state, so one Printer can be shared by every
// command in a binary.
type Printer struct{ cfg OutputConfig }

// formatterKey is the context key WithFormatter and FormatterFromContext share.
type formatterKey struct{}

const (
	// OutputFlag is the shared output-format flag name.
	OutputFlag = "output"
	// outputShort is the flag's shorthand.
	outputShort = "o"
)

// BaseFormats are the formats every --output flag accepts unless OutputConfig
// .Formats overrides them. A command adds output.FormatCSV and/or
// output.FormatChart through AddFlag.
var BaseFormats = []output.OutputFormat{output.FormatTable, output.FormatJSON, output.FormatYAML}

// NewPrinter returns a Printer for cfg.
func NewPrinter(cfg OutputConfig) *Printer { return &Printer{cfg: cfg} }

// AddFlag registers --output/-o on cmd. extra lists the formats this command
// supports on top of the configured base set. A value outside that set — except
// the legacy "text" spelling of table — is rejected before the command runs.
func (p *Printer) AddFlag(cmd *cobra.Command, extra ...output.OutputFormat) {
	formats := append(slices.Clone(p.baseFormats()), extra...)
	usage := "output format: " + strings.Join(output.Names(formats), "|")
	if p.cfg.Usage != nil {
		usage = p.cfg.Usage(formats)
	}

	flags := cmd.Flags()
	if p.cfg.Persistent {
		flags = cmd.PersistentFlags()
	}
	flags.StringP(OutputFlag, outputShort, string(p.defFormat()), usage)
	if p.excludeForm() {
		termkit.ExcludeFormFlags(cmd, OutputFlag)
	}
	_ = cmd.RegisterFlagCompletionFunc(
		OutputFlag,
		func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return completionNames(formats), cobra.ShellCompDirectiveNoFileComp
		},
	)

	// Validate after any existing PreRunE/PersistentPreRunE: when the flag is
	// persistent, that hook may load the config Default reads.
	validate := func(prev func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			if prev != nil {
				if err := prev(cmd, args); err != nil {
					return err
				}
			}

			return p.check(cmd, formats)
		}
	}
	if p.cfg.Persistent {
		cmd.PersistentPreRunE = validate(cmd.PersistentPreRunE)
	} else {
		cmd.PreRunE = validate(cmd.PreRunE)
	}
}

// Format returns the format selected for cmd: the flag when given, else the
// configured Default, else FormatTable.
func (p *Printer) Format(cmd *cobra.Command) output.OutputFormat {
	flag := cmd.Flags().Lookup(OutputFlag)
	if flag == nil {
		return p.defaultFormat(cmd)
	}
	if !flag.Changed {
		return p.defaultFormat(cmd)
	}
	if raw := flag.Value.String(); raw != "" {
		if format, err := output.Parse(raw); err == nil {
			return format
		}
	}

	return p.defaultFormat(cmd)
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

// baseFormats returns the configured base set, or BaseFormats.
func (p *Printer) baseFormats() []output.OutputFormat {
	if len(p.cfg.Formats) > 0 {
		return p.cfg.Formats
	}

	return BaseFormats
}

// defFormat returns the flag's static default.
func (p *Printer) defFormat() output.OutputFormat {
	if p.cfg.DefaultFormat != "" {
		return p.cfg.DefaultFormat
	}

	return output.FormatTable
}

// defaultFormat returns the format to use when --output is absent: the dynamic
// Default, else the static DefaultFormat, else FormatTable.
func (p *Printer) defaultFormat(cmd *cobra.Command) output.OutputFormat {
	if p.cfg.Default != nil {
		if format := p.cfg.Default(cmd); format != "" {
			return format
		}
	}

	return p.defFormat()
}

// completionNames returns the suggested --output values, in order, without
// repeating a format that is already in formats.
func completionNames(formats []output.OutputFormat) []string {
	seen := make(map[output.OutputFormat]bool, len(formats)+1)
	names := make([]string, 0, len(formats)+1)
	for _, f := range append(slices.Clone(formats), output.FormatText) {
		if seen[f] {
			continue
		}
		seen[f] = true
		names = append(names, f.String())
	}

	return names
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
	flag := cmd.Flags().Lookup(OutputFlag)
	if flag == nil {
		return nil
	}
	if !flag.Changed && p.cfg.Default != nil {
		format := p.defaultFormat(cmd)
		if slices.Contains(formats, format) {
			return nil
		}

		return p.errorf(cmd, format.String(), formats)
	}
	raw := flag.Value.String()
	if raw == "" {
		return nil
	}
	if format := output.OutputFormat(raw); format == output.FormatText || slices.Contains(formats, format) {
		return nil
	}

	return p.errorf(cmd, raw, formats)
}

// errorf builds the "unsupported format" error, via the configured Errorf.
func (p *Printer) errorf(cmd *cobra.Command, raw string, formats []output.OutputFormat) error {
	if p.cfg.Errorf != nil {
		return p.cfg.Errorf(cmd, raw, formats)
	}

	return fmt.Errorf(
		"unknown --output format %q for %q (want %s)",
		raw, cmd.CommandPath(), strings.Join(output.Names(formats), "|"),
	)
}
