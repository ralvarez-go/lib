package datepicker

import (
	"errors"
	"testing"
	"time"
)

// base is a Monday, so weekday-relative cases are unambiguous.
func base(t *testing.T) time.Time {
	t.Helper()

	b, err := time.ParseInLocation(Layout, "2026-09-28", time.Local)
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}

	return b
}

func TestParseAbsolute(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"2026-09-28":     "2026-09-28",
		"2026/09/28":     "2026-09-28",
		"28/09/2026":     "2026-09-28",
		"28-09-2026":     "2026-09-28",
		"20260928":       "2026-09-28",
		"2026-09":        "2026-09-01",
		"28 Sep 2026":    "2026-09-28",
		"Sep 28 2026":    "2026-09-28",
		"September 2026": "", // not a supported format; Parse pushes users to explicit days
	}
	for in, want := range cases {
		got, err := Parse(in)
		if want == "" {
			if err == nil {
				t.Errorf("Parse(%q) = %v, want an error", in, got)
			}

			continue
		}
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)

			continue
		}
		if s := got.Format(Layout); s != want {
			t.Errorf("Parse(%q) = %s, want %s", in, s, want)
		}
	}
}

func TestParseAnyRelative(t *testing.T) {
	t.Parallel()

	now := base(t)
	cases := map[string]string{
		"today":          "2026-09-28",
		"now":            "2026-09-28",
		"yesterday":      "2026-09-27",
		"tomorrow":       "2026-09-29",
		"-1m":            "2026-08-28",
		"1m":             "2026-08-28", // bare offset means past
		"+1m":            "2026-10-28",
		"2w":             "2026-09-14",
		"30d":            "2026-08-29",
		"1q":             "2026-06-28",
		"1y":             "2025-09-28",
		"start of month": "2026-09-01",
		"end of month":   "2026-09-30",
		"start of week":  "2026-09-28",
		"end of week":    "2026-10-04",
		"this month":     "2026-09-01",
		"last month":     "2026-08-01",
		"this year":      "2026-01-01",
		"monday":         "2026-09-28", // on or before today
		"last friday":    "2026-09-25",
		"next friday":    "2026-10-02",
		"2026-09-28":     "2026-09-28", // falls through to absolute
	}
	for in, want := range cases {
		got, err := ParseAny(in, now)
		if err != nil {
			t.Errorf("ParseAny(%q): %v", in, err)

			continue
		}
		if s := got.Format(Layout); s != want {
			t.Errorf("ParseAny(%q) = %s, want %s", in, s, want)
		}
	}
}

func TestParseAnyRejectsGarbage(t *testing.T) {
	t.Parallel()

	for _, in := range []string{"", "not-a-date", "1x", "2026-13-40", "last blursday"} {
		if got, err := ParseAny(in, base(t)); err == nil {
			t.Errorf("ParseAny(%q) = %v, want an error", in, got)
		}
	}
}

// TestSentinels pins that callers can match the documented error kinds with
// errors.Is rather than inspecting message text.
func TestSentinels(t *testing.T) {
	t.Parallel()

	if _, err := ParseAny("", base(t)); !errors.Is(err, ErrEmptyDate) {
		t.Fatalf("ParseAny(\"\") error = %v, want ErrEmptyDate", err)
	}
	if _, err := Parse("not-a-date"); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("Parse(\"not-a-date\") error = %v, want ErrInvalidDate", err)
	}
}

func TestParseUnitAndFormat(t *testing.T) {
	t.Parallel()

	if unit, ok := ParseUnit("Months"); !ok || unit != Month {
		t.Fatalf("ParseUnit(Months) = %v, %v, want Month", unit, ok)
	}
	if _, ok := ParseUnit("fortnight"); ok {
		t.Fatal("ParseUnit should reject an unknown unit")
	}

	day := time.Date(2026, time.September, 29, 0, 0, 0, 0, time.Local)
	if got := Format(day); got != "2026-09-29" {
		t.Fatalf("Format = %q, want 2026-09-29", got)
	}
	if got := Today(); got.Hour() != 0 || got.Minute() != 0 || got.Second() != 0 {
		t.Fatalf("Today = %v, want local midnight", got)
	}
}

func TestWindowHelpers(t *testing.T) {
	t.Parallel()

	wed := time.Date(2026, 1, 7, 15, 30, 0, 0, time.Local) // a Wednesday
	if got, want := MondayOf(wed), time.Date(2026, 1, 5, 15, 30, 0, 0, time.Local); !got.Equal(want) {
		t.Errorf("MondayOf = %v, want %v", got, want)
	}
	if got := MondayOf(CurrentMonday()); got.Weekday() != time.Monday {
		t.Errorf("CurrentMonday is not a Monday: %v", got)
	}

	days := DatesInRange(
		time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local),
		time.Date(2026, 1, 7, 0, 0, 0, 0, time.Local),
	)
	if len(days) != 3 || days[0] != "2026-01-05" || days[2] != "2026-01-07" {
		t.Errorf("DatesInRange = %v", days)
	}

	if start, end := WeekRange("", ""); start == "" || end == "" {
		t.Errorf("WeekRange blanks = %q..%q", start, end)
	}
	if start, end := WeekRange("2026-01-05", "2026-01-06"); start != "2026-01-05" || end != "2026-01-06" {
		t.Errorf("WeekRange explicit = %q..%q", start, end)
	}

	if _, err := WeekStart("nonsense"); err == nil {
		t.Error("WeekStart should reject nonsense")
	}
	if got, err := WeekStart(""); err != nil || got.Weekday() != time.Monday {
		t.Errorf("WeekStart blank = %v, %v", got, err)
	}

	if err := ValidateSelectors(true, true, false); err == nil {
		t.Error("ValidateSelectors(all, date) should fail")
	}
	if err := ValidateSelectors(false, false, false); err != nil {
		t.Errorf("ValidateSelectors(none) = %v", err)
	}
}
