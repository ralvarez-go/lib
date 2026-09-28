// Package huhform renders termkit form fields with charmbracelet/huh instead of
// the hand-rolled form.Model. It keeps termkit's flag→kind inference and date
// grammar, and hands rendering to huh (groups, selects, confirms, validation,
// theming).
//
// It is a subpackage so huh's dependency tree is only pulled in by CLIs that
// choose this renderer.
package huhform

import (
	"fmt"
	"strconv"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/ralvarezdev/termkit/dates"
	"github.com/ralvarezdev/termkit/form"
)

// Form is a huh form built from termkit fields, plus the values and the
// resolution back to argv.
type Form struct {
	now    time.Time
	Form   *huh.Form
	texts  map[string]*string
	bools  map[string]*bool
	fields []*form.Field
}

const (
	// filterThreshold is how many options an enum needs before its select
	// becomes type-to-filter.
	filterThreshold = 8

	// noneLabel is the "leave unset" choice of an optional enum.
	noneLabel = "(none)"

	// redacted replaces a secret's value wherever argv is displayed.
	redacted = "***"
)

// New builds a huh form for fields, resolving relative dates against now.
func New(fields []*form.Field, now time.Time) *Form {
	f := &Form{
		fields: fields,
		texts:  make(map[string]*string, len(fields)),
		bools:  make(map[string]*bool, len(fields)),
		now:    now,
	}

	huhFields := make([]huh.Field, 0, len(fields))
	for _, field := range fields {
		huhFields = append(huhFields, f.build(field))
	}
	f.Form = huh.NewForm(huh.NewGroup(huhFields...)).WithTheme(Theme())

	return f
}

// build turns one termkit field into the huh widget for its kind.
//
//nolint:ireturn // huh.Field is the SDK's widget interface
func (f *Form) build(field *form.Field) huh.Field {
	switch field.Kind {
	case form.KindBool:
		value := field.DefaultBool()
		f.bools[field.Name] = &value

		return huh.NewConfirm().
			Title(field.Label).
			Description(field.Help).
			Value(&value)
	case form.KindEnum:
		value := field.DefaultValue()
		f.texts[field.Name] = &value
		options := make([]huh.Option[string], 0, len(field.Options)+1)
		if value == "" && !field.Required {
			// An optional enum with no default must be able to stay unset,
			// otherwise huh binds the first option and it is emitted.
			options = append(options, huh.NewOption(noneLabel, ""))
		}
		for _, option := range field.Options {
			options = append(options, huh.NewOption(option, option))
		}

		return huh.NewSelect[string]().
			Title(f.title(field)).
			Description(field.Help).
			Options(options...).
			Filtering(len(options) > filterThreshold).
			Value(&value)
	case form.KindSecret:
		value := field.DefaultValue()
		f.texts[field.Name] = &value

		return huh.NewInput().
			Title(f.title(field)).
			Description(field.Help).
			EchoMode(huh.EchoModePassword).
			Value(&value).
			Validate(f.validator(field))
	default:
		value := field.DefaultValue()
		f.texts[field.Name] = &value

		return huh.NewInput().
			Title(f.title(field)).
			Description(f.description(field)).
			Value(&value).
			Validate(f.validator(field))
	}
}

// title is a field's label, marked when required (huh has no required flag).
func (f *Form) title(field *form.Field) string {
	if field.Required {
		return field.Label + " *"
	}

	return field.Label
}

// description adds the date hint to a date field's usage.
func (f *Form) description(field *form.Field) string {
	if field.Kind == form.KindDate {
		return field.Help + " (e.g. -1m, 2026-09-01)"
	}

	return field.Help
}

// validator checks a field's value by kind, resolving dates.
func (f *Form) validator(field *form.Field) func(string) error {
	return func(value string) error {
		if value == "" {
			if field.Required {
				return fmt.Errorf("%s is required", field.Label)
			}

			return nil
		}
		if field.Kind == form.KindDate {
			if _, err := dates.ParseAny(value, f.now); err != nil {
				return fmt.Errorf("date: %w", err)
			}

			return nil
		}

		return validateScalar(field, value)
	}
}

// validateScalar checks a numeric or duration field's value via form's shared
// scalar validation, prefixing the field label.
func validateScalar(field *form.Field, value string) error {
	if err := form.ValidateScalar(field.Kind, value); err != nil {
		return fmt.Errorf("%s: %w", field.Label, err)
	}

	return nil
}

// Argv resolves the form to an argument list below prefix, emitting only fields
// whose value differs from the default and normalizing dates to YYYY-MM-DD.
func (f *Form) Argv(prefix []string) []string { return f.argv(prefix, false) }

// DisplayArgv is Argv with secret values masked, safe to show on screen.
func (f *Form) DisplayArgv(prefix []string) []string { return f.argv(prefix, true) }

func (f *Form) argv(prefix []string, redact bool) []string {
	argv := append([]string{}, prefix...)
	var positional []string
	for _, field := range f.fields {
		if field.Positional {
			words := field.PositionalValues(*f.texts[field.Name])
			if redact && field.Kind == form.KindSecret && len(words) > 0 {
				words = []string{redacted}
			}
			positional = append(positional, words...)

			continue
		}
		argv = f.appendField(argv, field, redact)
	}

	return form.AppendPositionals(argv, positional)
}

// appendField adds one field to argv when it differs from its default.
func (f *Form) appendField(argv []string, field *form.Field, redact bool) []string {
	if field.Kind == form.KindBool {
		if value := *f.bools[field.Name]; value != field.DefaultBool() {
			return append(argv, "--"+field.Name+"="+strconv.FormatBool(value))
		}

		return argv
	}

	value := *f.texts[field.Name]
	if value == "" || value == field.DefaultValue() {
		return argv
	}
	if field.Kind == form.KindDate {
		if t, err := dates.ParseAny(value, f.now); err == nil {
			value = t.Format(dates.Layout)
		}
	}
	if redact && field.Kind == form.KindSecret {
		value = redacted
	}

	return append(argv, "--"+field.Name+"="+value)
}

// SetValue presets a text-like field's value (a no-op for unknown names), for
// consumers that prefill a form from saved state.
func (f *Form) SetValue(name, value string) {
	if target, ok := f.texts[name]; ok {
		*target = value
	}
}

// Completed reports whether the form was submitted.
func (f *Form) Completed() bool { return f.Form.State == huh.StateCompleted }

// Aborted reports whether the form was abandoned.
func (f *Form) Aborted() bool { return f.Form.State == huh.StateAborted }
