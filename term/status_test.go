package termkit

import "testing"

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
		got, ok := StatusColor(keyword)
		if !ok {
			t.Fatalf("StatusColor(%q) not found", keyword)
		}
		if got != want.Color() {
			t.Fatalf("StatusColor(%q) = %v, want %v", keyword, got, want.Color())
		}
	}
	if _, ok := StatusColor("nope"); ok {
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
func TestRegisterStatusExtends(t *testing.T) {
	saved := make(map[string]Status, len(statusKeywords))
	for keyword, status := range statusKeywords {
		saved[keyword] = status
	}
	t.Cleanup(func() { statusKeywords = saved })

	RegisterStatus("Merged", StatusSuccess)
	RegisterStatus("  ", StatusDanger) // ignored: empty after trimming

	got, ok := StatusColor("merged")
	if !ok || got != ColorSuccess {
		t.Fatalf("registered status not found: ok=%v color=%v", ok, got)
	}
	if _, ok := StatusColor(" "); ok {
		t.Fatal("an empty keyword should not be registered")
	}
}
