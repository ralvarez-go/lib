// Package form builds an interactive parameter form for a cobra command: it
// infers a field kind for each flag (bool toggle, enum select, date, numeric,
// or text), renders the right widget for it, validates input, and resolves the
// form back to an argv.
//
// It exists so CLIs that share term don't each grow their own flag-to-field
// code — devtrack, rsk, and the finance CLI all had near-identical forms that
// treated every flag as free text.
package form

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/datepicker"
	termformat "go.ralva.dev/lib/term/format"
)

type (
	// Kind is what a field is, so the form renders and validates it properly
	// instead of treating everything as text.
	Kind int

	// Field is one prompt: the flag it resolves to, how it's shown, and its
	// current value.
	Field struct {
		// SuggestFunc, when set, returns autocomplete values for the field;
		// the renderer re-evaluates it, so it can be API-backed.
		SuggestFunc func() []string
		// Hidden, when set, lets the field be shown or hidden on its own as
		// other values change.
		Hidden func() bool
		Label  string
		Help   string
		def    string
		Name   string
		// Step is the wizard step the field belongs to; the renderer shows
		// each step as its own group, and consecutive fields share one.
		Step    string
		Options []string
		// Suggestions are static autocomplete values for a text field.
		Suggestions []string
		// defSelected is a multi-select's default selection.
		defSelected []string
		input       textinput.Model
		Kind        Kind
		// Positional marks a field that resolves to a positional argument, not
		// a flag; Variadic lets it take several whitespace-separated values.
		Positional bool
		Variadic   bool
		Required   bool
		boolDef    bool
		boolVal    bool
	}

	// Options extends how flags are inferred into fields. Its zero value is the
	// package default; the lists add to the built-in hints, they don't replace
	// them.
	Options struct {
		// Suggest, when set, returns the autocomplete values for a flag name,
		// assigned to each field's Suggestions.
		Suggest func(flag string) []string
		// Steps maps a flag name to its wizard step, assigned to each field's
		// Step.
		Steps map[string]string
		// SecretNames are extra name fragments that mark a string flag as a
		// secret (matched case-insensitively, as substrings): "pin", "otp".
		SecretNames []string
		// DateNames are extra flag names (lowercase, exact) that hold a date.
		DateNames []string
		// DateTimeNames are extra flag names (lowercase, exact) that hold a
		// date and time in DateTimeLayout.
		DateTimeNames []string
		// FileNames are extra flag names (lowercase, exact) that hold a path.
		FileNames []string
		// TextAreaNames are extra flag names (lowercase, exact) that hold
		// multi-line text.
		TextAreaNames []string
		// MultiNames are extra flag names (lowercase, exact) that hold several
		// values picked from a fixed set. It is opt-in: a slice flag becomes a
		// multi-select only when its name is listed and its usage names the
		// choices ("a|b|c").
		MultiNames []string
	}

	// Model is the bubbletea form: nav, typed widgets, validation, and argv.
	Model struct {
		theme     termformat.Theme
		keys      term.KeyMap
		now       time.Time
		title     string
		subtitle  string
		err       string
		fields    []*Field
		index     int
		width     int
		height    int
		confirm   bool
		submitted bool
		canceled  bool
	}
)

const (
	// KindText is free text.
	KindText Kind = iota

	// KindBool is a boolean toggle.
	KindBool

	// KindEnum is a fixed set of options.
	KindEnum

	// KindDate is a date input.
	KindDate

	// KindInt is an integer.
	KindInt

	// KindFloat is a decimal number.
	KindFloat

	// KindDuration is a Go duration string ("1h30m").
	KindDuration

	// KindSecret is free text that is masked while typed and redacted when the
	// command line is displayed (tokens, passwords).
	KindSecret

	// KindFile is a filesystem path, rendered with a file picker.
	KindFile

	// KindTextArea is free text over several lines.
	KindTextArea

	// KindNote is a read-only notice, not a value: it renders a block of text
	// and contributes nothing to argv.
	KindNote

	// KindDateTime is a date and time in the DateTimeLayout ("2006-01-02T15:04").
	KindDateTime

	// KindMultiSelect is several values picked from a fixed set (Options); it
	// resolves to a repeated flag, --name=a --name=b.
	KindMultiSelect
)

