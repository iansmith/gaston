package main

import (
	"math"
	"math/big"
)

// const128.go: constants of the 128-bit integer types. A constVal has the
// lower half of one in ival and the upper half in hi. No operator is folded
// in these types; a constant gets there by a conversion.

// extend128 returns the upper half of the canonical value v of the integer
// type from, converted to a type of 128 bits.
func extend128(v int64, from TypeKind) int64 {
	if from == TypeUnsignedLong || isAddressType(from) {
		return 0
	}
	return v >> 63 // narrower unsigned types are zero-extended in v already
}

// int128Value returns the value of the 128-bit integer hi:lo of type t.
func int128Value(lo, hi int64, t TypeKind) *big.Int {
	x := new(big.Int).SetUint64(uint64(hi))
	if t == TypeInt128 {
		x.SetInt64(hi)
	}
	x.Lsh(x, 64)
	return x.Add(x, new(big.Int).SetUint64(uint64(lo)))
}

// int128ToFPConst converts the 128-bit integer hi:lo of type t to the floating
// type to, rounding to nearest.
func int128ToFPConst(lo, hi int64, t, to TypeKind) float64 {
	prec := uint(53)
	if to == TypeFloat {
		prec = 24
	}
	f, _ := new(big.Float).SetPrec(prec).SetMode(big.ToNearestEven).SetInt(int128Value(lo, hi, t)).Float64()
	return f
}

// fpToInt128Const converts a floating constant to the 128-bit integer type t
// as gcc folds the conversion: toward zero, a NaN to zero, and a value out of
// range to the nearest end of the range.
func fpToInt128Const(f float64, t TypeKind) (lo, hi int64) {
	if math.IsNaN(f) {
		return 0, 0
	}
	min, max := new(big.Int), new(big.Int).Lsh(big.NewInt(1), 128)
	if t == TypeInt128 {
		max.Lsh(big.NewInt(1), 127)
		min.Neg(max)
	}
	max.Sub(max, big.NewInt(1))
	x := new(big.Int)
	switch {
	case math.IsInf(f, 1):
		x = max
	case math.IsInf(f, -1):
		x = min
	default:
		new(big.Float).SetFloat64(f).Int(x)
		if x.Cmp(min) < 0 {
			x = min
		} else if x.Cmp(max) > 0 {
			x = max
		}
	}
	// Two's complement of 128 bits.
	x.And(x, new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1)))
	mask := new(big.Int).SetUint64(math.MaxUint64)
	return int64(new(big.Int).And(x, mask).Uint64()), int64(new(big.Int).Rsh(x, 64).Uint64())
}
