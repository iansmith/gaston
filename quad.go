package main

import (
	"fmt"
	"math"
	"math/big"
	"math/bits"
)

// quad.go — IEEE binary128 at translation time.
//
// A floating-point constant is a quad in the compiler whatever its type is:
// every float and every double is a binary128 number, and so is every NaN with
// its payload. A constant of type float or double is one that the type has;
// roundFP makes it so. The arithmetic of those types is Go's own on float64
// (foldFP), and that of binary128 is here, exact with one rounding to nearest.

// A quad holds the bits of a binary128: a sign, 15 bits of exponent and 112 of
// fraction. Two quads that are == have the same bits; equal compares numbers.
type quad struct{ hi, lo uint64 }

const (
	quadSign     = 1 << 63
	quadInfHi    = 0x7FFF << 48
	quadQuietBit = 1 << 47
	quadFracHi   = 1<<48 - 1

	quadBits   = 113    // of the significand
	quadBias   = 16383  // and the largest exponent
	quadMinExp = -16382 // of a normal number
)

// quadNaN is the NaN of an invalid operation.
var quadNaN = quad{hi: quadInfHi | quadQuietBit}

func quadInf(negative bool) quad { return quad{hi: quadInfHi}.withSign(negative) }

func (q quad) withSign(negative bool) quad {
	q.hi &^= quadSign
	if negative {
		q.hi |= quadSign
	}
	return q
}

func (q quad) negative() bool { return q.hi&quadSign != 0 }
func (q quad) neg() quad      { q.hi ^= quadSign; return q }
func (q quad) abs() quad      { return q.withSign(false) }
func (q quad) isZero() bool   { return q.abs() == quad{} }
func (q quad) isInf() bool    { return q.abs() == quad{hi: quadInfHi} }
func (q quad) isNaN() bool {
	a := q.abs()
	return a.hi > quadInfHi || a.hi == quadInfHi && a.lo != 0
}
func (q quad) isFinite() bool { return q.hi&quadInfHi != quadInfHi }

func (q quad) isSignaling() bool { return q.isNaN() && q.hi&quadQuietBit == 0 }

// quiet returns the quiet NaN that an operation makes of the NaN q.
func (q quad) quiet() quad { q.hi |= quadQuietBit; return q }

// quadOf returns v, with the payload of a NaN at the top of the fraction,
// where a conversion puts it. A signaling NaN stays one.
func quadOf(v float64) quad {
	b := math.Float64bits(v)
	exp, frac := int(b>>52&0x7FF), b&(1<<52-1)
	switch {
	case exp == 0x7FF:
		exp = 0x7FFF
	case exp == 0 && frac == 0:
	case exp == 0:
		s := bits.LeadingZeros64(frac) - 11
		frac = frac << s & (1<<52 - 1)
		exp = 1 - s + quadBias - 1023
	default:
		exp += quadBias - 1023
	}
	return quad{hi: b&quadSign | uint64(exp)<<48 | frac>>4, lo: frac << 60}
}

// float64 returns q rounded to the nearest double. A NaN keeps the upper part
// of its payload, and a signaling one stays one.
func (q quad) float64() float64 {
	switch {
	case q.isNaN():
		frac := (q.hi&quadFracHi)<<4 | q.lo>>60
		if frac == 0 {
			frac = 1 // a signaling NaN whose payload is all in the lower part
		}
		return math.Float64frombits(q.hi&quadSign | 0x7FF<<52 | frac)
	case q.isInf():
		return math.Inf(int(sign(q.negative())))
	case q.isZero():
		return math.Copysign(0, sign(q.negative()))
	}
	v, _ := q.big().Float64()
	return v
}

// big returns the finite number q, exactly.
func (q quad) big() *big.Float {
	m, e := q.parts()
	x := new(big.Float).SetPrec(quadBits).SetInt(m)
	x.SetMantExp(x, e)
	if q.negative() {
		x.Neg(x) // of a zero too
	}
	return x
}

