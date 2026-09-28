package huhform

import (
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit/form"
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
