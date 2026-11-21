package huh

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/form"
	termformat "go.ralva.dev/lib/term/format"
)

func testFields(t *testing.T) []*form.Field {
	t.Helper()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().StringVar(new(string), "profile", "", "profile id")
	cmd.Flags().StringVar(new(string), "by", "monthly", "granularity: daily|weekly|monthly")
	cmd.Flags().StringVar(new(string), "from", "", "start date YYYY-MM-DD")
	cmd.Flags().BoolVar(new(bool), "chart", false, "chart")

	return form.FieldsFromCommand(cmd)
}

func TestArgvResolvesDatesAndOmitsDefaults(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.September, 28, 0, 0, 0, 0, time.Local)
	f := New(testFields(t), now)

	if got := strings.Join(f.Argv([]string{"report", "cashflow"}), " "); got != "report cashflow" {
		t.Fatalf("defaults argv = %q, want only the prefix", got)
	}

	*f.texts["profile"] = "abc"
	*f.texts["from"] = "-1m"
	*f.bools["chart"] = true

	got := strings.Join(f.Argv([]string{"report", "cashflow"}), " ")
	for _, want := range []string{"--profile=abc", "--from=2026-08-28", "--chart=true"} {
		if !strings.Contains(got, want) {
			t.Errorf("argv %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "--by") {
		t.Errorf("argv %q should omit the unchanged --by", got)
	}
}

func TestSecretFlagIsMaskedAndRedactedInDisplay(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().StringVar(new(string), "api-token", "", "api token")
	fields := form.FieldsFromCommand(cmd)
	if fields[0].Kind != form.KindSecret {
		t.Fatalf("kind = %v, want secret", fields[0].Kind)
	}

	f := New(fields, time.Now())
	*f.texts["api-token"] = "hunter2"

	if got := strings.Join(f.Argv(nil), " "); got != "--api-token=hunter2" {
		t.Fatalf("argv = %q, want the real value", got)
	}
	if got := strings.Join(f.DisplayArgv(nil), " "); got != "--api-token=***" {
		t.Fatalf("display argv = %q, want the value redacted", got)
	}
}

func TestLongEnumsFilterAndShortOnesDoNot(t *testing.T) {
	t.Parallel()

	// stillListsAlpha types "j" and reports whether the non-matching option
	// "alpha" is still listed (a filtering select starts in filter mode).
	stillListsAlpha := func(usage string) bool {
		cmd := &cobra.Command{Use: "x"}
		cmd.Flags().StringVar(new(string), "pick", "", usage)
		f := New(form.FieldsFromCommand(cmd), time.Now())
		f.Form.Init()
		f.Form.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
		f.Form.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})

		// The description repeats every option, so match the option rows only.
		for line := range strings.SplitSeq(f.Form.View(), "\n") {
			row := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "┃"))
			if row == "alpha" || row == "> alpha" {
				return true
			}
		}

		return false
	}

	if stillListsAlpha("one: alpha|b|c|d|e|f|g|h|i|jay") {
		t.Error("a 10-option enum should filter down on typing")
	}
	if !stillListsAlpha("one: alpha|jay") {
		t.Error("a 2-option enum should ignore filter keys")
	}
}

func TestThemeFollowsTheColors(t *testing.T) {
	t.Parallel()

	if Theme(termformat.Catppuccin) == nil {
		t.Fatal("Theme returned nil")
	}
}

func TestPositionalArgsComeAfterFlags(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "show <id> [rest...]"}
	cmd.Flags().StringVar(new(string), "profile", "", "profile id")
	fields := append(form.FieldsFromArgs(cmd), form.FieldsFromCommand(cmd)...)

	f := New(fields, time.Now())
	f.SetValue("arg:id", "42")
	f.SetValue("arg:rest", "a  b")
	f.SetValue("profile", "p1")

	if got := strings.Join(f.Argv([]string{"show"}), " "); got != "show --profile=p1 42 a b" {
		t.Fatalf("argv = %q", got)
	}
}

func TestOptionalEnumStaysUnsetByDefault(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().StringVar(new(string), "kind", "", "kind: alpha|beta")
	f := New(form.FieldsFromCommand(cmd), time.Now())
	f.Form.Init()

	if got := strings.Join(f.Argv(nil), " "); got != "" {
		t.Fatalf("argv = %q, want nothing emitted for an untouched optional enum", got)
	}
}

func TestOptionsOverrideLabelsAndRedaction(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().StringVar(new(string), "api-token", "", "api token")
	f := NewWith(form.FieldsFromCommand(cmd), time.Now(), Options{Redacted: "<hidden>"})
	f.SetValue("api-token", "s3cret")

	if got := strings.Join(f.DisplayArgv(nil), " "); got != "--api-token=<hidden>" {
		t.Fatalf("display argv = %q", got)
	}
}

