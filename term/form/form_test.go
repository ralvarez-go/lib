package form

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
)

func command(t *testing.T) *cobra.Command {
	t.Helper()

	cmd := &cobra.Command{Use: "demo"}
	cmd.Flags().StringVar(new(string), "profile", "", "profile id (from 'report profiles')")
	cmd.Flags().StringVar(new(string), "by", "monthly", "granularity: daily|weekly|monthly")
	cmd.Flags().StringVar(new(string), "from", "", "start date YYYY-MM-DD (optional)")
	cmd.Flags().BoolVar(new(bool), "chart", false, "draw a chart")
	cmd.Flags().IntVar(new(int), "year", 0, "year YYYY (optional)")
	cmd.Flags().DurationVar(new(time.Duration), "timeout", 0, "how long to wait, e.g. 30s")
	if err := cmd.MarkFlagRequired("profile"); err != nil {
		t.Fatalf("mark required: %v", err)
	}

	return cmd
}

func TestFieldsFromCommandInfersKinds(t *testing.T) {
	t.Parallel()

	fields := FieldsFromCommand(command(t))
	kinds := make(map[string]Kind, len(fields))
	required := make(map[string]bool, len(fields))
	for _, f := range fields {
		kinds[f.Name] = f.Kind
		required[f.Name] = f.Required
	}

	want := map[string]Kind{
		"profile": KindText,
		"by":      KindEnum,
		"from":    KindDate,
		"chart":   KindBool,
		"year":    KindInt,
		"timeout": KindDuration,
	}
	for name, kind := range want {
		if kinds[name] != kind {
			t.Errorf("--%s kind = %v, want %v", name, kinds[name], kind)
		}
	}
	if !required["profile"] {
		t.Error("--profile should be required")
	}
}

func TestArgvOmitsDefaultsAndResolvesDates(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.September, 28, 0, 0, 0, 0, time.Local)
	m := NewAt("demo", "", FieldsFromCommand(command(t)), now)

	// Set through the model's own fields: date relative, bool toggled, enum unchanged.
	for _, f := range m.fields {
		switch f.Name {
		case "profile":
			f.input.SetValue("abc")
		case "from":
			f.input.SetValue("-1m")
		case "chart":
			f.boolVal = true
		}
	}

	argv := strings.Join(m.Argv([]string{"report", "cashflow"}), " ")
	for _, want := range []string{"report cashflow", "--profile=abc", "--from=2026-08-28", "--chart=true"} {
		if !strings.Contains(argv, want) {
			t.Errorf("argv %q missing %q", argv, want)
		}
	}
	// --by is at its default ("monthly"), so it must be omitted.
	if strings.Contains(argv, "--by") {
		t.Errorf("argv %q should omit the unchanged --by", argv)
	}
}

func TestValidateReportsProblems(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.September, 28, 0, 0, 0, 0, time.Local)
	fields := FieldsFromCommand(command(t))
	m := NewAt("demo", "", fields, now)

	// --profile is required.
	if err := m.Validate(); err == nil {
		t.Fatal("expected a validation error for the missing required --profile")
	}

	for _, f := range fields {
		if f.Name == "profile" {
			f.input.SetValue("abc")
		}
		if f.Name == "from" {
			f.input.SetValue("not-a-date")
		}
	}
	if err := m.Validate(); err == nil {
		t.Fatal("expected a validation error for the invalid date")
	}

	for _, f := range fields {
		if f.Name == "from" {
			f.input.SetValue("yesterday")
		}
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("valid form rejected: %v", err)
	}
}

// TestFocusEveryFieldDoesNotPanic guards the bool-field crash: focusing a field
// whose textinput was never built panics in bubbles' cursor.
func TestFocusEveryFieldDoesNotPanic(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.September, 28, 0, 0, 0, 0, time.Local)
	m := NewAt("demo", "", FieldsFromCommand(command(t)), now)

	for range m.fields {
		m.focusTo(m.index + 1)
		_ = m.View()
	}
	for i, field := range m.fields {
		if field.Kind == KindBool {
			m.focusTo(i)
			_ = m.View()
		}
	}
}