// parts returns the integers with |q| = m * 2^e, for a finite number.
func (q quad) parts() (m *big.Int, e int) {
	exp, hi := int(q.hi>>48&0x7FFF), q.hi&quadFracHi
	if exp == 0 {
		exp = 1
	} else {
		hi |= 1 << 48
	}
	m = new(big.Int).SetUint64(hi)
	m.Lsh(m, 64).Or(m, new(big.Int).SetUint64(q.lo))
	return m, exp - quadBias - (quadBits - 1)
}

// rat returns the finite number q as a fraction.
func (q quad) rat() *big.Rat {
	r, _ := q.big().Rat(nil)
	return r
}

// quadRound rounds ±(m + d) * 2^e, where m is not negative and d is 0, or more
// than 0 and less than 1 if more is set, to nearest, ties to even. With more, m
// has quadBits+2 bits or more.
func quadRound(negative bool, m *big.Int, e int, more bool) (v quad, exact bool) {
	if m.Sign() == 0 && !more {
		return quad{}.withSign(negative), true
	}
	// The unit in the last place of the result is 2^ulp.
	ulp := max(e+m.BitLen()-quadBits, quadMinExp-(quadBits-1))
	exact = !more
	if drop := ulp - e; drop > 0 {
		half := new(big.Int).Lsh(big.NewInt(1), uint(drop-1))
		rest := new(big.Int).And(m, new(big.Int).Sub(new(big.Int).Lsh(half, 1), big.NewInt(1)))
		exact = exact && rest.Sign() == 0
		m = new(big.Int).Rsh(m, uint(drop))
		if c := rest.Cmp(half); c > 0 || c == 0 && (more || m.Bit(0) == 1) {
			m.Add(m, big.NewInt(1))
		}
	} else {
		m = new(big.Int).Lsh(m, uint(-drop))
	}
	// m has at most quadBits bits, or is 2^quadBits. Added to the exponent, its
	// leading bit carries into it, as does what the rounding carried.
	biased := ulp + (quadBits - 1) + quadBias - 1
	if m.BitLen() > quadBits {
		m.Rsh(m, 1)
		biased++
	}
	if biased+int(m.Bit(quadBits-1)) >= 0x7FFF {
		return quadInf(negative), false
	}
	v.lo = new(big.Int).And(m, new(big.Int).SetUint64(math.MaxUint64)).Uint64()
	v.hi = uint64(biased)<<48 + new(big.Int).Rsh(m, 64).Uint64()
	return v.withSign(negative), exact
}

// quadFromBig rounds x to nearest.
func quadFromBig(x *big.Float) (v quad, exact bool) {
	if x.IsInf() {
		return quadInf(x.Signbit()), true
	}
	if x.Sign() == 0 {
		return quad{}.withSign(x.Signbit()), true
	}
	m := new(big.Float)
	e := x.MantExp(m)
	prec := int(x.MinPrec())
	i, _ := m.SetMantExp(m, prec).Int(nil)
	return quadRound(x.Signbit(), i.Abs(i), e-prec, false)
}

// quadFromRat rounds x to nearest. A zero is positive.
func quadFromRat(x *big.Rat) (v quad, exact bool) {
	num := new(big.Int).Abs(x.Num())
	shift := max(quadBits+2-(num.BitLen()-x.Denom().BitLen()), 0)
	q, r := new(big.Int).QuoRem(num.Lsh(num, uint(shift)), x.Denom(), new(big.Int))
	return quadRound(x.Sign() < 0, q, -shift, r.Sign() != 0)
}

func quadFromInt(x *big.Int) quad {
	v, _ := quadRound(x.Sign() < 0, new(big.Int).Abs(x), 0, false)
	return v
}

// maxQuadExponent bounds the decimal and binary exponents that parseQuad
// computes with; beyond them, and the digits, every number is out of range.
const maxQuadExponent = 20000

