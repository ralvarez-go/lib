// Package huh renders term form fields with charmbracelet/huh instead of
// the hand-rolled form.Model. It keeps term's flag→kind inference and date
// grammar, and hands rendering to huh (groups, selects, confirms, validation,
// theming).
//
// It is a subpackage so huh's dependency tree is only pulled in by CLIs that
// choose this renderer.
package huh

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/datepicker"
	"go.ralva.dev/lib/term/form"
	termformat "go.ralva.dev/lib/term/format"
)

// Form is a huh form built from term fields, plus the values and the
// resolution back to argv.
type Form struct {
	now    time.Time
	Form   *huh.Form
	texts  map[string]*string
	bools  map[string]*bool
	multis map[string]*[]string
	errs   map[string]error
	fields []*form.Field
	opts   Options
}

// Options tunes a form. Its zero value is the package default: every field left
// empty falls back to the default noted on it.
type Options struct {
	// Keys rebinds the form's navigation keys (default term.DefaultKeyMap).
	Keys *term.KeyMap
	// Theme replaces the huh theme derived from Colors.
	Theme *huh.Theme
	// HideStep, when set and true for a step's title, hides that step's group
	// so irrelevant fields drop out as other values change.
	HideStep func(step string) bool
	// Colors is the term theme the form is drawn in (default TokyoNight).
	Colors termformat.Theme
	// NoneLabel is the "leave unset" choice of an optional enum ("(none)").
	NoneLabel string
	// Redacted replaces a secret's value where argv is displayed ("***").
	Redacted string
	// DateHint follows a date field's help text ("(e.g. -1m, 2026-09-01)").
	DateHint string
	// FilterThreshold is how many options an enum needs before its select
	// becomes type-to-filter (8).
	FilterThreshold int
	// TextLines is how many lines a text-area field renders (5).
	TextLines int
	// SelectAlign is where a boolean field's Yes/No toggle sits relative to its
	// question (default termformat.SelectAlignLeft).
	SelectAlign termformat.SelectAlign
}

const (
	defaultFilterThreshold = 8
	defaultNoneLabel       = "(none)"
	defaultRedacted        = "***"
	defaultDateHint        = "(e.g. -1m, 2026-09-01)"
	defaultTextLines       = 5

	// multiSeparator joins a multi-select's values in Values and splits them
	// again in SetValue; the unit separator can't appear in an option.
	multiSeparator = "\x1f"
)

// withDefaults fills o's unset fields.
func (o Options) withDefaults() Options {
	if o.FilterThreshold <= 0 {
		o.FilterThreshold = defaultFilterThreshold
	}
	if o.NoneLabel == "" {
		o.NoneLabel = defaultNoneLabel
	}
	if o.Redacted == "" {
		o.Redacted = defaultRedacted
	}
	if o.DateHint == "" {
		o.DateHint = defaultDateHint
	}
	if o.TextLines <= 0 {
		o.TextLines = defaultTextLines
	}
	if o.Theme == nil {
		o.Theme = Theme(o.Colors)
	}

	return o
}

// New builds a huh form for fields with default options, resolving relative
// dates against now.
func New(fields []*form.Field, now time.Time) *Form { return NewWith(fields, now, Options{}) }

// NewWith is New with explicit options.
func NewWith(fields []*form.Field, now time.Time, opts Options) *Form {
	f := &Form{
		opts:   opts.withDefaults(),
		fields: fields,
		texts:  make(map[string]*string, len(fields)),
		bools:  make(map[string]*bool, len(fields)),
		multis: make(map[string]*[]string),
		errs:   make(map[string]error),
		now:    now,
	}
	f.rebuild()
	return f
}

// rebuild constructs the huh form over the field values entered so far, so a
// Reset keeps what the user typed. The widgets are rebuilt rather than reused
// because a huh form that has completed cannot be returned to editing.
func (f *Form) rebuild() {
	f.Form = huh.NewForm(f.buildGroups()...).WithTheme(f.opts.Theme)
	if f.opts.Keys != nil {
		f.Form = f.Form.WithKeyMap(KeyMap(*f.opts.Keys))
	}
}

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

// SetError records a server-side validation error against the field named name
// (a form.Field.Name), so View shows it when the form is next rendered. A nil
// err is ignored; an unknown name is kept but never rendered.
func (f *Form) SetError(name string, err error) {
	if err == nil {
		return
	}
	if f.errs == nil {
		f.errs = make(map[string]error)
	}
	f.errs[name] = err
}

