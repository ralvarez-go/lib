package session

import (
	"reflect"
	"testing"

	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
)

// TestRowActionsResolveAndInherit pins a flag-valued action: the row's ID is
// passed as the flag, and an inherited bool flag (--local) is carried over only
// when the source run had it.
func TestRowActionsResolveAndInherit(t *testing.T) {
	t.Parallel()

	source := &cobra.Command{Use: "projects-list"}
	target := &cobra.Command{Use: "issues-list"}
	source.Flags().Bool("local", false, "read from the local DB")
	target.Flags().Bool("local", false, "read from the local DB")

	r := NewRowActions()
	r.MarkFlag(source, "i", "issues", target, "project")
	r.Inherit(source, "i", "local")

	gotTarget, args, ok := r.Resolve(RowActionEvent{
		Source:     source,
		SourceArgv: []string{"devtrack", "projects", "list", "--local"},
		ID:         "42",
		Key:        "i",
	})
	if !ok || gotTarget != target {
		t.Fatalf("Resolve = %v, ok=%v; want the registered target", gotTarget, ok)
	}
	if want := []string{"--local", "--project=42"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}

	// Without --local on the source run, nothing is inherited.
	_, args, _ = r.Resolve(RowActionEvent{
		Source:     source,
		SourceArgv: []string{"devtrack", "projects", "list"},
		ID:         "42",
		Key:        "i",
	})
	if want := []string{"--project=42"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

// TestRowActionsScoped pins the scope resolver: the fired table supplies extra
// flag values, and the row ID stays positional.
func TestRowActionsScoped(t *testing.T) {
	t.Parallel()

	source := &cobra.Command{Use: "status"}
	target := &cobra.Command{Use: "uninstall"}
	target.Flags().Int("workspace", 0, "")

	r := NewRowActions()
	r.MarkScoped(source, "u", "uninstall", target, func(termkit.Data) map[string]string {
		return map[string]string{"workspace": "7"}
	})

	_, args, ok := r.Resolve(RowActionEvent{Source: source, ID: "pkg", Key: "u"})
	if !ok {
		t.Fatal("Resolve of a scoped action should succeed")
	}
	if want := []string{"--workspace=7", "pkg"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

// TestRowActionsForAndInert pins the hint list and the inert cases: an
// unregistered source, an unregistered key, and an empty row ID resolve nothing.
func TestRowActionsForAndInert(t *testing.T) {
	t.Parallel()

	source := &cobra.Command{Use: "list"}
	target := &cobra.Command{Use: "get"}
	r := NewRowActions()
	r.Mark(source, "v", "view", target)

	hints := r.For(source)
	if len(hints) != 1 || hints[0].Key != "v" || hints[0].Label != "view" {
		t.Fatalf("For = %+v, want one hint key v label view", hints)
	}
	if got := r.For(&cobra.Command{Use: "other"}); got != nil {
		t.Fatalf("For(unregistered) = %v, want nil", got)
	}
	if _, _, ok := r.Resolve(RowActionEvent{Source: source, Key: "v"}); ok {
		t.Fatal("Resolve with an empty ID should be inert")
	}
	if _, _, ok := r.Resolve(RowActionEvent{Source: source, Key: "x", ID: "1"}); ok {
		t.Fatal("Resolve with an unregistered key should be inert")
	}
}

// TestRowActionsInheritUnknownKeyPanics pins the programmer-error guard.
func TestRowActionsInheritUnknownKeyPanics(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("Inherit on an unknown key should panic")
		}
	}()
	NewRowActions().Inherit(&cobra.Command{Use: "x"}, "v", "local")
}

// TestRowActionsInheritSpaceForm pins that a value flag written as "--flag
// value" is inherited (and re-emitted) as "--flag=value".
func TestRowActionsInheritSpaceForm(t *testing.T) {
	t.Parallel()

	source := &cobra.Command{Use: "list"}
	target := &cobra.Command{Use: "uninstall"}
	target.Flags().Bool("global", false, "")
	target.Flags().String("for", "", "")

	r := NewRowActions()
	r.Mark(source, "u", "uninstall", target)
	r.Inherit(source, "u", "global", "for")

	_, args, _ := r.Resolve(RowActionEvent{
		Source:     source,
		SourceArgv: []string{"rsk", "list", "--global", "--for", "claude-code"},
		ID:         "x",
		Key:        "u",
	})
	if want := []string{"--global", "--for=claude-code", "x"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

// TestRowActionsArgsPrefill pins MarkArgs: the resolver builds the target's
// argv from the row (its ID and the captured table), so the target's form opens
// prefilled from the row's values.
func TestRowActionsArgsPrefill(t *testing.T) {
	t.Parallel()

	source := &cobra.Command{Use: "issues-list"}
	target := &cobra.Command{Use: "issues-update"}
	target.Flags().String("id", "", "")
	target.Flags().String("title", "", "")

	r := NewRowActions()
	r.MarkArgs(source, "u", "update", target, func(id string, table termkit.Data) []string {
		return []string{"--id=" + id, "--title=" + table.Rows[0][1].(string)}
	})

	_, args, ok := r.Resolve(RowActionEvent{
		Source: source,
		Table:  termkit.Data{Rows: [][]any{{1, "Fix bug"}}},
		ID:     "5",
		Key:    "u",
	})
	if !ok {
		t.Fatal("MarkArgs action did not resolve")
	}
	if want := []string{"--id=5", "--title=Fix bug"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}
