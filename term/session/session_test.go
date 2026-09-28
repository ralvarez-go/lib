package session

import (
	"testing"

	"github.com/spf13/cobra"
)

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