// ClearErrors drops every recorded server error. The session calls it before a
// fresh run so a previous failure's errors don't linger.
func (f *Form) ClearErrors() { clear(f.errs) }

// Reset rebuilds the form from the values entered so far, so it can be shown
// and edited again after a completed run. Recorded server errors are kept.
func (f *Form) Reset() { f.rebuild() }

// View renders the huh form followed by any recorded server errors, labeled
// with their field so the cause of a failed run is on the screen that produced
// it.
func (f *Form) View() string {
	view := f.Form.View()
	if len(f.errs) == 0 {
		return view
	}

	var b strings.Builder
	b.WriteString(view)
	for _, field := range f.fields {
		if err, ok := f.errs[field.Name]; ok {
			b.WriteString("\n" + f.opts.Colors.OrDefault().ErrorStyle().Render("✗ "+field.Label+": "+err.Error()))
		}
	}

	return b.String()
}

// build turns one term field into the huh widget for its kind.
//
//nolint:ireturn // huh.Field is the SDK's widget interface
func (f *Form) build(field *form.Field) huh.Field {
	switch field.Kind {
	case form.KindBool:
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
	case form.KindEnum:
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
	case form.KindMultiSelect:
		value := f.multiSeed(field)
		f.multis[field.Name] = &value

		return huh.NewMultiSelect[string]().
			Title(f.title(field)).
			Description(field.Help).
			Options(huh.NewOptions(field.Options...)...).
			Filterable(len(field.Options) > f.opts.FilterThreshold).
			Value(&value).
			Validate(field.ValidateSelected)
	case form.KindSecret:
		value := f.textSeed(field)
		f.texts[field.Name] = &value

		return huh.NewInput().
			Title(f.title(field)).
			Description(field.Help).
			EchoMode(huh.EchoModePassword).
			Value(&value).
			Validate(f.validator(field))
	case form.KindFile:
		value := f.textSeed(field)
		f.texts[field.Name] = &value

		return huh.NewFilePicker().
			Title(f.title(field)).
			Description(field.Help).
			FileAllowed(true).
			DirAllowed(true).
			Value(&value).
			Validate(f.validator(field))
	case form.KindTextArea:
		value := f.textSeed(field)
		f.texts[field.Name] = &value

		return huh.NewText().
			Title(f.title(field)).
			Description(field.Help).
			Lines(f.opts.TextLines).
			Value(&value).
			Validate(f.validator(field))
	case form.KindNote:
		// A note carries no value, so it is not registered under f.texts and
		// never reaches Argv or Values.
		return huh.NewNote().
			Title(field.Label).
			Description(field.Help)
	default:
		value := f.textSeed(field)
		f.texts[field.Name] = &value

		return withSuggestions(huh.NewInput().
			Title(f.title(field)).
			Description(f.description(field)).
			Value(&value).
			Validate(f.validator(field)), field, &value)
	}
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

// SetValue presets a text-like field's value (a no-op for unknown names), for
// consumers that prefill a form from saved state.
func (f *Form) SetValue(name, value string) {
	if target, ok := f.multis[name]; ok {
		*target = nil
		if value != "" {
			*target = strings.Split(value, multiSeparator)
		}

		return
	}
	if target, ok := f.texts[name]; ok {
		*target = value
	}
}

// Values returns each text-like field's current value by name (a multi-select's
// values joined with a unit separator, which SetValue splits again), omitting
// secret fields so a caller can persist the result without leaking credentials. Bool
// fields are omitted too (their default is the seed on the next build).
func (f *Form) Values() map[string]string {
	out := make(map[string]string, len(f.texts)+len(f.multis))
	for _, field := range f.fields {
		if values, ok := f.multis[field.Name]; ok {
			out[field.Name] = strings.Join(*values, multiSeparator)

			continue
		}
		if field.Kind == form.KindBool || field.Kind == form.KindSecret {
			continue
		}
		if value, ok := f.texts[field.Name]; ok {
			out[field.Name] = *value
		}
	}

	return out
}

// Completed reports whether the form was submitted.
func (f *Form) Completed() bool { return f.Form.State == huh.StateCompleted }

// Aborted reports whether the form was abandoned.
func (f *Form) Aborted() bool { return f.Form.State == huh.StateAborted }