const (
	formCharLimit     = 256
	defaultInputWidth = 40
	minInputWidth     = 20
	widthMargin       = 8
	formHintWidth     = 48

	// DateTimeLayout is the date-and-time text a KindDateTime field expects.
	DateTimeLayout = "2006-01-02T15:04"
)

var (
	// enumPattern finds an "a|b|c" option list inside a flag's usage string —
	// the convention these CLIs already use ("granularity: daily|weekly|monthly").
	enumPattern = regexp.MustCompile(`\b([A-Za-z0-9_.:-]+(?:\|[A-Za-z0-9_.:-]+)+)\b`)

	// secretNameParts are name fragments that mark a string flag as a secret.
	secretNameParts = []string{"token", "password", "passwd", "passphrase", "secret", "api-key", "apikey"}

	// argsNonArgs are Use-string tokens that name cobra machinery, not arguments.
	argsNonArgs = map[string]bool{"flags": true, "options": true, "command": true}

	// textAreaFlagNames are flag names that hold multi-line text on their own.
	textAreaFlagNames = map[string]bool{
		"notes": true, "note": true, "body": true, "message": true,
		"comment": true, "description": true,
	}

	// fileFlagNames are flag names that name a filesystem path on their own.
	fileFlagNames = map[string]bool{
		"file": true, "path": true, "dir": true, "directory": true,
		"src": true, "source": true, "dest": true, "destination": true,
	}

	// dateFlagNames are flag names whose value is a date even without a format
	// hint in the usage.
	dateFlagNames = map[string]bool{
		"from": true, "to": true, "date": true, "start": true, "end": true,
		"since": true, "until": true, "after": true, "before": true, "week": true,
	}
)

// String returns the kind's name, for debugging and error output.
func (k Kind) String() string {
	switch k {
	case KindText:
		return "text"
	case KindBool:
		return "bool"
	case KindEnum:
		return "enum"
	case KindDate:
		return "date"
	case KindInt:
		return "int"
	case KindFloat:
		return "float"
	case KindDuration:
		return "duration"
	case KindSecret:
		return "secret"
	case KindFile:
		return "file"
	case KindTextArea:
		return "textarea"
	case KindNote:
		return "note"
	case KindMultiSelect:
		return "multiselect"
	case KindDateTime:
		return "datetime"
	default:
		return "kind(" + strconv.Itoa(int(k)) + ")"
	}
}

// New builds a form over fields, resolving relative dates against now.
func New(title, subtitle string, fields []*Field) *Model {
	return NewAt(title, subtitle, fields, time.Now())
}

// NewAt is New with an explicit "now", so date resolution is deterministic in
// tests.
func NewAt(title, subtitle string, fields []*Field, now time.Time) *Model {
	m := &Model{
		title:    title,
		subtitle: subtitle,
		fields:   fields,
		now:      now,
		keys:     term.DefaultKeyMap(),
		theme:    termformat.TokyoNight,
	}
	m.focus()

	return m
}

// WithSecretNames returns o with names added to the secret name fragments.
func (o Options) WithSecretNames(names ...string) Options {
	o.SecretNames = append(o.SecretNames, names...)

	return o
}

// WithDateNames returns o with names added to the date flag names.
func (o Options) WithDateNames(names ...string) Options {
	o.DateNames = append(o.DateNames, names...)

	return o
}

// WithDateTimeNames returns o with names added to the date-and-time flag names.
func (o Options) WithDateTimeNames(names ...string) Options {
	o.DateTimeNames = append(o.DateTimeNames, names...)

	return o
}

// WithFileNames returns o with names added to the file flag names.
func (o Options) WithFileNames(names ...string) Options {
	o.FileNames = append(o.FileNames, names...)

	return o
}

// WithTextAreaNames returns o with names added to the multi-line flag names.
func (o Options) WithTextAreaNames(names ...string) Options {
	o.TextAreaNames = append(o.TextAreaNames, names...)

	return o
}

// WithMultiNames returns o with names added to the multi-select flag names.
func (o Options) WithMultiNames(names ...string) Options {
	o.MultiNames = append(o.MultiNames, names...)

	return o
}

// FieldsFromCommand builds a form field for each of cmd's own flags, inferring
// the kind from the flag's type, name, and usage.
func FieldsFromCommand(cmd *cobra.Command) []*Field { return Options{}.FieldsFromCommand(cmd) }

