package huh

import (
	"errors"
	"fmt"
	"time"

	"github.com/charmbracelet/huh"

	"go.ralva.dev/lib/term/datepicker"
	"go.ralva.dev/lib/term/form"
)

// buildGroups turns the fields into huh groups: consecutive fields that share a
// Step become one group (titled with the step), and a field with a Hidden func
// gets its own group so it can be shown or hidden independently. Options.
// HideStep, when set, hides a whole step's group.
func (f *Form) buildGroups() []*huh.Group {
	var groups []*huh.Group
	var pending []huh.Field
	step := ""

	flush := func() {
		if len(pending) == 0 {
			return
		}
		group := huh.NewGroup(pending...)
		if step != "" {
			group = group.Title(step)
		}
		if hide := f.hideStep(step); hide != nil {
			group = group.WithHideFunc(hide)
		}
		groups = append(groups, group)
		pending = nil
	}

	for _, field := range f.fields {
		huhField := f.build(field)
		if field.Hidden != nil {
			flush()
			group := huh.NewGroup(huhField).WithHideFunc(field.Hidden)
			if field.Step != "" {
				group = group.Title(field.Step)
			}
			groups = append(groups, group)
			step = ""

			continue
		}
		if field.Step != step {
			flush()
			step = field.Step
		}
		pending = append(pending, huhField)
	}
	flush()

	if len(groups) == 0 {
		return []*huh.Group{huh.NewGroup()}
	}

	return groups
}

// hideStep is Options.HideStep as a WithHideFunc, or nil when unset.
func (f *Form) hideStep(step string) func() bool {
	if f.opts.HideStep == nil {
		return nil
	}

	return func() bool { return f.opts.HideStep(step) }
}

// build turns one term field into the huh widget for its kind.
//
//nolint:ireturn // huh.Field is the SDK's widget interface
func (f *Form) build(field *form.Field) huh.Field {
	switch field.Kind {
	case form.KindBool:
		return f.buildBool(field)
	case form.KindEnum:
		return f.buildEnum(field)
	case form.KindMultiSelect:
		return f.buildMultiSelect(field)
	case form.KindSecret:
		return f.buildSecret(field)
	case form.KindFile:
		return f.buildFile(field)
	case form.KindTextArea:
		return f.buildTextArea(field)
	case form.KindNote:
		// A note carries no value, so it is not registered under f.texts and
		// never reaches Argv or Values.
		return huh.NewNote().
			Title(field.Label).
			Description(field.Help)
	default:
		return f.buildText(field)
	}
}

func (f *Form) buildBool(field *form.Field) *huh.Confirm {
	value := f.boolSeed(field)
	f.bools[field.Name] = &value

	// The toggle's alignment is an option rather than fixed: huh centers it within
	// the question's width, so bool fields of differing question lengths
	// land on different columns. See termformat.SelectAlign.
	return huh.NewConfirm().
		Title(field.Label).
		Description(field.Help).
		Value(&value).
		WithButtonAlignment(f.opts.SelectAlign.Position())
}

func (f *Form) buildEnum(field *form.Field) *huh.Select[string] {
	value := f.textSeed(field)
	f.texts[field.Name] = &value
	options := make([]huh.Option[string], 0, len(field.Options)+1)
	if value == "" && !field.Required {
		// An optional enum with no default must be able to stay unset,
		// otherwise huh binds the first option and it is emitted.
		options = append(options, huh.NewOption(f.opts.NoneLabel, ""))
	}
	for _, option := range field.Options {
		options = append(options, huh.NewOption(option, option))
	}

	return huh.NewSelect[string]().
		Title(f.title(field)).
		Description(field.Help).
		Options(options...).
		Filtering(len(options) > f.opts.FilterThreshold).
		Value(&value)
}

func (f *Form) buildMultiSelect(field *form.Field) *huh.MultiSelect[string] {
	value := f.multiSeed(field)
	f.multis[field.Name] = &value

	return huh.NewMultiSelect[string]().
		Title(f.title(field)).
		Description(field.Help).
		Options(huh.NewOptions(field.Options...)...).
		Filterable(len(field.Options) > f.opts.FilterThreshold).
		Value(&value).
		Validate(field.ValidateSelected)
}

func (f *Form) buildSecret(field *form.Field) *huh.Input {
	value := f.textSeed(field)
	f.texts[field.Name] = &value

	return huh.NewInput().
		Title(f.title(field)).
		Description(field.Help).
		EchoMode(huh.EchoModePassword).
		Value(&value).
		Validate(f.validator(field))
}

func (f *Form) buildFile(field *form.Field) *huh.FilePicker {
	value := f.textSeed(field)
	f.texts[field.Name] = &value

	return huh.NewFilePicker().
		Title(f.title(field)).
		Description(field.Help).
		FileAllowed(true).
		DirAllowed(true).
		Value(&value).
		Validate(f.validator(field))
}

func (f *Form) buildTextArea(field *form.Field) *huh.Text {
	value := f.textSeed(field)
	f.texts[field.Name] = &value

	return huh.NewText().
		Title(f.title(field)).
		Description(field.Help).
		Lines(f.opts.TextLines).
		Value(&value).
		Validate(f.validator(field))
}

func (f *Form) buildText(field *form.Field) *huh.Input {
	value := f.textSeed(field)
	f.texts[field.Name] = &value

	return withSuggestions(huh.NewInput().
		Title(f.title(field)).
		Description(f.description(field)).
		Value(&value).
		Validate(f.validator(field)), field, &value)
}

// withSuggestions attaches a field's autocomplete values to a text input,
// preferring the dynamic func (re-evaluated as the value changes) over the
// static list.
func withSuggestions(input *huh.Input, field *form.Field, value *string) *huh.Input {
	switch {
	case field.SuggestFunc != nil:
		return input.SuggestionsFunc(field.SuggestFunc, value)
	case len(field.Suggestions) > 0:
		return input.Suggestions(field.Suggestions)
	default:
		return input
	}
}

// boolSeed is a bool field's current value, or its default the first time the
// form is built.
func (f *Form) boolSeed(field *form.Field) bool {
	if value, ok := f.bools[field.Name]; ok {
		return *value
	}

	return field.DefaultBool()
}

// multiSeed is a multi-select field's current selection, or its default the
// first time the form is built.
func (f *Form) multiSeed(field *form.Field) []string {
	if value, ok := f.multis[field.Name]; ok {
		return *value
	}

	return field.DefaultSelected()
}

// textSeed is a text-like field's current value, or its default the first time
// the form is built.
func (f *Form) textSeed(field *form.Field) string {
	if value, ok := f.texts[field.Name]; ok {
		return *value
	}

	return field.DefaultValue()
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
		return field.Help + " " + f.opts.DateHint
	}

	return field.Help
}

// validator checks a field's value by kind, resolving datepicker.
func (f *Form) validator(field *form.Field) func(string) error {
	return func(value string) error {
		if value == "" {
			if field.Required {
				return fmt.Errorf("%s is required", field.Label)
			}

			return nil
		}
		if field.Kind == form.KindDate {
			if _, err := datepicker.ParseAny(value, f.now); err != nil {
				return fmt.Errorf("date: %w", err)
			}

			return nil
		}
		if field.Kind == form.KindDateTime {
			if _, err := time.Parse(form.DateTimeLayout, value); err != nil {
				return errors.New("expected YYYY-MM-DDTHH:MM")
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
