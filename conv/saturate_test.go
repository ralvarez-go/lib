package corekit_test

import (
	"math"
	"testing"

	"github.com/ralvarezdev/corekit"
)

type attempts int

func TestSatInt32(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   int64
		want int32
	}{
		{"zero", 0, 0},
		{"small positive", 50, 50},
		{"small negative", -7, -7},
		{"max int32", math.MaxInt32, math.MaxInt32},
		{"one above max", math.MaxInt32 + 1, math.MaxInt32},
		{"far above max", math.MaxInt64, math.MaxInt32},
		{"min int32", math.MinInt32, math.MinInt32},
		{"one below min", math.MinInt32 - 1, math.MinInt32},
		{"far below min", math.MinInt64, math.MinInt32},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := corekit.SatInt32(tt.in); got != tt.want {
				t.Fatalf("SatInt32(%d) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestSatInt32_otherIntegerTypes(t *testing.T) {
	t.Parallel()

	if got := corekit.SatInt32(math.MaxInt); got != math.MaxInt32 {
		t.Errorf("SatInt32(MaxInt) = %d", got)
	}
	if got := corekit.SatInt32(math.MinInt); got != math.MinInt32 {
		t.Errorf("SatInt32(MinInt) = %d", got)
	}
	if got := corekit.SatInt32(int8(-5)); got != -5 {
		t.Errorf("SatInt32(int8(-5)) = %d", got)
	}
	if got := corekit.SatInt32(attempts(3)); got != 3 {
		t.Errorf("SatInt32(attempts(3)) = %d", got)
	}
	if got := corekit.SatInt32(int32(math.MinInt32)); got != math.MinInt32 {
		t.Errorf("SatInt32(int32 min) = %d", got)
	}
}

func TestSatUint32(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   int64
		want uint32
	}{
		{"zero", 0, 0},
		{"small", 5, 5},
		{"negative", -1, 0},
		{"far negative", math.MinInt64, 0},
		{"max uint32", math.MaxUint32, math.MaxUint32},
		{"one above max", math.MaxUint32 + 1, math.MaxUint32},
		{"far above max", math.MaxInt64, math.MaxUint32},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := corekit.SatUint32(tt.in); got != tt.want {
				t.Fatalf("SatUint32(%d) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}
