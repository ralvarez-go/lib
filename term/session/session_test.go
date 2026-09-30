package session

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
)

type fakeHistory struct {
	recent   []string
	recorded []string
}

func leaf(use string) *cobra.Command {
	return &cobra.Command{Use: use, Short: use + " report", RunE: func(*cobra.Command, []string) error { return nil }}
}

func TestCommandsFlattensGroupsAndFilters(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	report := &cobra.Command{Use: "report"}
	report.AddCommand(leaf("cashflow"), leaf("networth"))
	root.AddCommand(report, leaf("sync"))

	runnable := func(cmd *cobra.Command) bool { return cmd.Name() != "networth" }
	got := commands(root, runnable)

	names := make([]string, len(got))
	for i, cmd := range got {
		names[i] = cmd.Name()
	}
	want := []string{"cashflow", "sync"}
	if len(names) != len(want) {
		t.Fatalf("commands = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("commands = %v, want %v", names, want)
		}
	}
}

func TestPathBelow(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	report := &cobra.Command{Use: "report"}
	leaf := leaf("cashflow")
	report.AddCommand(leaf)
	root.AddCommand(report)

	if got := pathBelow(root, leaf); got != "report cashflow" {
		t.Fatalf("pathBelow = %q, want %q", got, "report cashflow")
	}
	if got := argvPath(root, leaf); len(got) != 3 || got[0] != "app" || got[2] != "cashflow" {
		t.Fatalf("argvPath = %v, want [app report cashflow]", got)
	}
}

func TestBuildItemsGroupsAndCollapses(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	root.AddGroup(&cobra.Group{ID: "a", Title: "Alpha"}, &cobra.Group{ID: "b", Title: "Beta"})

	solo := &cobra.Command{Use: "solo", GroupID: "b"}
	solo.AddCommand(leaf("only"))
	multi := &cobra.Command{Use: "multi", GroupID: "a"}
	multi.AddCommand(leaf("one"), leaf("two"))
	plain := leaf("plain")
	root.AddCommand(solo, plain, multi)

	items := buildItems(root, func(*cobra.Command) bool { return true })

	paths := make([]string, 0, len(items))
	descs := make([]string, 0, len(items))
	for _, it := range items {
		paths = append(paths, it.Title())
		descs = append(descs, it.Description())
	}
	wantPaths := []string{"multi one", "multi two", "solo", "plain"}
	for i, want := range wantPaths {
		if paths[i] != want {
			t.Fatalf("paths = %v, want %v", paths, wantPaths)
		}
	}
	if descs[0] != "one report" || descs[3] != "plain report" {
		t.Fatalf("descs = %v, want the group title out of the description", descs)
	}
}

// testSession builds a session over one runnable leaf command, with a Run that
// records nothing (callers drive finish/start directly).
func testSession(t *testing.T, cmd *cobra.Command) *Model {
	t.Helper()

	root := &cobra.Command{Use: "app"}
	root.AddCommand(cmd)

	return New(Config{
		Root:     root,
		Title:    "app",
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})
}

func TestScreenString(t *testing.T) {
	t.Parallel()

	cases := map[screen]string{
		screenPicker:  "picker",
		screenForm:    "form",
		screenRunning: "running",
		screenResult:  "result",
	}
	for value, want := range cases {
		if got := value.String(); got != want {
			t.Errorf("screen(%d).String() = %q, want %q", value, got, want)
		}
	}
}

func TestFinishSuccessShowsResult(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.crumb = "app report"
	capture := &termkit.Capture{}
	capture.AddMessage("Week total: 8h")

	m.finish(runMsg{capture: capture})

	if m.screen != screenResult {
		t.Fatalf("screen after a successful finish = %v, want result", m.screen)
	}
	if view := m.View(); !strings.Contains(view, "app report") {
		t.Fatalf("result view missing the breadcrumb:\n%s", view)
	}

	// esc from the result returns to the picker.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenPicker {
		t.Fatalf("screen after esc = %v, want picker", m.screen)
	}
}

func TestFinishErrorShowsAToast(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.crumb = "app report"

	m.finish(runMsg{err: errors.New("boom")})

	if m.screen != screenPicker {
		t.Fatalf("screen after a failed finish = %v, want picker", m.screen)
	}
	if m.toast.kind != toastError || !strings.Contains(m.toast.text, "boom") {
		t.Fatalf("toast = %+v, want an error toast with boom", m.toast)
	}
	if !strings.Contains(m.View(), "boom") {
		t.Fatalf("error not surfaced on the picker:\n%s", m.View())
	}

	m.Update(toastExpireMsg{id: m.toast.id})
	if m.toast.text != "" {
		t.Fatalf("toast should clear on expiry, got %+v", m.toast)
	}
	if strings.Contains(m.View(), "boom") {
		t.Fatalf("expired toast should be gone from the view:\n%s", m.View())
	}
}