// parseQuad returns the value of the floating constant text, without suffix,
// rounded once.
func parseQuad(text string) (v quad, exact bool, err error) {
	digits, exponent, ok := cutExponent(text)
	if ok && len(exponent) > 0 {
		e := new(big.Int)
		if _, ok := e.SetString(exponent, 10); !ok {
			return quad{}, false, fmt.Errorf("invalid exponent")
		}
		if limit := int64(maxQuadExponent + 4*len(digits)); !e.IsInt64() || e.Int64() > limit || e.Int64() < -limit {
			x, ok := new(big.Rat).SetString(digits + exponentOf(digits, "0"))
			switch {
			case !ok:
				return quad{}, false, fmt.Errorf("invalid digits")
			case x.Sign() == 0:
				return quad{}, true, nil
			case e.Sign() > 0:
				return quadInf(false), false, nil
			}
			return quad{}, false, nil
		}
	}
	x, ok := new(big.Rat).SetString(text)
	if !ok {
		return quad{}, false, fmt.Errorf("invalid number")
	}
	v, exact = quadFromRat(x)
	return v, exact, nil
}

func isHexNumber(s string) bool { return len(s) > 1 && s[0] == '0' && s[1]|0x20 == 'x' }

// cutExponent splits a floating constant at its exponent.
func cutExponent(text string) (digits, exponent string, ok bool) {
	letter := byte('e')
	if isHexNumber(text) {
		letter = 'p'
	}
	for i := range len(text) {
		if text[i]|0x20 == letter {
			return text[:i], text[i+1:], true
		}
	}
	return text, "", false
}

func exponentOf(digits, exponent string) string {
	if isHexNumber(digits) {
		return "p" + exponent
	}
	return "e" + exponent
}

// cmp compares two numbers, neither of them a NaN.
func (q quad) cmp(r quad) int {
	key := func(q quad) (int64, uint64) { // orders as the numbers do
		if q.negative() {
			hi, lo, borrow := int64(0), uint64(0), uint64(0)
			lo, borrow = bits.Sub64(0, q.lo, 0)
			h, _ := bits.Sub64(0, q.abs().hi, borrow)
			hi = int64(h)
			return hi, lo
		}
		return int64(q.hi), q.lo
	}
	ah, al := key(q)
	bh, bl := key(r)
	switch {
	case ah < bh || ah == bh && al < bl:
		return -1
	case ah == bh && al == bl:
		return 0
	}
	return 1
}

// equal reports whether q and r are the same number.
func (q quad) equal(r quad) bool { return !q.isNaN() && !r.isNaN() && q.cmp(r) == 0 }

// quadArith computes "a op b" of two numbers that are no NaNs, op one of
// + - * /. The result of an invalid operation is quadNaN.
func quadArith(op string, a, b quad) (v quad, exact bool) {
	negative := a.negative() != b.negative()
	switch op {
	case "-":
		return quadArith("+", a, b.neg())
	case "+":
		switch {
		case a.isInf() && b.isInf() && negative:
			return quadNaN, true
		case a.isInf():
			return a, true
		case b.isInf():
			return b, true
		case a.isZero() && b.isZero():
			return quad{}.withSign(a.negative() && b.negative()), true
		}
		return quadFromRat(new(big.Rat).Add(a.rat(), b.rat())) // what cancels is +0
	case "*":
		switch {
		case a.isInf() && b.isZero() || a.isZero() && b.isInf():
			return quadNaN, true
		case a.isInf() || b.isInf():
			return quadInf(negative), true
		case a.isZero() || b.isZero():
			return quad{}.withSign(negative), true
		}
		return quadFromRat(new(big.Rat).Mul(a.rat(), b.rat()))
	case "/":
		switch {
		case a.isInf() && b.isInf() || a.isZero() && b.isZero():
			return quadNaN, true
		case a.isInf() || b.isZero():
			return quadInf(negative), true
		case a.isZero() || b.isInf():
			return quad{}.withSign(negative), true
		}
		return quadFromRat(new(big.Rat).Quo(a.rat(), b.rat()))
	}
	panic("quad: operator " + op)
}

// isWhole reports whether the finite number q is an integer.
func (q quad) isWhole() bool { return q.isZero() || q.big().IsInt() }

// trunc returns q without its fraction.
func (q quad) trunc() quad {
	if !q.isFinite() || q.isZero() {
		return q
	}
	i, _ := q.big().Int(nil)
	return quadFromInt(i).withSign(q.negative())
}

func (q quad) String() string {
	if !q.isFinite() || roundFP(q, TypeDouble) == q {
		return fmt.Sprintf("%g", q.float64())
	}
	return q.big().Text('g', 36)
}
