package main

import (
	"math"
	"math/big"
	"slices"
	"strings"
)

// half.go: the floating types of 16 bits: __fp16 and _Float16, both IEEE
// binary16, and __bf16, the upper half of a float. Which of them there are is
// one of the facts of the target.
//
// A value of one is held as a double, as a float is, and has the format of its
// type in memory, in registers of calls and in vectors only. An operation is
// done on doubles and rounded once, which gives what gcc has, whose operations
// are on floats: both have more than twice the digits. __fp16 is a storage
// format: a value of it is promoted to float, as a short is to int.

// isHalf reports whether t is one of the types.
func isHalf(t TypeKind) bool { return t == TypeFP16 || t == TypeFloat16 || t == TypeBF16 }

// halfNames has the names that they have without a declaration.
var halfNames = map[TypeKind]string{TypeFP16: "__fp16", TypeFloat16: "_Float16", TypeBF16: "__bf16"}

// halfFormat returns the number of significant bits, the least exponent e of a
// normal number 2^e, and the greatest one.
func halfFormat(t TypeKind) (digits, least, most int) {
	if t == TypeBF16 {
		return 8, -126, 127
	}
	return 11, -14, 15
}

// roundHalf rounds a finite number that is not zero to the type t, to nearest.
func roundHalf(v quad, t TypeKind) quad {
	digits, least, most := halfFormat(t)
	x := v.abs().big()
	e := x.MantExp(nil) - 1 // 2^e <= x < 2^(e+1)
	switch keep := min(digits, digits-least+e); {
	case keep < 0:
		x = new(big.Float)
	case keep == 0: // less than the least number
		if x.Cmp(new(big.Float).SetMantExp(big.NewFloat(1), e)) == 0 {
			x = new(big.Float) // half of it, to the even
		} else {
			x = new(big.Float).SetMantExp(big.NewFloat(1), e+1)
		}
	default:
		x = new(big.Float).SetMode(big.ToNearestEven).SetPrec(uint(keep)).Set(x)
	}
	r, _ := x.Float64()
	if r >= math.Ldexp(1, most+1) {
		r = math.Inf(1)
	}
	return quadOf(math.Copysign(r, sign(v.negative())))
}

// halfBits returns the representation in the type t of v, a value of it.
func halfBits(v float64, t TypeKind) uint16 {
	if t == TypeBF16 {
		b := math.Float32bits(float32(v))
		return uint16(b >> 16)
	}
	b := math.Float64bits(v)
	s := uint16(b >> 48 & 0x8000)
	switch v = math.Abs(v); {
	case v != v:
		return s | 0x7c00 | uint16(b>>42&0x3ff)
	case math.IsInf(v, 0):
		return s | 0x7c00
	case v < math.Ldexp(1, -14):
		return s | uint16(math.Ldexp(v, 24))
	}
	return s | uint16((b>>42&0x1ffff)-(1023-15)<<10)
}

// quadSticky returns a binary128 value with at most 49 digits that rounds as x
// does to a type of 16 bits: the digits beyond them only count as "not zero".
func (g *irGen) quadSticky(x IRAddr) IRAddr {
	low := g.quadBits("&", x, g.fpConst(quad{lo: ^uint64(0)}))
	some := g.widen128(g.gen128Arith("!=", TypeUint128, low, g.widen128(constAddr(0), TypeInt)), TypeInt)
	high := g.quadBits("&", x, g.fpConst(quad{hi: ^uint64(0)}))
	return g.quadBits("|", high, g.gen128Arith("<<", TypeUint128, some, constAddr(64)))
}

// typeSuffix returns the type that the suffix at the head of src gives a
// floating constant, if it is one of these types or the suffix is the target's.
func typeSuffix(src string) (kind TypeKind, length int) {
	src = strings.ToLower(src[:numberLength(src)])
	switch {
	case src == "f16" && slices.Contains(tgt.facts.halfTypes, TypeFloat16):
		return TypeFloat16, 3
	case src == "bf16" && slices.Contains(tgt.facts.halfTypes, TypeBF16):
		return TypeBF16, 4
	}
	if kind, own := tgt.facts.suffixes[src]; own {
		return kind, len(src)
	}
	return TypeVoid, 0
}

// halfMacros describe _Float16 and __bf16 as the macros of float do that type.
func halfMacros() string {
	out := ""
	if slices.Contains(tgt.facts.halfTypes, TypeFloat16) {
		out += float16Macros
	}
	if slices.Contains(tgt.facts.halfTypes, TypeBF16) {
		out += bfloat16Macros
	}
	return out
}

const float16Macros = `
#define __FLT16_MANT_DIG__ 11
#define __FLT16_DIG__ 3
#define __FLT16_MIN_EXP__ (-13)
#define __FLT16_MIN_10_EXP__ (-4)
#define __FLT16_MAX_EXP__ 16
#define __FLT16_MAX_10_EXP__ 4
#define __FLT16_DECIMAL_DIG__ 5
#define __FLT16_MAX__ 6.55040000000000000000000000000000000e+4F16
#define __FLT16_NORM_MAX__ 6.55040000000000000000000000000000000e+4F16
#define __FLT16_MIN__ 6.10351562500000000000000000000000000e-5F16
#define __FLT16_EPSILON__ 9.76562500000000000000000000000000000e-4F16
#define __FLT16_DENORM_MIN__ 5.96046447753906250000000000000000000e-8F16
#define __FLT16_HAS_DENORM__ 1
#define __FLT16_HAS_INFINITY__ 1
#define __FLT16_HAS_QUIET_NAN__ 1
#define __FLT16_IS_IEC_60559__ 1
`

const bfloat16Macros = `
#define __BFLT16_MANT_DIG__ 8
#define __BFLT16_DIG__ 2
#define __BFLT16_MIN_EXP__ (-125)
#define __BFLT16_MIN_10_EXP__ (-37)
#define __BFLT16_MAX_EXP__ 128
#define __BFLT16_MAX_10_EXP__ 38
#define __BFLT16_DECIMAL_DIG__ 4
#define __BFLT16_MAX__ 3.38953138925153547590470800371487867e+38BF16
#define __BFLT16_NORM_MAX__ 3.38953138925153547590470800371487867e+38BF16
#define __BFLT16_MIN__ 1.17549435082228750796873653722224568e-38BF16
#define __BFLT16_EPSILON__ 7.81250000000000000000000000000000000e-3BF16
#define __BFLT16_DENORM_MIN__ 9.18354961579912115600575419704879436e-41BF16
#define __BFLT16_HAS_DENORM__ 1
#define __BFLT16_HAS_INFINITY__ 1
#define __BFLT16_HAS_QUIET_NAN__ 1
#define __BFLT16_IS_IEC_60559__ 0
`