// FieldsFromCommand is the package function with o's extra name hints.
func (o Options) FieldsFromCommand(cmd *cobra.Command) []*Field {
	var fields []*Field
	cmd.NonInheritedFlags().VisitAll(func(flag *pflag.Flag) {
		if flag.Name == "help" || flag.Hidden || flag.Deprecated != "" || term.FormExcluded(cmd, flag.Name) {
			return
		}
		fields = append(fields, o.FromFlag(flag, isRequired(flag)))
	})

	return fields
}

// FieldsFromArgs builds a field for each positional argument named in cmd's Use
// string, following cobra's convention: "<name>" is required, "[name]" is
// optional, and a trailing "..." makes the argument variadic.
func FieldsFromArgs(cmd *cobra.Command) []*Field { return Options{}.FieldsFromArgs(cmd) }

// FieldsFromArgs is the package function with o's extra name hints.
func (o Options) FieldsFromArgs(cmd *cobra.Command) []*Field {
	tokens := strings.Fields(cmd.Use)
	if len(tokens) == 0 {
		return nil
	}

	var fields []*Field
	for _, token := range tokens[1:] {
		required := strings.HasPrefix(token, "<")
		if !required && !strings.HasPrefix(token, "[") {
			continue
		}
		variadic := strings.Contains(token, "...")
		name := strings.TrimSuffix(strings.Trim(token, "<>[]"), "...")
		if name == "" || argsNonArgs[strings.ToLower(name)] {
			continue
		}

		field := &Field{
			Name:       "arg:" + name,
			Label:      token,
			Help:       "argument",
			Kind:       KindText,
			Required:   required,
			Positional: true,
			Variadic:   variadic,
		}
		field.newInput("")
		if o.isSecretName(name) {
			field.Kind = KindSecret
			field.input.EchoMode = textinput.EchoPassword
		}
		fields = append(fields, field)
	}

	return fields
}

// PositionalValues expands a positional field's entered text into argv words:
// one word, or several when the field is variadic.
func (f *Field) PositionalValues(value string) []string {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		return nil
	case f.Variadic:
		return strings.Fields(value)
	default:
		return []string{value}
	}
}

// AppendPositionals appends positional argument words to argv, after a "--"
// when any of them starts with "-" so cobra doesn't parse it as a flag.
func AppendPositionals(argv, words []string) []string {
	for _, word := range words {
		if strings.HasPrefix(word, "-") {
			argv = append(argv, "--")

			break
		}
	}

	return append(argv, words...)
}

// FromFlag builds one field from a pflag, inferring its kind.
func FromFlag(flag *pflag.Flag, required bool) *Field { return Options{}.FromFlag(flag, required) }

// FromFlag is the package function with o's extra name hints.
func (o Options) FromFlag(flag *pflag.Flag, required bool) *Field {
	field := &Field{
		Name:     flag.Name,
		Label:    "--" + flag.Name,
		Help:     flag.Usage,
		Kind:     o.kindFor(flag),
		Required: required,
		def:      defaultString(flag),
	}
	if o.Suggest != nil {
		field.Suggestions = o.Suggest(flag.Name)
	}
	field.Step = o.Steps[flag.Name]

	switch field.Kind {
	case KindBool:
		field.boolDef = flag.DefValue == "true"
		field.boolVal = field.boolDef
		field.newInput(field.def)
	case KindEnum:
		field.Options = enumOptions(flag.Usage)
		field.newInput(flag.DefValue)
	case KindMultiSelect:
		field.Options = enumOptions(flag.Usage)
		field.defSelected = splitList(strings.Trim(flag.DefValue, "[]"))
		field.def = ""
		field.newInput(strings.Join(field.defSelected, ","))
	case KindSecret:
		field.newInput(field.def)
		field.input.EchoMode = textinput.EchoPassword
	default:
		field.newInput(field.def)
	}

	return field
}