// TestEmptyFormNavigationDoesNotPanic guards the empty field set: New with no
// fields must tolerate every navigation key rather than divide by zero in
// focusTo.
func TestEmptyFormNavigationDoesNotPanic(t *testing.T) {
	t.Parallel()

	m := New("t", "", nil)
	for _, key := range []tea.KeyType{tea.KeyTab, tea.KeyDown, tea.KeyShiftTab, tea.KeyUp, tea.KeyEnter} {
		m.Update(tea.KeyMsg{Type: key})
	}
}

func TestViewRendersWidgets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.September, 28, 0, 0, 0, 0, time.Local)
	fields := FieldsFromCommand(command(t))
	m := NewAt("demo", "", fields, now)
	for _, f := range fields {
		if f.Name == "from" {
			f.input.SetValue("-1m")
		}
	}

	view := m.View()
	for _, want := range []string{"‹ monthly ›", "→ 2026-08-28"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
}

// TestValidateScalar pins the shared scalar validation used by both form and
// huhform.
func TestValidateScalar(t *testing.T) {
	t.Parallel()

	valid := map[Kind]string{
		KindText:     "anything",
		KindInt:      "42",
		KindFloat:    "1.5",
		KindDuration: "1h30m",
	}
	for kind, value := range valid {
		if err := ValidateScalar(kind, value); err != nil {
			t.Errorf("ValidateScalar(%v, %q) = %v, want nil", kind, value, err)
		}
	}

	invalid := map[Kind]string{
		KindInt:      "x",
		KindFloat:    "x",
		KindDuration: "x",
	}
	for kind, value := range invalid {
		if err := ValidateScalar(kind, value); err == nil {
			t.Errorf("ValidateScalar(%v, %q) = nil, want an error", kind, value)
		}
	}
}

func TestFieldsFromArgsParsesUse(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "show <id> [name] [paths...] [flags]"}
	fields := FieldsFromArgs(cmd)

	if len(fields) != 3 {
		t.Fatalf("got %d fields, want 3 (flags is not an argument)", len(fields))
	}
	if !fields[0].Required || fields[1].Required {
		t.Errorf("required = %v/%v, want true/false", fields[0].Required, fields[1].Required)
	}
	if !fields[2].Variadic || fields[0].Variadic {
		t.Errorf("variadic = %v/%v, want only the last", fields[0].Variadic, fields[2].Variadic)
	}
	if got := FieldsFromArgs(&cobra.Command{Use: "plain"}); got != nil {
		t.Errorf("no-arg command yielded %v", got)
	}
}

func TestAppendPositionalsGuardsDashedWords(t *testing.T) {
	t.Parallel()

	got := strings.Join(AppendPositionals([]string{"show", "--x=1"}, []string{"a", "-b"}), " ")
	if got != "show --x=1 -- a -b" {
		t.Fatalf("argv = %q", got)
	}
	got = strings.Join(AppendPositionals([]string{"show"}, []string{"a", "b"}), " ")
	if got != "show a b" {
		t.Fatalf("argv = %q", got)
	}
}

func TestOptionsExtendSecretAndDateNames(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().String("pin", "", "the pin")
	cmd.Flags().String("cutoff", "", "the cutoff")

	plain := FieldsFromCommand(cmd)
	if plain[1].Kind == KindSecret || plain[0].Kind == KindDate {
		t.Fatalf("default kinds = %v/%v, want text for both", plain[1].Kind, plain[0].Kind)
	}

	fields := Options{SecretNames: []string{"pin"}, DateNames: []string{"cutoff"}}.FieldsFromCommand(cmd)
	if fields[0].Kind != KindDate || fields[1].Kind != KindSecret {
		t.Fatalf("kinds = %v/%v, want date/secret", fields[0].Kind, fields[1].Kind)
	}
}

func TestPackageFromFlagAndIsSecretName(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().String("apikey", "", "the key")

	field := FromFlag(cmd.Flags().Lookup("apikey"), true)
	if field.Name != "apikey" || !field.Required {
		t.Fatalf("FromFlag = %+v, want name apikey and required", field)
	}
	if !IsSecretName("password") || IsSecretName("name") {
		t.Fatal("IsSecretName misclassified a flag name")
	}
}

