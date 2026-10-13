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
