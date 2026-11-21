package huh

import (
	"strconv"

	"go.ralva.dev/lib/term/datepicker"
	"go.ralva.dev/lib/term/form"
)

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
				words = []string{f.opts.Redacted}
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
	if field.Kind == form.KindNote {
		return argv
	}
	if field.Kind == form.KindBool {
		if value := *f.bools[field.Name]; value != field.DefaultBool() {
			return append(argv, "--"+field.Name+"="+strconv.FormatBool(value))
		}

		return argv
	}

	if field.Kind == form.KindMultiSelect {
		return field.AppendSelected(argv, *f.multis[field.Name])
	}

	value := *f.texts[field.Name]
	if value == "" || value == field.DefaultValue() {
		return argv
	}
	if field.Kind == form.KindDate {
		if t, err := datepicker.ParseAny(value, f.now); err == nil {
			value = t.Format(datepicker.Layout)
		}
	}
	if redact && field.Kind == form.KindSecret {
		value = f.opts.Redacted
	}

	return append(argv, "--"+field.Name+"="+value)
}