func TestModelHonorsRebindingCancel(t *testing.T) {
	t.Parallel()

	m := NewAt("demo", "", FieldsFromCommand(command(t)), time.Now())
	keys := termkit.DefaultKeyMap()
	if err := keys.Rebind("cancel", "x"); err != nil {
		t.Fatal(err)
	}
	m.SetKeys(keys)

	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.Canceled() {
		t.Fatal("esc should no longer cancel")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if !m.Canceled() {
		t.Fatal("x should cancel")
	}
}

func TestViewHintsCollapseWhenNarrow(t *testing.T) {
	t.Parallel()

	m := New("demo", "", FieldsFromCommand(command(t)))
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})

	view := m.View()
	if strings.Contains(view, "toggle/cycle") {
		t.Fatalf("narrow form should collapse the footer hint:\n%s", view)
	}
	if !strings.Contains(view, "tab · space · enter · esc") {
		t.Fatalf("narrow form footer missing the compact hint:\n%s", view)
	}
}

func TestOptionsBuilders(t *testing.T) {
	t.Parallel()

	opts := Options{}.WithSecretNames("pin").WithDateNames("run-on")
	if len(opts.SecretNames) != 1 || opts.SecretNames[0] != "pin" {
		t.Fatalf("WithSecretNames = %v, want [pin]", opts.SecretNames)
	}
	if len(opts.DateNames) != 1 || opts.DateNames[0] != "run-on" {
		t.Fatalf("WithDateNames = %v, want [run-on]", opts.DateNames)
	}
}

func TestFileFlagInfersFileKind(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().String("path", "", "where to write the report")
	cmd.Flags().String("input", "", "import from")
	cmd.Flags().String("format", "", "one of a|b")

	kinds := make(map[string]Kind)
	for _, field := range FieldsFromCommand(cmd) {
		kinds[field.Name] = field.Kind
	}
	if kinds["path"] != KindFile {
		t.Fatalf("--path kind = %v, want KindFile", kinds["path"])
	}
	if kinds["input"] != KindText {
		t.Fatalf("--input kind = %v, want KindText by default", kinds["input"])
	}
	if kinds["format"] != KindEnum {
		t.Fatalf("--format kind = %v, want KindEnum", kinds["format"])
	}

	withFile := Options{}.WithFileNames("input").FieldsFromCommand(cmd)
	for _, field := range withFile {
		if field.Name == "input" && field.Kind != KindFile {
			t.Fatalf("WithFileNames(input) kind = %v, want KindFile", field.Kind)
		}
	}
	if !IsFileName("Path") || IsFileName("input") {
		t.Fatal("IsFileName should match a default name case-insensitively")
	}
	if KindFile.String() != "file" {
		t.Fatalf("KindFile.String() = %q, want file", KindFile.String())
	}
}

func TestOptionsSuggestFeedsFields(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().String("profile", "", "which profile")
	cmd.Flags().String("count", "", "how many")

	opts := Options{Suggest: func(flag string) []string {
		if flag == "profile" {
			return []string{"work", "home"}
		}

		return nil
	}}
	for _, field := range opts.FieldsFromCommand(cmd) {
		switch field.Name {
		case "profile":
			if len(field.Suggestions) != 2 || field.Suggestions[0] != "work" {
				t.Fatalf("profile suggestions = %v", field.Suggestions)
			}
		case "count":
			if field.Suggestions != nil {
				t.Fatalf("count suggestions = %v, want none", field.Suggestions)
			}
		}
	}
}

func TestOptionsStepsAssignSteps(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().String("from", "", "start")
	cmd.Flags().String("to", "", "end")

	opts := Options{Steps: map[string]string{"from": "Range", "to": "Range"}}
	for _, field := range opts.FieldsFromCommand(cmd) {
		if field.Step != "Range" {
			t.Fatalf("%s step = %q, want Range", field.Name, field.Step)
		}
	}
}