func TestKeyMapFollowsTermkitKeys(t *testing.T) {
	t.Parallel()

	keys := term.DefaultKeyMap()
	rebinds := map[string]string{
		"quit":         "ctrl+q",
		"prev_field":   "ctrl+p",
		"list_down":    "ctrl+n",
		"list_page_up": "ctrl+b",
		"list_top":     "ctrl+t",
		"filter":       "ctrl+f",
	}
	for name, bound := range rebinds {
		if err := keys.Rebind(name, bound); err != nil {
			t.Fatal(err)
		}
	}

	m := KeyMap(keys)
	if got := m.Quit.Keys(); len(got) != 1 || got[0] != "ctrl+q" {
		t.Errorf("quit keys = %v", got)
	}
	if got := m.Input.Prev.Keys(); len(got) != 1 || got[0] != "ctrl+p" {
		t.Errorf("input prev keys = %v", got)
	}
	if got := m.Select.Down.Keys(); len(got) != 1 || got[0] != "ctrl+n" {
		t.Errorf("select down keys = %v", got)
	}
	if got := m.Select.HalfPageUp.Keys(); len(got) != 1 || got[0] != "ctrl+b" {
		t.Errorf("select half-page-up keys = %v", got)
	}
	if got := m.Select.GotoTop.Keys(); len(got) != 1 || got[0] != "ctrl+t" {
		t.Errorf("select goto-top keys = %v", got)
	}
	if got := m.Select.Filter.Keys(); len(got) != 1 || got[0] != "ctrl+f" {
		t.Errorf("select filter keys = %v", got)
	}
}

func TestServerErrorRendersAndResetKeepsValues(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().StringVar(new(string), "profile", "", "profile id")
	f := New(form.FieldsFromCommand(cmd), time.Now())
	f.SetValue("profile", "abc")

	f.SetError("profile", errors.New(`no such profile "abc"`))
	f.Form.State = huh.StateCompleted
	f.Reset()

	if f.Completed() {
		t.Fatal("Reset should return the form to editing")
	}
	if got := strings.Join(f.Argv(nil), " "); got != "--profile=abc" {
		t.Fatalf("argv after reset = %q, want the value kept", got)
	}

	f.Form.Init()
	f.Form.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	view := f.View()
	if !strings.Contains(view, "no such profile") || !strings.Contains(view, "--profile") {
		t.Fatalf("view missing the field error:\n%s", view)
	}

	f.ClearErrors()
	if strings.Contains(f.View(), "no such profile") {
		t.Fatal("ClearErrors should drop the error from the view")
	}
}

func TestSetErrorIgnoresNil(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().StringVar(new(string), "profile", "", "profile id")
	f := New(form.FieldsFromCommand(cmd), time.Now())

	f.SetError("profile", nil)
	if strings.Contains(f.View(), "profile") {
		t.Fatal("a nil error should not be recorded")
	}
}

func TestBuildFileFieldUsesAPicker(t *testing.T) {
	t.Parallel()

	field := &form.Field{Name: "path", Label: "--path", Kind: form.KindFile}
	f := New([]*form.Field{field}, time.Now())

	if _, ok := f.build(field).(*huh.FilePicker); !ok {
		t.Fatalf("KindFile built a %T, want *huh.FilePicker", f.build(field))
	}

	f.SetValue("path", "/tmp/report.csv")
	if argv := f.Argv([]string{"app"}); len(argv) != 2 || argv[1] != "--path=/tmp/report.csv" {
		t.Fatalf("Argv = %v, want [app --path=/tmp/report.csv]", argv)
	}
}

func TestValuesOmitsSecrets(t *testing.T) {
	t.Parallel()

	fields := []*form.Field{
		{Name: "note", Label: "--note", Kind: form.KindText},
		{Name: "token", Label: "--token", Kind: form.KindSecret},
	}
	f := New(fields, time.Now())
	f.SetValue("note", "hello")
	f.SetValue("token", "s3cret")

	values := f.Values()
	if values["note"] != "hello" {
		t.Fatalf("Values[note] = %q, want hello", values["note"])
	}
	if _, ok := values["token"]; ok {
		t.Fatal("Values must omit secret fields")
	}
}

func TestSuggestionsAttachToTextInputs(t *testing.T) {
	t.Parallel()

	static := &form.Field{
		Name:        "profile",
		Label:       "--profile",
		Kind:        form.KindText,
		Suggestions: []string{"work", "home"},
	}
	if _, ok := New([]*form.Field{static}, time.Now()).build(static).(*huh.Input); !ok {
		t.Fatal("a suggested text field should build a *huh.Input")
	}

	dynamic := &form.Field{Name: "issue", Label: "--issue", Kind: form.KindText,
		SuggestFunc: func() []string { return []string{"#1"} }}
	if _, ok := New([]*form.Field{dynamic}, time.Now()).build(dynamic).(*huh.Input); !ok {
		t.Fatal("a field with a SuggestFunc should build a *huh.Input")
	}
}