func TestResultCloseShowsASuccessToast(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.crumb = "app report"
	m.finish(runMsg{capture: &termkit.Capture{}})

	m.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if m.screen != screenPicker {
		t.Fatalf("screen after closing the result = %v, want picker", m.screen)
	}
	if m.toast.kind != toastSuccess || !strings.Contains(m.toast.text, "app report") {
		t.Fatalf("toast = %+v, want a success toast for the crumb", m.toast)
	}
}

func TestStaleToastTickIsIgnored(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.crumb = "app report"
	m.finish(runMsg{err: errors.New("boom")})
	stale := m.toast.id

	m.crumb = "app sync"
	m.finish(runMsg{err: errors.New("bang")})

	m.Update(toastExpireMsg{id: stale})
	if m.toast.text == "" {
		t.Fatal("a stale toast tick should not clear the current toast")
	}
}

func TestFieldErrorReopensTheFormWithValues(t *testing.T) {
	t.Parallel()

	cmd := leaf("report")
	cmd.Flags().String("profile", "", "profile id")
	m := testSession(t, cmd)
	m.start(cmd)
	m.form.SetValue("profile", "abc")
	m.crumb = "app report --profile=abc"

	fieldErr := &termkit.FieldError{Field: "profile", Err: errors.New(`no such profile "abc"`)}
	m.finish(runMsg{err: fieldErr})

	if m.screen != screenForm {
		t.Fatalf("screen = %v, want form", m.screen)
	}
	if got := strings.Join(m.form.Argv(nil), " "); got != "--profile=abc" {
		t.Fatalf("argv = %q, want the value kept", got)
	}
	if view := m.View(); !strings.Contains(view, "no such profile") {
		t.Fatalf("view missing the field error:\n%s", view)
	}
}

func TestStartWithFlagsShowsForm(t *testing.T) {
	t.Parallel()

	cmd := leaf("report")
	cmd.Flags().String("by", "monthly", "granularity: daily|weekly|monthly")

	m := testSession(t, cmd)
	m.start(cmd)

	if m.screen != screenForm || m.form == nil {
		t.Fatalf("start with flags: screen = %v, form = %v; want form", m.screen, m.form)
	}
}

func TestStartWithoutFlagsRuns(t *testing.T) {
	t.Parallel()

	cmd := leaf("sync")
	m := testSession(t, cmd)

	m.start(cmd)

	if m.screen != screenRunning {
		t.Fatalf("start without flags: screen = %v, want running", m.screen)
	}
	if m.crumb != "app sync" {
		t.Fatalf("crumb = %q, want %q", m.crumb, "app sync")
	}
}