func TestTextAreaFlagInfersTextAreaKind(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().String("notes", "", "long notes")
	cmd.Flags().String("profile", "", "which profile")

	kinds := make(map[string]Kind)
	for _, field := range FieldsFromCommand(cmd) {
		kinds[field.Name] = field.Kind
	}
	if kinds["notes"] != KindTextArea {
		t.Fatalf("--notes kind = %v, want KindTextArea", kinds["notes"])
	}
	if kinds["profile"] != KindText {
		t.Fatalf("--profile kind = %v, want KindText", kinds["profile"])
	}
	if KindTextArea.String() != "textarea" || KindNote.String() != "note" {
		t.Fatalf("kind strings = %q, %q", KindTextArea.String(), KindNote.String())
	}
	if !IsTextAreaName("Body") || IsTextAreaName("profile") {
		t.Fatal("IsTextAreaName should match a default name case-insensitively")
	}
}

func TestMultiSelectInferenceIsOptIn(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	cmd.Flags().StringSlice("tag", nil, "tags: a|b|c")
	cmd.Flags().StringSlice("label", nil, "labels: x|y")
	cmd.Flags().StringSlice("plain", nil, "no choices")
	cmd.Flags().StringSlice("tags2", nil, "tags: a|b")

	kinds := map[string]Kind{}
	for _, field := range (Options{}).WithMultiNames("tag", "plain").FieldsFromCommand(cmd) {
		kinds[field.Name] = field.Kind
	}
	if kinds["tag"] != KindMultiSelect {
		t.Fatalf("--tag kind = %v, want KindMultiSelect", kinds["tag"])
	}
	if kinds["label"] == KindMultiSelect || kinds["plain"] == KindMultiSelect {
		t.Fatalf("unlisted or choice-less flags must not infer multiselect: %v", kinds)
	}
	if KindMultiSelect.String() != "multiselect" {
		t.Fatalf("String = %q", KindMultiSelect.String())
	}
}

func TestLegacyModelResolvesMultiSelectAsCommaText(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	cmd.Flags().StringSlice("tag", nil, "tags: a|b|c")
	fields := Options{}.WithMultiNames("tag").FieldsFromCommand(cmd)
	fields[0].input.SetValue("a, c")

	m := New("t", "", fields)
	if got := strings.Join(m.Argv(nil), " "); got != "--tag=a --tag=c" {
		t.Fatalf("Argv = %q", got)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	fields[0].input.SetValue("a,z")
	if err := m.Validate(); err == nil {
		t.Fatal("an unknown option should fail validation")
	}
}

func TestFieldsFromCommandSkipsExcludedFlags(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "report"}
	cmd.Flags().String("name", "", "report name")
	cmd.Flags().String("output", "", "format: table|json")
	termkit.ExcludeFormFlags(cmd, "output")

	fields := FieldsFromCommand(cmd)
	if len(fields) != 1 || fields[0].Name != "name" {
		t.Fatalf("fields = %v, want just name", fieldNames(fields))
	}
}

func fieldNames(fields []*Field) []string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.Name
	}

	return names
}

// TestDateTimeFlagInfersAndValidates pins that a usage spelling the time
// layout makes a date-ish flag a KindDateTime, that its value is validated as
// a date and time, and that it is not normalized to a bare date in argv.
func TestDateTimeFlagInfersAndValidates(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	cmd := &cobra.Command{Use: "entries"}
	cmd.Flags().String("start", "", "new start time (2006-01-02T15:04)")
	cmd.Flags().String("from", "", "date: YYYY-MM-DD")

	fields := FieldsFromCommand(cmd)
	byName := map[string]*Field{}
	for _, f := range fields {
		byName[f.Name] = f
	}

	start, ok := byName["start"]
	if !ok {
		t.Fatal("start field missing")
	}
	if start.Kind != KindDateTime {
		t.Fatalf("--start kind = %v, want datetime", start.Kind)
	}
	if byName["from"].Kind != KindDate {
		t.Fatalf("--from kind = %v, want date", byName["from"].Kind)
	}

	start.input.SetValue("2026-09-01T09:30")
	if err := start.validate(now); err != nil {
		t.Fatalf("valid datetime rejected: %v", err)
	}
	start.input.SetValue("2026-09-01")
	if err := start.validate(now); err == nil {
		t.Fatal("a bare date should be rejected as a datetime")
	}

	start.input.SetValue("2026-09-01T09:30")
	m := NewAt("t", "", fields, now)
	if got := strings.Join(m.Argv(nil), " "); got != "--start=2026-09-01T09:30" {
		t.Fatalf("argv = %q, want the datetime kept unchanged", got)
	}
}
