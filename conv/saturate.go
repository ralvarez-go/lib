package corekit

import "math"

// Signed is the set of signed integer types the saturating conversions accept.
type Signed interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64
}

// SatInt32 converts n to an int32, clamping to math.MinInt32 and math.MaxInt32
// instead of wrapping. It is the safe narrowing for a page size, batch limit or
// counter handed to a generated query or protobuf field typed int32, so the call
// site needs no //nolint:gosec.
func SatInt32[I Signed](n I) int32 {
	wide := int64(n)
	switch {
	case wide > math.MaxInt32:
		return math.MaxInt32
	case wide < math.MinInt32:
		return math.MinInt32
	default:
		return int32(wide)
	}
}

// SatUint32 converts n to a uint32, clamping a negative n to 0 and an n above
// math.MaxUint32 to math.MaxUint32 instead of wrapping.
func SatUint32[I Signed](n I) uint32 {
	wide := int64(n)
	switch {
	case wide < 0:
		return 0
	case wide > math.MaxUint32:
		return math.MaxUint32
	default:
		return uint32(wide)
	}
}