// kindFor infers the field kind from a flag's declared type, then its name and
// usage.
func (o Options) kindFor(flag *pflag.Flag) Kind {
	switch flagType := flag.Value.Type(); {
	case flagType == "bool":
		return KindBool
	case flagType == "duration":
		return KindDuration
	case strings.HasPrefix(flagType, "int"), strings.HasPrefix(flagType, "uint"):
		return KindInt
	case strings.HasPrefix(flagType, "float"):
		return KindFloat
	}

	if isSliceType(flag.Value.Type()) && o.isMultiName(flag.Name) && len(enumOptions(flag.Usage)) > 0 {
		return KindMultiSelect
	}
	if flag.Value.Type() == "string" && o.isSecretName(flag.Name) {
		return KindSecret
	}
	if len(enumOptions(flag.Usage)) > 0 {
		return KindEnum
	}
	if o.isFileName(flag.Name) {
		return KindFile
	}
	if o.isDateTimeFlag(flag.Name, flag.Usage) {
		return KindDateTime
	}
	if o.isDateFlag(flag.Name, flag.Usage) {
		return KindDate
	}
	if o.isTextAreaName(flag.Name) {
		return KindTextArea
	}

	return KindText
}

// isSliceType reports whether a pflag type holds a list of strings.
func isSliceType(flagType string) bool {
	return flagType == "stringSlice" || flagType == "stringArray"
}

// isMultiName reports whether o lists name as a multi-select flag.
func (o Options) isMultiName(name string) bool {
	return slices.Contains(o.MultiNames, strings.ToLower(name))
}

// splitList splits a comma-separated list, dropping blanks.
func splitList(value string) []string {
	var out []string
	for part := range strings.SplitSeq(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}

	return out
}

// IsSecretName reports whether a flag name looks like a credential.
func IsSecretName(name string) bool { return Options{}.isSecretName(name) }

func (o Options) isSecretName(name string) bool {
	lower := strings.ToLower(name)
	for _, part := range slices.Concat(secretNameParts, o.SecretNames) {
		if strings.Contains(lower, part) {
			return true
		}
	}

	return false
}

// IsTextAreaName reports whether a flag name looks like multi-line text.
func IsTextAreaName(name string) bool { return Options{}.isTextAreaName(name) }

func (o Options) isTextAreaName(name string) bool {
	lower := strings.ToLower(name)

	return textAreaFlagNames[lower] || slices.Contains(o.TextAreaNames, lower)
}

// IsFileName reports whether a flag name looks like a filesystem path.
func IsFileName(name string) bool { return Options{}.isFileName(name) }

func (o Options) isFileName(name string) bool {
	lower := strings.ToLower(name)

	return fileFlagNames[lower] || slices.Contains(o.FileNames, lower)
}

// isDateTimeFlag reports whether a string flag holds a date and time. A usage
// that spells the time layout ("2006-01-02T15:04") wins over a date-ish name
// such as --start, which would otherwise infer KindDate.
func (o Options) isDateTimeFlag(name, usage string) bool {
	if slices.Contains(o.DateTimeNames, strings.ToLower(name)) {
		return true
	}

	return strings.Contains(usage, "15:04")
}

// isDateFlag reports whether a string flag holds a date: its name is date-ish,
// or its usage mentions a date / the YYYY-MM-DD hint.
func (o Options) isDateFlag(name, usage string) bool {
	if dateFlagNames[strings.ToLower(name)] || slices.Contains(o.DateNames, strings.ToLower(name)) {
		return true
	}
	lower := strings.ToLower(usage)

	return strings.Contains(strings.ToUpper(usage), "YYYY-MM-DD") || strings.Contains(lower, "date")
}

// enumOptions extracts an "a|b|c" option list from a usage string, or nil.
func enumOptions(usage string) []string {
	match := enumPattern.FindStringSubmatch(usage)
	if match == nil {
		return nil
	}

	return strings.Split(match[1], "|")
}

// defaultString is the flag's default unless it means "unset" (like --user's 0).
func defaultString(flag *pflag.Flag) string {
	switch flag.DefValue {
	case "", "0", "[]", "0s":
		return ""
	default:
		return flag.DefValue
	}
}

// isRequired reports whether the flag was marked required (cobra stores this in
// the flag's annotations).
func isRequired(flag *pflag.Flag) bool {
	annotations := flag.Annotations[cobra.BashCompOneRequiredFlag]

	return len(annotations) > 0 && annotations[0] == "true"
}

// newInput builds the text input backing a field, seeded with initial (bools
// keep one so focus never hits a zero textinput, even though it isn't shown).
func (f *Field) newInput(initial string) {
	input := textinput.New()
	input.Prompt = "" // the field row supplies its own cursor/label column
	input.CharLimit = formCharLimit
	input.Width = defaultInputWidth
	input.SetValue(initial)
	f.input = input
}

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

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return textinput.Blink
}

