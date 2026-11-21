package form

import (
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
)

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