// TestConfigAccessibleSeedsModel pins that Config.Accessible is honored rather
// than silently ignored. A test process cannot start a real tea program, so
// only the seeding (and that an accessible form still builds) is asserted.
func TestConfigAccessibleSeedsModel(t *testing.T) {
	t.Parallel()

	cmd := leaf("report")
	cmd.Flags().String("by", "", "granularity: daily|weekly|monthly")

	root := &cobra.Command{Use: "app"}
	root.AddCommand(cmd)

	m := New(Config{
		Root:       root,
		Title:      "app",
		Runnable:   func(*cobra.Command) bool { return true },
		Accessible: true,
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	if !m.accessible {
		t.Fatal("Config.Accessible did not seed the model")
	}
	m.start(cmd)
	if m.screen != screenForm || m.form == nil {
		t.Fatalf("start with flags: screen = %v, form = %v; want form", m.screen, m.form)
	}
}

func TestHelpOverlayToggles(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	if !m.help || !strings.Contains(m.View(), "keys") {
		t.Fatal("? should open the help overlay")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if m.help {
		t.Fatal("any key should close the help overlay")
	}
}

// TestHelpOverlayShowsConsumerHelp pins that Config.Help reaches the overlay as
// Markdown, above the generated key table.
func TestHelpOverlayShowsConsumerHelp(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	root.AddCommand(leaf("report"))

	m := New(Config{
		Root:     root,
		Title:    "app",
		Help:     "## about\n\nRun reports from here.",
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})
	m.help = true

	view := termkit.StripANSI(m.View())
	for _, want := range []string{"about", "Run reports from here.", "keys"} {
		if !strings.Contains(view, want) {
			t.Fatalf("help overlay missing %q:\n%s", want, view)
		}
	}
}

// TestHelpMarkdownTablesTheKeys pins the overlay's Markdown source: a table,
// with the space key spelled out so it reads in a cell.
func TestHelpMarkdownTablesTheKeys(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	md := m.helpMarkdown()

	if !strings.HasPrefix(md, "## keys\n\n| key | action |\n| --- | --- |\n") {
		t.Fatalf("help Markdown should open with a key table:\n%s", md)
	}
	if !strings.Contains(md, "| `ctrl+c` | quit |") {
		t.Fatalf("help Markdown should list the quit binding:\n%s", md)
	}
	if !strings.Contains(md, "| `space` | toggle / cycle a field |") {
		t.Fatalf("help Markdown should spell out the space key:\n%s", md)
	}
	if !strings.Contains(md, "| `ctrl+d` | half a page down |") {
		t.Fatalf("help Markdown should list the paging binding:\n%s", md)
	}
	if !strings.Contains(md, "| `t` | choose a theme |") {
		t.Fatalf("help Markdown should list the theme binding:\n%s", md)
	}
}

// TestBindContext pins that bindContext makes the runner use the bound context,
// ignoring the placeholder the caller passes.
func TestBindContext(t *testing.T) {
	t.Parallel()

	type ctxKey struct{}
	bound := context.WithValue(context.Background(), ctxKey{}, "bound")
	got := make(chan context.Context, 1)

	cmd := leaf("report")
	m := testSession(t, cmd)
	m.run = func(ctx context.Context, _ *cobra.Command, _ []string) (*termkit.Capture, error) {
		got <- ctx
		return &termkit.Capture{}, nil
	}

	m.bindContext(bound)
	if _, err := m.run(context.Background(), cmd, []string{"app", "report"}); err != nil {
		t.Fatalf("run: %v", err)
	}

	if ctx := <-got; ctx.Value(ctxKey{}) != "bound" {
		t.Fatal("runner did not receive the bound context")
	}
}

func TestDestructiveCommandAsksBeforeRunning(t *testing.T) {
	t.Parallel()

	cmd := leaf("wipe")
	termkit.MarkDestructive(cmd)
	m := testSession(t, cmd)

	m.start(cmd)
	if m.screen != screenConfirm {
		t.Fatalf("screen = %v, want confirm", m.screen)
	}
	m.updateConfirm(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenPicker || m.running {
		t.Fatalf("after cancel: screen = %v running = %v", m.screen, m.running)
	}

	m.start(cmd)
	m.updateConfirm(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if m.screen != screenRunning || !m.running {
		t.Fatalf("after confirm: screen = %v running = %v", m.screen, m.running)
	}
}

func TestPlainCommandSkipsConfirm(t *testing.T) {
	t.Parallel()

	cmd := leaf("list")
	m := testSession(t, cmd)

	m.start(cmd)
	if m.screen != screenRunning {
		t.Fatalf("screen = %v, want running", m.screen)
	}
}

func (f *fakeHistory) Recent() []string   { return f.recent }
func (f *fakeHistory) Record(path string) { f.recorded = append(f.recorded, path) }

// fakePrefs is both a Prefill and a ThemeStore.
type fakePrefs struct {
	values map[string]map[string]string
	theme  string
}

func (f *fakePrefs) Values(command string) map[string]string {
	out := make(map[string]string)
	for field, value := range f.values[command] {
		out[field] = value
	}

	return out
}

func (f *fakePrefs) SetValue(command, field, value string) {
	if f.values == nil {
		f.values = make(map[string]map[string]string)
	}
	if f.values[command] == nil {
		f.values[command] = make(map[string]string)
	}
	f.values[command][field] = value
}

func (f *fakePrefs) Theme() string        { return f.theme }
func (f *fakePrefs) SetTheme(name string) { f.theme = name }

func TestHistoryFloatsRecentAndRecords(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	a, b, c := leaf("a"), leaf("b"), leaf("c")
	root.AddCommand(a, b, c)
	hist := &fakeHistory{recent: []string{"c", "gone", "a"}}

	m := New(Config{
		Root:     root,
		Runnable: func(*cobra.Command) bool { return true },
		History:  hist,
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	got := make([]string, 0, len(m.list.Items()))
	for _, it := range m.list.Items() {
		got = append(got, it.(item).path)
	}
	if strings.Join(got, ",") != "c,a,b" {
		t.Fatalf("order = %v, want c,a,b", got)
	}

	m.target = b
	m.finish(runMsg{capture: &termkit.Capture{}})
	if len(hist.recorded) != 1 || hist.recorded[0] != "b" {
		t.Fatalf("recorded = %v, want [b]", hist.recorded)
	}
}

func TestSecretFlagIsRedactedInTheBreadcrumb(t *testing.T) {
	t.Parallel()

	cmd := leaf("login")
	cmd.Flags().String("api-token", "", "api token")
	m := testSession(t, cmd)

	m.start(cmd)
	m.form.SetValue("api-token", "hunter2")
	m.form.Form.State = huh.StateCompleted
	m.updateForm(tea.KeyMsg{})

	if strings.Contains(m.crumb, "hunter2") || !strings.Contains(m.crumb, "--api-token=***") {
		t.Fatalf("crumb = %q, want the token masked", m.crumb)
	}
}

func TestPositionalOnlyCommandOpensAForm(t *testing.T) {
	t.Parallel()

	cmd := leaf("show <id>")
	m := testSession(t, cmd)

	m.start(cmd)
	if m.screen != screenForm {
		t.Fatalf("screen = %v, want form for a command that takes an argument", m.screen)
	}
}

func TestRerunKeyReopensTheLastCommand(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	a, b := leaf("a <id>"), leaf("b")
	root.AddCommand(a, b)
	m := New(Config{
		Root:     root,
		Runnable: func(*cobra.Command) bool { return true },
		History:  &fakeHistory{recent: []string{"a"}},
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	m.updatePicker(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	if m.target != a || m.screen != screenForm {
		t.Fatalf("target = %v screen = %v, want a's form", m.target, m.screen)
	}

	bare := testSession(t, leaf("x"))
	_, cmd := bare.updatePicker(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	if cmd != nil || bare.screen != screenPicker {
		t.Fatal("r without history should do nothing")
	}
}

func TestSessionConfigKnobs(t *testing.T) {
	t.Parallel()

	keys := termkit.DefaultKeyMap()
	if err := keys.Rebind("picker_quit", "x"); err != nil {
		t.Fatal(err)
	}

	root := &cobra.Command{Use: "app"}
	root.AddCommand(leaf("a"), leaf("b"), leaf("c"))
	m := New(Config{
		Root:          root,
		Keys:          &keys,
		PickerTitle:   "Pick one",
		ConfirmPrompt: "Really %s?",
		MaxRecent:     1,
		DisableMouse:  true,
		Runnable:      func(*cobra.Command) bool { return true },
		History:       &fakeHistory{recent: []string{"c", "b"}},
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	if m.list.Title != "Pick one" || m.mouse {
		t.Fatalf("title = %q mouse = %v", m.list.Title, m.mouse)
	}
	if first := m.list.Items()[0].(item).path; first != "c" {
		t.Fatalf("first = %q, want c", first)
	}
	if second := m.list.Items()[1].(item).path; second != "a" {
		t.Fatalf("second = %q, want a (MaxRecent=1 keeps b in tree order)", second)
	}

	quits := func(r rune) bool {
		_, cmd := m.updatePicker(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		if cmd == nil {
			return false
		}
		_, quit := cmd().(tea.QuitMsg)

		return quit
	}
	if quits('q') {
		t.Fatal("q is unbound and should not quit")
	}
	if !quits('x') {
		t.Fatal("x should quit")
	}

	m.crumb = "app wipe"
	m.screen = screenConfirm
	if !strings.Contains(m.View(), "Really app wipe?") {
		t.Fatalf("confirm view = %q", m.View())
	}
}

func TestPickerKeysFollowTheKeyMap(t *testing.T) {
	t.Parallel()

	keys := termkit.DefaultKeyMap()
	if err := keys.Rebind("list_up", "ctrl+p"); err != nil {
		t.Fatal(err)
	}
	if err := keys.Rebind("filter", "ctrl+f"); err != nil {
		t.Fatal(err)
	}
	if err := keys.Rebind("list_top", "ctrl+t"); err != nil {
		t.Fatal(err)
	}

	root := &cobra.Command{Use: "app"}
	root.AddCommand(leaf("a"))
	m := New(Config{
		Root:     root,
		Keys:     &keys,
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	if got := m.list.KeyMap.CursorUp.Keys(); len(got) != 1 || got[0] != "ctrl+p" {
		t.Fatalf("cursor up keys = %v, want [ctrl+p]", got)
	}
	if got := m.list.KeyMap.Filter.Keys(); len(got) != 1 || got[0] != "ctrl+f" {
		t.Fatalf("filter keys = %v, want [ctrl+f]", got)
	}
	if got := m.list.KeyMap.CursorDown.Keys(); len(got) != 2 || got[1] != "j" {
		t.Fatalf("cursor down keys = %v, want the default down/j", got)
	}
	if got := m.list.KeyMap.GoToStart.Keys(); len(got) != 1 || got[0] != "ctrl+t" {
		t.Fatalf("go-to-start keys = %v, want [ctrl+t]", got)
	}

	m.help = true
	if view := m.View(); !strings.Contains(view, "ctrl+f") {
		t.Fatalf("help view should show the rebound filter key:\n%s", view)
	}
}

func TestNarrowHidesTheListHelp(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	if !m.list.ShowHelp() {
		t.Fatal("the list help should start enabled")
	}

	m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	if m.list.ShowHelp() {
		t.Fatal("a narrow terminal should hide the list help")
	}

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	if !m.list.ShowHelp() {
		t.Fatal("a wide terminal should show the list help again")
	}
}

func TestNarrowConfirmCollapsesThePrompt(t *testing.T) {
	t.Parallel()

	cmd := leaf("wipe")
	termkit.MarkDestructive(cmd)
	m := testSession(t, cmd)
	m.start(cmd)

	m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	view := m.View()
	if strings.Contains(view, "confirm") || strings.Contains(view, "cancel") {
		t.Fatalf("narrow confirm should collapse the words:\n%s", view)
	}
	if !strings.Contains(view, "y · n") {
		t.Fatalf("narrow confirm should show the bare keys:\n%s", view)
	}
}

func TestSessionRendersGroupHeaders(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	root.AddGroup(&cobra.Group{ID: "a", Title: "Alpha"}, &cobra.Group{ID: "b", Title: "Beta"})
	first := leaf("one")
	first.GroupID = "a"
	second := leaf("two")
	second.GroupID = "b"
	root.AddCommand(first, second)

	m := New(Config{
		Root:     root,
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	view := m.View()
	for _, want := range []string{"Alpha", "Beta"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing the %q header:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Alpha · ") {
		t.Fatalf("the group title should not be in the description:\n%s", view)
	}
}

// TestPickerPaginatesLongLists pins that a list longer than the window pages,
// and that the termkit paging keys drive the paginator.
func TestPickerPaginatesLongLists(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	for i := range 40 {
		root.AddCommand(leaf(fmt.Sprintf("cmd%02d", i)))
	}
	m := New(Config{
		Root:     root,
		Title:    "app",
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 12})

	if m.list.Paginator.TotalPages < 2 {
		t.Fatalf("40 items should paginate a short window, total pages = %d", m.list.Paginator.TotalPages)
	}

	first := m.list.Paginator.Page
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	if got := m.list.Paginator.Page; got <= first {
		t.Fatalf("ctrl+d should page down: %d -> %d", first, got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if got := m.list.Paginator.Page; got != first {
		t.Fatalf("ctrl+u should page back to %d, got %d", first, got)
	}
}

// TestPagingKeysAreRebindable pins that list_page_up/list_page_down reach the
// picker's paginator, like the other picker keys.
func TestPagingKeysAreRebindable(t *testing.T) {
	t.Parallel()

	keys := termkit.DefaultKeyMap()
	if err := keys.Rebind("list_page_down", "ctrl+n"); err != nil {
		t.Fatalf("rebind list_page_down: %v", err)
	}
	if err := keys.Rebind("list_page_up", "ctrl+p"); err != nil {
		t.Fatalf("rebind list_page_up: %v", err)
	}

	root := &cobra.Command{Use: "app"}
	root.AddCommand(leaf("report"))
	m := New(Config{
		Root:     root,
		Keys:     &keys,
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	if got := m.list.KeyMap.NextPage.Keys(); len(got) != 1 || got[0] != "ctrl+n" {
		t.Fatalf("next page keys = %v, want [ctrl+n]", got)
	}
	if got := m.list.KeyMap.PrevPage.Keys(); len(got) != 1 || got[0] != "ctrl+p" {
		t.Fatalf("prev page keys = %v, want [ctrl+p]", got)
	}
}

func TestToastKindString(t *testing.T) {
	t.Parallel()

	cases := map[toastKind]string{toastSuccess: "success", toastError: "error"}
	for kind, want := range cases {
		if got := kind.String(); got != want {
			t.Errorf("toastKind(%d).String() = %q, want %q", kind, got, want)
		}
	}
}

func TestRunningScreenRendersProgress(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.screen = screenRunning
	m.crumb = "app report"
	m.progress.Report(1, 4, "scanning")

	view := m.View()
	for _, want := range []string{"25%", "scanning", "app report"} {
		if !strings.Contains(view, want) {
			t.Fatalf("running view missing %q:\n%s", want, view)
		}
	}
}

func TestRunningScreenWithoutAReportShowsNoBar(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.screen = screenRunning
	m.crumb = "app report"

	if strings.Contains(m.View(), "%") {
		t.Fatalf("a run that reported nothing should show no bar:\n%s", m.View())
	}
}

func TestRunCapturedInstallsTheProgressReporter(t *testing.T) {
	t.Parallel()

	cmd := leaf("report")
	m := testSession(t, cmd)
	m.run = func(ctx context.Context, _ *cobra.Command, _ []string) (*termkit.Capture, error) {
		reporter := termkit.ProgressFromContext(ctx)
		if reporter == nil {
			t.Error("runCaptured should hand the command a progress reporter")

			return &termkit.Capture{}, nil
		}
		reporter.Report(2, 5, "half")

		return &termkit.Capture{}, nil
	}

	if msg := m.runCaptured(cmd, nil); msg.err != nil {
		t.Fatalf("runCaptured: %v", msg.err)
	}
	if done, total, label := m.progress.snapshot(); done != 2 || total != 5 || label != "half" {
		t.Fatalf("progress = %d/%d %q, want 2/5 \"half\"", done, total, label)
	}
}

func TestBindContextInstallsProgress(t *testing.T) {
	t.Parallel()

	cmd := leaf("report")
	m := testSession(t, cmd)
	seen := false
	m.run = func(ctx context.Context, _ *cobra.Command, _ []string) (*termkit.Capture, error) {
		seen = termkit.ProgressFromContext(ctx) != nil

		return &termkit.Capture{}, nil
	}

	m.bindContext(context.Background())
	if _, err := m.run(context.Background(), cmd, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !seen {
		t.Fatal("bindContext should install the progress reporter in the bound context")
	}
}

func TestFinishResetsProgress(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.screen = screenRunning
	m.progress.Report(1, 2, "x")

	m.finish(runMsg{capture: &termkit.Capture{}})
	if done, total, _ := m.progress.snapshot(); done != 0 || total != 0 {
		t.Fatalf("finish should clear progress, got %d/%d", done, total)
	}
}

func TestThemeNamesDefaultsToBuiltins(t *testing.T) {
	t.Parallel()

	names := themeNames(nil)
	if len(names) != 2 || names[0] != "catppuccin" || names[1] != "tokyonight" {
		t.Fatalf("themeNames(nil) = %v, want the built-ins sorted", names)
	}
	if got := themeNames([]string{"mine"}); len(got) != 1 || got[0] != "mine" {
		t.Fatalf("themeNames(configured) = %v, want [mine]", got)
	}
}

func TestPrefillSeedsAndRecords(t *testing.T) {
	t.Parallel()

	cmd := leaf("report")
	cmd.Flags().String("profile", "", "which profile")
	store := &fakePrefs{values: map[string]map[string]string{"report": {"profile": "work"}}}

	root := &cobra.Command{Use: "app"}
	root.AddCommand(cmd)
	m := New(Config{
		Root:     root,
		Prefill:  store,
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	m.start(cmd)
	if m.form == nil {
		t.Fatal("a flag-bearing command should open a form")
	}
	if got := m.form.Values()["profile"]; got != "work" {
		t.Fatalf("prefilled profile = %q, want work", got)
	}

	m.form.SetValue("profile", "home")
	m.recordPrefill()
	if got := store.values["report"]["profile"]; got != "home" {
		t.Fatalf("recorded profile = %q, want home", got)
	}
}

func TestThemeScreenAppliesAndPersists(t *testing.T) {
	t.Parallel()

	cmd := leaf("report")
	store := &fakePrefs{theme: "catppuccin"}
	root := &cobra.Command{Use: "app"}
	root.AddCommand(cmd)
	m := New(Config{
		Root:     root,
		Theme:    store,
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})

	if m.themeName != "catppuccin" || m.colors != termkit.Catppuccin {
		t.Fatalf("the stored theme should be applied at build, name = %q", m.themeName)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")})
	if m.screen != screenTheme {
		t.Fatalf("t should open the theme screen, screen = %v", m.screen)
	}
	if view := m.View(); !strings.Contains(view, "tokyonight") || !strings.Contains(view, "catppuccin") {
		t.Fatalf("theme view should list the themes:\n%s", view)
	}

	for m.themes[m.themeCursor] != "tokyonight" {
		m.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if store.theme != "tokyonight" {
		t.Fatalf("SetTheme = %q, want tokyonight", store.theme)
	}
	if m.colors != termkit.TokyoNight || m.formOpts.Colors != termkit.TokyoNight {
		t.Fatal("applying a theme should switch the session's colors")
	}
	if m.screen != screenPicker {
		t.Fatalf("applying should return to the picker, screen = %v", m.screen)
	}
}

// pump runs cmd and feeds every message it produces back into the model, the
// way the Bubble Tea runtime does, so huh's asynchronous form lifecycle (next
// field, next group, completed) plays out instead of being forced by hand.
func pump(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()

	cmdType := reflect.TypeFor[tea.Cmd]()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0 && steps < 200; steps++ {
		next := queue[0]
		queue = queue[1:]

		msg := runCmd(next)
		if msg == nil {
			continue
		}
		// tea.Batch and tea.Sequence both produce a slice of commands.
		if value := reflect.ValueOf(msg); value.Kind() == reflect.Slice && value.Type().Elem() == cmdType {
			for i := range value.Len() {
				inner, _ := reflect.TypeAssert[tea.Cmd](value.Index(i))
				queue = append(queue, inner)
			}

			continue
		}

		_, follow := m.Update(msg)
		queue = append(queue, follow)
	}
}

// runCmd runs cmd, giving up on time-based commands (cursor blink, ticks) that
// would only produce a message later.
//
//nolint:ireturn // tea.Msg is Bubble Tea's own message interface
func runCmd(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}

	out := make(chan tea.Msg, 1)
	go func() { out <- cmd() }()

	select {
	case msg := <-out:
		return msg
	case <-time.After(20 * time.Millisecond):
		return nil
	}
}

func TestFormCompletesThroughHuhsAsyncMessages(t *testing.T) {
	t.Parallel()

	cmd := leaf("greet")
	cmd.Flags().String("name", "", "who to greet")

	var ran atomic.Int32
	root := &cobra.Command{Use: "app"}
	root.AddCommand(cmd)
	m := New(Config{
		Root:     root,
		Title:    "app",
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			ran.Add(1)

			return &termkit.Capture{}, nil
		},
	})

	_, init := m.start(cmd)
	pump(t, m, init)
	if m.screen != screenForm {
		t.Fatalf("screen = %v, want the form", m.screen)
	}

	for press := 0; press < 5 && m.screen == screenForm; press++ {
		_, follow := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		pump(t, m, follow)
	}

	if m.screen == screenForm {
		t.Fatal("the form never completed: huh's follow-up commands were dropped")
	}
	if got := ran.Load(); got != 1 {
		t.Fatalf("Run called %d times, want 1", got)
	}
}

// TestRowActionRunsTargetThroughTheSession pins that a result-row action fires
// the resolver and runs its target through the session's own Run, with the
// row's arguments — the case devtrack and rsk lost when they adopted the
// session. The key produces a command that emits a RowActionMsg, exactly as the
// Bubble Tea runtime delivers it, and the follow-up run command is pumped the
// same way.
func TestRowActionRunsTargetThroughTheSession(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	source := &cobra.Command{Use: "report", RunE: func(*cobra.Command, []string) error { return nil }}
	target := &cobra.Command{Use: "get", RunE: func(*cobra.Command, []string) error { return nil }}
	root.AddCommand(source, target)

	table := termkit.Data{
		Title:   "rows",
		Headers: []string{"id"},
		Rows:    [][]any{{"7"}},
		IDs:     []string{"7"},
		Actions: []termkit.RowAction{{Key: "v", Label: "view"}},
	}

	var (
		ran     atomic.Int32
		gotArgv []string
		srcArgv []string
	)
	m := New(Config{
		Root:     root,
		Title:    "app",
		Runnable: func(*cobra.Command) bool { return true },
		RowAction: func(ev RowActionEvent) (*cobra.Command, []string, bool) {
			srcArgv = ev.SourceArgv
			if ev.Source != source || ev.Table.Title != "rows" || ev.ID != "7" || ev.Key != "v" {
				return nil, nil, false
			}

			return target, []string{"--id", ev.ID}, true
		},
		Run: func(_ context.Context, tgt *cobra.Command, argv []string) (*termkit.Capture, error) {
			if tgt == source {
				capture := &termkit.Capture{}
				capture.AddTable(table)

				return capture, nil
			}
			ran.Add(1)
			gotArgv = argv

			return &termkit.Capture{}, nil
		},
	})
	m.width, m.height = 80, 24

	// Run the source: its captured table carries the row actions.
	_, cmd := m.start(source)
	pump(t, m, cmd)
	if m.screen != screenResult {
		t.Fatalf("screen after the source run = %v, want result", m.screen)
	}

	// Press the action key: the result view answers with a command emitting the
	// RowActionMsg; feeding that message back must start the target's run.
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	pump(t, m, cmd)

	if got := ran.Load(); got != 1 {
		t.Fatalf("Run called %d times, want 1: the session dropped the row action", got)
	}
	if want := []string{"app", "report"}; !reflect.DeepEqual(srcArgv, want) {
		t.Fatalf("SourceArgv = %v, want %v", srcArgv, want)
	}
	if want := []string{"app", "get", "--id", "7"}; !reflect.DeepEqual(gotArgv, want) {
		t.Fatalf("Run argv = %v, want %v", gotArgv, want)
	}
	if m.screen != screenResult {
		t.Fatalf("screen after the row action run = %v, want result", m.screen)
	}
}

// TestRowActionWithoutResolverIsInert pins that a RowActionMsg with no resolver
// leaves the result screen untouched instead of running anything.
func TestRowActionWithoutResolverIsInert(t *testing.T) {
	t.Parallel()

	var ran atomic.Int32
	root := &cobra.Command{Use: "app"}
	root.AddCommand(leaf("report"))
	m := New(Config{
		Root:     root,
		Title:    "app",
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			ran.Add(1)

			return &termkit.Capture{}, nil
		},
	})
	capture := &termkit.Capture{}
	capture.AddTable(termkit.Data{
		Headers: []string{"id"},
		Rows:    [][]any{{"7"}},
		IDs:     []string{"7"},
		Actions: []termkit.RowAction{{Key: "v", Label: "view"}},
	})
	m.crumb = "app report"
	m.finish(runMsg{capture: capture})

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	pump(t, m, cmd)

	if ran.Load() != 0 {
		t.Fatal("a nil RowAction must not run anything")
	}
	if m.screen != screenResult {
		t.Fatalf("screen = %v, want result (inert)", m.screen)
	}
}

func TestPickerFilterNarrowsTheList(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	for _, name := range []string{"alpha", "beta", "gamma"} {
		root.AddCommand(leaf(name))
	}
	m := New(Config{
		Root:     root,
		Title:    "app",
		Runnable: func(*cobra.Command) bool { return true },
		Run: func(context.Context, *cobra.Command, []string) (*termkit.Capture, error) {
			return &termkit.Capture{}, nil
		},
	})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	press := func(msg tea.Msg) {
		_, follow := m.Update(msg)
		pump(t, m, follow)
	}
	press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("alp")})

	if got := len(m.list.VisibleItems()); got != 1 {
		t.Fatalf("visible items = %d, want 1: the picker dropped the list's async filter matches", got)
	}
}

// TestCancelingADestructiveRowActionKeepsTheSource pins that canceling a
// destructive row action returns to the result it fired from with its source
// command intact, so a second action still resolves against that view.
func TestCancelingADestructiveRowActionKeepsTheSource(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	source := &cobra.Command{Use: "report", RunE: func(*cobra.Command, []string) error { return nil }}
	target := &cobra.Command{Use: "destroy", RunE: func(*cobra.Command, []string) error { return nil }}
	root.AddCommand(source, target)
	termkit.MarkDestructive(target)

	table := termkit.Data{
		Title:   "rows",
		Headers: []string{"id"},
		Rows:    [][]any{{"7"}},
		IDs:     []string{"7"},
		Actions: []termkit.RowAction{{Key: "x", Label: "destroy"}},
	}
	m := New(Config{
		Root:     root,
		Title:    "app",
		Runnable: func(*cobra.Command) bool { return true },
		RowAction: func(ev RowActionEvent) (*cobra.Command, []string, bool) {
			if ev.Source != source {
				return nil, nil, false
			}

			return target, []string{ev.ID}, true
		},
		Run: func(_ context.Context, tgt *cobra.Command, _ []string) (*termkit.Capture, error) {
			if tgt == source {
				capture := &termkit.Capture{}
				capture.AddTable(table)

				return capture, nil
			}

			return &termkit.Capture{}, nil
		},
	})
	m.width, m.height = 80, 24

	_, cmd := m.start(source)
	pump(t, m, cmd)

	// Fire the destructive action: it asks first.
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	pump(t, m, cmd)
	if m.screen != screenConfirm {
		t.Fatalf("screen after a destructive row action = %v, want confirm", m.screen)
	}

	// Cancel: back to the result with the source command restored.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if m.screen != screenResult {
		t.Fatalf("screen after cancel = %v, want result", m.screen)
	}
	if m.target != source {
		t.Fatal("canceling a row action must leave the result's source command intact")
	}

	// A second action still resolves, rather than silently doing nothing.
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	pump(t, m, cmd)
	if m.screen != screenConfirm {
		t.Fatalf("second action = %v, want confirm; the source was lost", m.screen)
	}
}

// TestFinishShowsARawResult pins that a capture's raw payload reaches the
// result screen, instead of every consumer re-adding it as a message.
func TestFinishShowsARawResult(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.crumb = "app report"
	capture := &termkit.Capture{}
	capture.SetRaw(`{"total":8}`)

	m.finish(runMsg{capture: capture})

	if m.screen != screenResult {
		t.Fatalf("screen = %v, want result", m.screen)
	}
	if view := termkit.StripANSI(m.View()); !strings.Contains(view, `{"total":8}`) {
		t.Fatalf("raw payload missing from the result:\n%s", view)
	}
}

// TestFailedRunWithOutputShowsTheResult pins that a run which failed after
// producing output shows that output (with the error above it) instead of
// dropping it for a toast.
func TestFailedRunWithOutputShowsTheResult(t *testing.T) {
	t.Parallel()

	m := testSession(t, leaf("report"))
	m.crumb = "app report"
	capture := &termkit.Capture{}
	capture.AddMessage("Week total: 8h")

	m.finish(runMsg{capture: capture, err: errors.New("boom")})

	if m.screen != screenResult {
		t.Fatalf("screen = %v, want result (partial output shown)", m.screen)
	}
	view := termkit.StripANSI(m.View())
	if !strings.Contains(view, "boom") || !strings.Contains(view, "Week total: 8h") {
		t.Fatalf("result missing the error or the output:\n%s", view)
	}

	// Closing returns to the picker with an error toast, not a success one.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenPicker {
		t.Fatalf("screen after esc = %v, want picker", m.screen)
	}
	if m.toast.kind != toastError || !strings.Contains(m.toast.text, "boom") {
		t.Fatalf("toast = %+v, want an error toast", m.toast)
	}
}

func TestCommandsDescendsIntoRunnableParents(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	catalog := leaf("catalog")
	catalog.AddCommand(leaf("bundles"), leaf("bundle"))
	root.AddCommand(catalog)

	runnable := func(*cobra.Command) bool { return true }

	found := commands(root, runnable)
	names := make([]string, 0, len(found))
	for _, cmd := range found {
		names = append(names, cmd.Name())
	}
	if want := []string{"catalog", "bundle", "bundles"}; !slices.Equal(names, want) {
		t.Fatalf("commands = %v, want %v", names, want)
	}

	items := buildItems(root, runnable)
	paths := make([]string, 0, len(items))
	for _, it := range items {
		paths = append(paths, it.path)
	}
	if want := []string{"catalog", "catalog bundle", "catalog bundles"}; !slices.Equal(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
}

func TestBuildItemsKeepsRunnableParentAndOnlyChild(t *testing.T) {
	t.Parallel()

	root := &cobra.Command{Use: "app"}
	parent := leaf("catalog")
	parent.AddCommand(leaf("bundles"))
	root.AddCommand(parent)

	items := buildItems(root, func(*cobra.Command) bool { return true })
	paths := make([]string, 0, len(items))
	for _, it := range items {
		paths = append(paths, it.path)
	}
	if want := []string{"catalog", "catalog bundles"}; !slices.Equal(paths, want) {
		t.Fatalf("paths = %v, want %v (the only child must not collapse onto its runnable parent)", paths, want)
	}
}