// Update implements tea.Model.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		width := max(size.Width-widthMargin, minInputWidth)
		for _, field := range m.fields {
			field.input.Width = width
		}

		return m, nil
	}

	if key, ok := msg.(tea.KeyMsg); ok && m.handleKey(key) {
		return m, nil
	}
	if m.confirm || len(m.fields) == 0 {
		return m, nil
	}

	var cmd tea.Cmd
	m.fields[m.index].input, cmd = m.fields[m.index].input.Update(msg)

	return m, cmd
}

// SetKeys replaces the form's key bindings (the default is
// term.DefaultKeyMap).
func (m *Model) SetKeys(keys term.KeyMap) { m.keys = keys }

// SetTheme replaces the theme the form renders with (default TokyoNight).
func (m *Model) SetTheme(theme termformat.Theme) { m.theme = theme.OrDefault() }

// handleKey processes navigation, toggles, and submission, reporting whether it
// consumed the key.
func (m *Model) handleKey(key tea.KeyMsg) bool {
	pressed := key.String()
	switch {
	case term.Matches(m.keys.Cancel, pressed):
		m.canceled = true

		return true
	case term.Matches(m.keys.NextField, pressed):
		m.focusTo(m.index + 1)

		return true
	case term.Matches(m.keys.PrevField, pressed):
		m.focusTo(m.index - 1)

		return true
	case term.Matches(m.keys.Submit, pressed):
		m.enter()

		return true
	}

	if len(m.fields) == 0 || m.confirm {
		return true
	}
	field := m.fields[m.index]
	toggle := term.Matches(m.keys.Toggle, pressed)
	prev := term.Matches(m.keys.PrevOption, pressed)
	next := term.Matches(m.keys.NextOption, pressed)

	if field.Kind == KindBool && (toggle || prev || next) {
		field.boolVal = !field.boolVal

		return true
	}

	if field.Kind == KindEnum {
		switch {
		case toggle || prev:
			field.input.SetValue(cycle(field.Options, field.Value(), -1))

			return true
		case next:
			field.input.SetValue(cycle(field.Options, field.Value(), 1))

			return true
		}
	}

	// bool/enum fields have no free-text input: swallow everything else.
	return field.Kind == KindBool || field.Kind == KindEnum
}

// cycle moves value one step through options, wrapping.
func cycle(options []string, value string, delta int) string {
	if len(options) == 0 {
		return value
	}

	index := slices.Index(options, value)
	if index < 0 {
		index = 0
	} else {
		index = (index + delta + len(options)) % len(options)
	}

	return options[index]
}

// enter advances, validates on the last field, and submits from the
// confirmation.
func (m *Model) enter() {
	if len(m.fields) == 0 {
		m.submitted = true

		return
	}

	switch {
	case m.confirm:
		m.submitted = true
	case m.index < len(m.fields)-1:
		m.focusTo(m.index + 1)
	default:
		if err := m.Validate(); err != nil {
			m.err = err.Error()

			return
		}
		m.err = ""
		m.confirm = true
	}
}

// focusTo moves focus to index (wrapping) and blurs the rest. It is a no-op
// when there are no fields, so navigation cannot divide by zero.
func (m *Model) focusTo(index int) {
	count := len(m.fields)
	if count == 0 {
		return
	}
	m.index = (index%count + count) % count
	m.confirm = false
	m.focus()
}

func (m *Model) focus() {
	if len(m.fields) == 0 {
		return
	}

	for i, field := range m.fields {
		if i == m.index {
			field.input.Focus()
		} else {
			field.input.Blur()
		}
	}
}

