package form

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.ralva.dev/lib/term/datepicker"
)

// DefaultValue is the flag's default text value ("" when the default means
// "unset"). Adapters that render fields elsewhere use it to decide whether a
// value is worth emitting.
func (f *Field) DefaultValue() string { return f.def }

// DefaultBool is a bool field's default.
func (f *Field) DefaultBool() bool { return f.boolDef }

// Value is the field's current text value.
func (f *Field) Value() string {
	return strings.TrimSpace(f.input.Value())
}

// DefaultSelected is a multi-select field's default selection.
func (f *Field) DefaultSelected() []string { return slices.Clone(f.defSelected) }

// Selected is a multi-select field's current selection. The legacy Model
// edits it as comma-separated text.
func (f *Field) Selected() []string { return splitList(f.input.Value()) }

// AppendSelected adds a multi-select's values to argv as a repeated flag,
// unless they are the same set as the default.
func (f *Field) AppendSelected(argv, values []string) []string {
	if sameSet(values, f.defSelected) {
		return argv
	}
	for _, value := range values {
		argv = append(argv, "--"+f.Name+"="+value)
	}

	return argv
}

// sameSet reports whether a and b hold the same values, ignoring order.
func sameSet(a, b []string) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))

	return slices.Equal(a, b)
}

// Bool is a bool field's current value.
func (f *Field) Bool() bool {
	return f.boolVal
}

// validate checks one field.
func (f *Field) validate(now time.Time) error {
	if f.Kind == KindBool {
		return nil
	}

	if f.Kind == KindMultiSelect {
		return f.validateSelected(f.Selected())
	}

	value := f.Value()
	if value == "" {
		if f.Required {
			return fmt.Errorf("%s is required", f.Label)
		}

		return nil
	}

	switch f.Kind {
	case KindDate:
		if _, err := datepicker.ParseAny(value, now); err != nil {
			return fmt.Errorf("%s: %w", f.Label, err)
		}
	case KindDateTime:
		if _, err := time.Parse(DateTimeLayout, value); err != nil {
			return fmt.Errorf("%s: expected YYYY-MM-DDTHH:MM", f.Label)
		}
	case KindEnum:
		if !slices.Contains(f.Options, value) {
			return fmt.Errorf("%s: %q is not one of %s", f.Label, value, strings.Join(f.Options, "|"))
		}
	default:
		if err := ValidateScalar(f.Kind, value); err != nil {
			return fmt.Errorf("%s: %w", f.Label, err)
		}
	}

	return nil
}

// validateSelected checks a multi-select's values against its options.
func (f *Field) validateSelected(values []string) error {
	if len(values) == 0 && f.Required {
		return fmt.Errorf("%s is required", f.Label)
	}
	for _, value := range values {
		if !slices.Contains(f.Options, value) {
			return fmt.Errorf("%s: %q is not one of %s", f.Label, value, strings.Join(f.Options, "|"))
		}
	}

	return nil
}

// ValidateSelected checks a multi-select's values against its options, for
// renderers other than Model.
func (f *Field) ValidateSelected(values []string) error { return f.validateSelected(values) }

// ValidateScalar parses value according to kind, returning a label-free error
// when it doesn't fit: KindInt, KindFloat, and KindDuration are parsed, while
// every other kind (text, bool, enum, date) returns nil. Both Field's own
// validation and renderers such as huh call it, so the parsing rules live
// in one place.
func ValidateScalar(kind Kind, value string) error {
	switch kind {
	case KindInt:
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return fmt.Errorf("%q is not a whole number", value)
		}
	case KindFloat:
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("%q is not a number", value)
		}
	case KindDuration:
		if _, err := time.ParseDuration(value); err != nil {
			return fmt.Errorf("%q is not a duration (e.g. 1h30m)", value)
		}
	default:
		return nil
	}

	return nil
}

// appendArgv adds field to argv when it differs from its default.
func (f *Field) appendArgv(argv []string, now time.Time) []string {
	if f.Kind == KindBool {
		if f.boolVal != f.boolDef {
			return append(argv, "--"+f.Name+"="+strconv.FormatBool(f.boolVal))
		}

		return argv
	}

	if f.Kind == KindMultiSelect {
		return f.AppendSelected(argv, f.Selected())
	}

	value := f.Value()
	if value == "" || value == f.def {
		return argv
	}
	if f.Kind == KindDate {
		if t, err := datepicker.ParseAny(value, now); err == nil {
			value = t.Format(datepicker.Layout)
		}
	}

	return append(argv, "--"+f.Name+"="+value)
}
