package termkit

import (
	"maps"
	"testing"
)

func TestStatusColorDefaults(t *testing.T) {
	t.Parallel()

	cases := map[string]Status{
		"yes":       StatusSuccess,
		"APPROVED":  StatusSuccess,
		"pushed":    StatusSuccess,
		"no":        StatusMuted,
		"draft":     StatusWarning,
		"stale":     StatusWarning,
		"published": StatusInfo,
		"failed":    StatusDanger,
	}
	for keyword, want := range cases {
		got, ok := TokyoNight.StatusColor(keyword)
		if !ok {
			t.Fatalf("StatusColor(%q) not found", keyword)
		}
		if got != want.Color(TokyoNight) {
			t.Fatalf("StatusColor(%q) = %v, want %v", keyword, got, want.Color(TokyoNight))
		}
	}
	if _, ok := TokyoNight.StatusColor("nope"); ok {
		t.Fatal("StatusColor should reject an unknown keyword")
	}
}

func TestStatusString(t *testing.T) {
	t.Parallel()

	cases := map[Status]string{
		StatusNone:    "none",
		StatusSuccess: "success",
		StatusMuted:   "muted",
		StatusWarning: "warning",
		StatusInfo:    "info",
		StatusDanger:  "danger",
	}
	for status, want := range cases {
		if got := status.String(); got != want {
			t.Errorf("Status(%d).String() = %q, want %q", status, got, want)
		}
	}
	if got := Status(99).String(); got != "status(99)" {
		t.Errorf("unknown Status.String() = %q, want status(99)", got)
	}
}

// TestRegisterStatusExtends pins the extension point. It is deliberately not
// parallel: it mutates the process-wide registry, restoring it before it
// returns (parallel tests resume only after every serial test has finished).
//
//nolint:paralleltest // mutates the process-wide registry; see above
func TestRegisterStatusExtends(t *testing.T) {
	saved := make(map[string]Status, len(statusKeywords))
	maps.Copy(saved, statusKeywords)
	t.Cleanup(func() { statusKeywords = saved })

	RegisterStatus("Merged", StatusSuccess)
	RegisterStatus("  ", StatusDanger) // ignored: empty after trimming

	got, ok := TokyoNight.StatusColor("merged")
	if !ok || got != TokyoNight.Success {
		t.Fatalf("registered status not found: ok=%v color=%v", ok, got)
	}
	if _, ok := TokyoNight.StatusColor(" "); ok {
		t.Fatal("an empty keyword should not be registered")
	}
}