// Validate checks every field, resolving dates and parsing numerics so problems
// surface in the form rather than after it runs.
func (m *Model) Validate() error {
	for _, field := range m.fields {
		if err := field.validate(m.now); err != nil {
			return err
		}
	}

	return nil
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

// Argv resolves the form to an argument list below prefix: only fields whose
// value differs from their default, with dates normalized to YYYY-MM-DD.
func (m *Model) Argv(prefix []string) []string {
	argv := append([]string{}, prefix...)
	var positional []string
	for _, field := range m.fields {
		if field.Positional {
			positional = append(positional, field.PositionalValues(field.Value())...)

			continue
		}
		argv = field.appendArgv(argv, m.now)
	}

	return AppendPositionals(argv, positional)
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

// View implements tea.Model: a title, then one aligned row per field
// (cursor + label, a value widget, and a dim usage hint).
func (m *Model) View() string {
	var b strings.Builder
	b.WriteString(m.theme.TitleStyle().Render(m.title))
	b.WriteByte('\n')

	if m.subtitle != "" {
		b.WriteString(m.theme.MutedStyle().Render(m.subtitle))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')

	width := m.labelWidth()
	for i, field := range m.fields {
		b.WriteString(m.fieldView(i, field, width))
	}

	if m.err != "" {
		b.WriteString("\n" + m.theme.ErrorStyle().Render("✗ "+m.err))
	}

	b.WriteByte('\n')
	if m.confirm {
		hint := "enter: run · esc: back"
		if termformat.IsNarrow(m.width) {
			hint = "enter · esc"
		}
		b.WriteString(m.theme.MutedStyle().Render("will run: " + strings.Join(m.Argv(nil), " ")))
		b.WriteByte('\n')
		b.WriteString(m.theme.MutedStyle().Render(hint))
	} else {
		hint := "tab next · space toggle/cycle · enter confirm · esc back"
		if termformat.IsNarrow(m.width) {
			hint = "tab · space · enter · esc"
		}
		b.WriteString(m.theme.MutedStyle().Render(hint))
	}

	return b.String()
}

// labelWidth is the widest label, so every value starts in the same column.
func (m *Model) labelWidth() int {
	width := 0
	for _, field := range m.fields {
		if w := lipgloss.Width(field.displayLabel()); w > width {
			width = w
		}
	}

	return width
}

// displayLabel is a field's label plus the required marker.
func (f *Field) displayLabel() string {
	if f.Required {
		return f.Label + " *"
	}

	return f.Label
}

// fieldView renders one aligned row: cursor + label, the value widget, and the
// usage hint.
func (m *Model) fieldView(i int, field *Field, labelWidth int) string {
	cursor := "  "
	label := field.displayLabel()
	if i == m.index && !m.confirm {
		cursor = m.theme.AccentStyle().Render("› ")
		label = m.theme.AccentStyle().Render(label)
	} else {
		label = m.theme.MutedStyle().Render(label)
	}

	pad := strings.Repeat(" ", max(0, labelWidth-lipgloss.Width(field.displayLabel())))

	return fmt.Sprintf("%s%s%s   %s%s\n", cursor, label, pad, m.valueView(field), m.hint(field))
}

// valueView renders a field's widget: a checkbox, an option selector, a date
// (with its resolved value), or the text input.
func (m *Model) valueView(field *Field) string {
	switch field.Kind {
	case KindBool:
		if field.boolVal {
			return m.theme.SuccessStyle().Render("[x]")
		}

		return m.theme.MutedStyle().Render("[ ]")
	case KindEnum:
		return m.theme.MutedStyle().Render("‹") + " " +
			m.theme.AccentStyle().Render(field.Value()) + " " +
			m.theme.MutedStyle().Render("›")
	case KindDate:
		out := field.input.View()
		if resolved := m.resolvedDate(field.Value()); resolved != "" {
			out += " " + m.theme.MutedStyle().Render("→ "+resolved)
		}

		return out
	default:
		return field.input.View()
	}
}

// hint is the dim usage text shown after a field's value.
func (m *Model) hint(field *Field) string {
	if field.Help == "" || field.Help == field.Label || termformat.IsNarrow(m.width) {
		return ""
	}

	return "   " + m.theme.MutedStyle().Render(truncate(field.Help, formHintWidth))
}

// truncate shortens s to at most n runes, adding an ellipsis.
func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}

	return string(runes[:n-1]) + "…"
}

// resolvedDate formats a date field's current value, or "" when it can't be
// parsed yet (the field is mid-typing).
func (m *Model) resolvedDate(value string) string {
	if value == "" {
		return ""
	}
	t, err := datepicker.ParseAny(value, m.now)
	if err != nil {
		return ""
	}

	return t.Format(datepicker.Layout)
}

// Submitted reports whether the form was confirmed.
func (m *Model) Submitted() bool { return m.submitted }

// Canceled reports whether the form was abandoned.
func (m *Model) Canceled() bool { return m.canceled }

// Err returns the last validation error, or "".
func (m *Model) Err() string { return m.err }
