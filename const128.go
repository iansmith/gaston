package main

import (
	"math"
	"math/big"
)

// const128.go: constants of the 128-bit integer types. A constVal has the
// lower half of one in ival and the upper half in hi. The operators are
// folded with math/big and the result reduced to 128 bits.

// extend128 returns the upper half of the canonical value v of the integer
// type from, converted to a type of 128 bits. A
// pointer is sign-extended, as with GCC.
func extend128(v int64, from TypeKind) int64 {
	if from == TypeUnsignedLong {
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
func int128ToFPConst(lo, hi int64, t, to TypeKind) quad {
	i := int128Value(lo, hi, t)
	if to == TypeQuad {
		return quadFromInt(i)
	}
	x := new(big.Float).SetInt(i) // exact
	if isHalf(to) {
		return roundFP(quadFromInt(i), to)
	}
	if to == TypeFloat {
		f, _ := x.Float32() // to nearest, and to infinity beyond the range of float
		return quadOf(float64(f))
	}
	f, _ := x.Float64()
	return quadOf(f)
}

// fpToInt128Const converts a floating constant to the 128-bit integer type t
// as gcc folds the conversion: toward zero, a NaN to zero, and a value out of
// range to the nearest end of the range.
func fpToInt128Const(f quad, t TypeKind) (lo, hi int64) {
	if f.isNaN() {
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
	case f.isInf() && !f.negative():
		x = max
	case f.isInf():
		x = min
	default:
		f.big().Int(x)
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

// intValue returns the value of the integer constant v of type t.
func intValue(v constVal, t TypeKind) *big.Int {
	switch {
	case is128(t):
		return int128Value(v.ival, v.hi, t)
	case t == TypeUnsignedLong || isAddressType(t):
		return new(big.Int).SetUint64(uint64(v.ival))
	}
	return big.NewInt(v.ival)
}

// int128Const returns the constant of a 128-bit integer type that x is,
// modulo 2^128.
func int128Const(x *big.Int) constVal {
	half := new(big.Int).SetUint64(math.MaxUint64)
	lo := new(big.Int).And(x, half) // of the two's complement, for a negative x too
	hi := new(big.Int).Rsh(x, 64)
	return constVal{ival: int64(lo.Uint64()), hi: int64(hi.And(hi, half).Uint64())}
}

// foldUnary128 folds "op v" for v of the 128-bit integer type t.
func foldUnary128(op string, t TypeKind, v constVal) (constVal, bool) {
	x := int128Value(v.ival, v.hi, t)
	switch op {
	case "+":
	case "-":
		x.Neg(x)
	case "~":
		x.Not(x)
	default:
		return constVal{}, false
	}
	return int128Const(x), true
}

// foldBinOp128 folds "l op r", for integer constants of types lt and rt, where
// the type t the operation is computed in or the type of a shift count has
// 128 bits. As in foldInt, a division by zero and a shift by a negative count
// or by 2^31 or more are not constants, a shift by the width of the type or
// more is what GCC folds it to, and the other results wrap.
func foldBinOp128(op string, t TypeKind, l, r constVal, lt, rt TypeKind) (constVal, bool) {
	none := constVal{}
	if op == "<<" || op == ">>" {
		count := intValue(r, rt)
		if count.Sign() < 0 || count.Cmp(big.NewInt(wideShiftLimit)) >= 0 {
			return none, false
		}
		if count.Cmp(big.NewInt(int64(intBits(t)))) >= 0 {
			l, _ = l.convert(lt, t)
			negative := !isUnsignedType(t) && intValue(l, t).Sign() < 0
			return int128Const(big.NewInt(wideShift(op, negative))), true
		}
		if !is128(t) {
			v, ok := foldInt(op, t, canonConst(l.ival, t), count.Int64())
			return constVal{ival: v}, ok
		}
		l, _ = l.convert(lt, t)
		x := int128Value(l.ival, l.hi, t)
		if op == "<<" {
			return int128Const(x.Lsh(x, uint(count.Int64()))), true
		}
		return int128Const(x.Rsh(x, uint(count.Int64()))), true // arithmetic for a negative x
	}
	l, _ = l.convert(lt, t)
	r, _ = r.convert(rt, t)
	a, b := int128Value(l.ival, l.hi, t), int128Value(r.ival, r.hi, t)
	if isComparison(op) {
		c := a.Cmp(b)
		switch op {
		case "==":
			return boolConst(c == 0)
		case "!=":
			return boolConst(c != 0)
		case "<":
			return boolConst(c < 0)
		case "<=":
			return boolConst(c <= 0)
		case ">":
			return boolConst(c > 0)
		}
		return boolConst(c >= 0)
	}
	switch op {
	case "+":
		a.Add(a, b)
	case "-":
		a.Sub(a, b)
	case "*":
		a.Mul(a, b)
	case "/", "%":
		if b.Sign() == 0 {
			return none, false
		}
		if op == "/" {
			a.Quo(a, b) // toward zero
		} else {
			a.Rem(a, b)
		}
	case "&":
		a.And(a, b)
	case "|":
		a.Or(a, b)
	case "^":
		a.Xor(a, b)
	default:
		return none, false
	}
	return int128Const(a), true
}

// fits64 reports whether the value of the integer constant v of type t is one
// that a 64-bit integer type has.
func fits64(v constVal, t TypeKind) bool {
	return !is128(t) || v.hi == 0 || v.hi == -1 && v.ival < 0
}
