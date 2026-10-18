package xconv_test

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/ralvarezdev/corekit/xconv"
)

func TestMapSlice(t *testing.T) {
	t.Parallel()

	got := xconv.MapSlice([]int{1, 2, 3}, func(n int) string { return string(rune('0' + n)) })
	if len(got) != 3 || got[0] != "1" || got[2] != "3" {
		t.Fatalf("MapSlice = %v", got)
	}
	if empty := xconv.MapSlice([]int(nil), func(n int) int { return n }); len(empty) != 0 {
		t.Fatalf("MapSlice(nil) = %v, want empty", empty)
	}
}

func TestDeref(t *testing.T) {
	t.Parallel()

	seven := 7
	if v := xconv.Deref(&seven, 0); v != 7 {
		t.Errorf("Deref(&7) = %d", v)
	}
	if v := xconv.Deref[string](nil, "def"); v != "def" {
		t.Errorf("Deref(nil) = %q", v)
	}
}

func TestOptionals(t *testing.T) {
	t.Parallel()

	if xconv.OptString("") != nil {
		t.Error("OptString(\"\") is not nil")
	}
	if got := xconv.DerefString(xconv.OptString("x")); got != "x" {
		t.Errorf("DerefString(OptString(x)) = %q", got)
	}
	if xconv.BoolPtr(false) != nil {
		t.Error("BoolPtr(false) is not nil")
	}
	if got := xconv.Deref(xconv.BoolPtr(true), false); !got {
		t.Error("BoolPtr(true) did not round-trip")
	}
}

func TestDates(t *testing.T) {
	t.Parallel()

	want := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
	if got := xconv.ParseDate("2026-10-12"); !got.Equal(want) {
		t.Errorf("ParseDate = %v, want %v", got, want)
	}
	if got := xconv.ParseDate("nope"); !got.IsZero() {
		t.Errorf("ParseDate(nope) = %v, want zero", got)
	}
	if got := xconv.FormatDate(want); got != "2026-10-12" {
		t.Errorf("FormatDate = %q", got)
	}
}

func TestDecimals(t *testing.T) {
	t.Parallel()

	if got := xconv.ParseDecimal("12.50"); !got.Equal(decimal.RequireFromString("12.5")) {
		t.Errorf("ParseDecimal = %v", got)
	}
	if got := xconv.ParseDecimal("nope"); !got.IsZero() {
		t.Errorf("ParseDecimal(nope) = %v, want zero", got)
	}
	if xconv.OptDecimal(decimal.Zero) != nil {
		t.Error("OptDecimal(zero) is not nil")
	}
	if got := xconv.OptDecimal(decimal.RequireFromString("1.5")); got == nil || *got != "1.5" {
		t.Errorf("OptDecimal(1.5) = %v", got)
	}
}

func TestDatePtr(t *testing.T) {
	t.Parallel()

	if got := xconv.DatePtr(nil); got != nil {
		t.Fatalf("DatePtr(nil) = %v, want nil", got)
	}
	d := time.Date(2026, 10, 17, 23, 59, 0, 0, time.UTC)
	if got := xconv.DatePtr(&d); got == nil || *got != "2026-10-17" {
		t.Fatalf("DatePtr = %v", got)
	}
}

func TestParseDatePtr(t *testing.T) {
	t.Parallel()

	if got := xconv.ParseDatePtr(nil); got != nil {
		t.Fatalf("ParseDatePtr(nil) = %v, want nil", got)
	}
	ok := "2026-10-17"
	if got := xconv.ParseDatePtr(&ok); got == nil || !got.Equal(time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("ParseDatePtr(%q) = %v", ok, got)
	}
	bad := "not a date"
	if got := xconv.ParseDatePtr(&bad); got == nil || !got.IsZero() {
		t.Fatalf("ParseDatePtr(bad) = %v, want pointer to the zero time", got)
	}
}

func TestTimePtr(t *testing.T) {
	t.Parallel()

	if got := xconv.TimePtr(nil); got != nil {
		t.Fatalf("TimePtr(nil) = %v, want nil", got)
	}
	at := time.Date(2026, 10, 17, 13, 0, 0, 7, time.FixedZone("UTC+5", 5*3600))
	if got := xconv.TimePtr(&at); got == nil || *got != "2026-10-17T08:00:00.000000007Z" {
		t.Fatalf("TimePtr = %v", got)
	}
}

func TestDecimalPtr(t *testing.T) {
	t.Parallel()

	if got := xconv.DecimalPtr(decimal.Zero); got == nil || *got != "0" {
		t.Fatalf("DecimalPtr(0) = %v, want pointer to \"0\"", got)
	}
	if got := xconv.DecimalPtr(decimal.RequireFromString("12.50")); got == nil || *got != "12.5" {
		t.Fatalf("DecimalPtr(12.50) = %v", got)
	}
}