func TestStepsBecomeGroups(t *testing.T) {
	t.Parallel()

	fields := []*form.Field{
		{Name: "from", Label: "--from", Kind: form.KindText, Step: "Range"},
		{Name: "to", Label: "--to", Kind: form.KindText, Step: "Range"},
		{Name: "format", Label: "--format", Kind: form.KindText, Step: "Format"},
		{Name: "plain", Label: "--plain", Kind: form.KindText},
	}
	f := NewWith(fields, time.Now(), Options{HideStep: func(string) bool { return false }})
	if got := len(f.buildGroups()); got != 3 {
		t.Fatalf("buildGroups = %d groups, want 3", got)
	}

	single := &form.Field{Name: "x", Label: "--x", Kind: form.KindText}
	if got := len(New([]*form.Field{single}, time.Now()).buildGroups()); got != 1 {
		t.Fatalf("a step-less form should have 1 group, got %d", got)
	}
}

func TestHiddenFieldGetsItsOwnGroup(t *testing.T) {
	t.Parallel()

	fields := []*form.Field{
		{Name: "a", Label: "--a", Kind: form.KindText, Step: "Range"},
		{Name: "b", Label: "--b", Kind: form.KindText, Step: "Range", Hidden: func() bool { return true }},
		{Name: "c", Label: "--c", Kind: form.KindText, Step: "Range"},
	}
	f := New(fields, time.Now())
	if got := len(f.buildGroups()); got != 3 {
		t.Fatalf("a hidden field should split the group, got %d groups", got)
	}
}

func TestTextAreaAndNoteFields(t *testing.T) {
	t.Parallel()

	area := &form.Field{Name: "notes", Label: "--notes", Kind: form.KindTextArea}
	if _, ok := New([]*form.Field{area}, time.Now()).build(area).(*huh.Text); !ok {
		t.Fatal("KindTextArea should build a *huh.Text")
	}

	note := &form.Field{Name: "notice", Label: "--notice", Help: "read me", Kind: form.KindNote}
	f := New([]*form.Field{note, {Name: "x", Label: "--x", Kind: form.KindText}}, time.Now())
	if _, ok := f.build(note).(*huh.Note); !ok {
		t.Fatal("KindNote should build a *huh.Note")
	}
	f.SetValue("x", "v")
	if argv := f.Argv([]string{"app"}); len(argv) != 2 || argv[1] != "--x=v" {
		t.Fatalf("Argv = %v, want the note omitted", argv)
	}
	if _, ok := f.Values()["notice"]; ok {
		t.Fatal("Values should omit notes")
	}
}

func TestMultiSelectRepeatsTheFlagAndRoundTripsThroughValues(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	cmd.Flags().StringSlice("tag", nil, "tags: red|green|blue")
	fields := form.Options{}.WithMultiNames("tag").FieldsFromCommand(cmd)
	if len(fields) != 1 || fields[0].Kind != form.KindMultiSelect {
		t.Fatalf("fields = %+v, want one multiselect", fields)
	}

	f := New(fields, time.Now())
	if _, ok := f.build(fields[0]).(*huh.MultiSelect[string]); !ok {
		t.Fatal("KindMultiSelect should build a *huh.MultiSelect")
	}
	if argv := f.Argv([]string{"app"}); len(argv) != 1 {
		t.Fatalf("Argv = %v, want the empty selection omitted", argv)
	}

	f.SetValue("tag", "red\x1fblue")
	want := []string{"app", "--tag=red", "--tag=blue"}
	if argv := f.Argv([]string{"app"}); !slices.Equal(argv, want) {
		t.Fatalf("Argv = %v, want %v", argv, want)
	}
	if got := f.Values()["tag"]; got != "red\x1fblue" {
		t.Fatalf("Values[tag] = %q, want the joined selection", got)
	}

	f.Reset()
	if argv := f.Argv([]string{"app"}); !slices.Equal(argv, want) {
		t.Fatalf("Argv after Reset = %v, want %v", argv, want)
	}
}

func TestMultiSelectDefaultIsOmittedAndRequiredNeedsOne(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	cmd.Flags().StringSlice("tag", []string{"green"}, "tags: red|green")
	field := form.Options{}.WithMultiNames("tag").FieldsFromCommand(cmd)[0]
	f := New([]*form.Field{field}, time.Now())
	if argv := f.Argv(nil); len(argv) != 0 {
		t.Fatalf("Argv = %v, want the default selection omitted", argv)
	}

	field.Required = true
	if err := field.ValidateSelected(nil); err == nil {
		t.Fatal("a required multiselect should reject an empty selection")
	}
	if err := field.ValidateSelected([]string{"purple"}); err == nil {
		t.Fatal("a value outside the options should be rejected")
	}
}
