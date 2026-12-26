package main

import "math/big"

// complexfold.go — the arithmetic of constant expressions in the initializers
// of objects with static storage duration, which have no run time (fpconst.go).
//
// It is gcc's arithmetic for them, so that an object has the bits that gcc gives
// it. The parts of a sum, and of a product or quotient with a real operand, are
// computed by foldFP. A product and a quotient of two complex constants gcc
// folds with the MPC library, which rounds each part of the exact result
// correctly, where the run time has the rounding errors of libgcc's __muldc3
// and __divdc3 (complexrt.go). For infinities, NaNs and zeros MPC has rules of
// its own that give other results than Annex G's algorithm; they are written
// out here from mul.c and div.c of MPC 1.3.1, the version gcc 13 uses.
//
// TestComplexFold compares with gcc over a table of operands.

// sgn is MPC's MPFR_SIGNBIT: -1 if the sign bit of v is set, else 1. A NaN is
// positive, as the one is that gcc hands to MPC.
func sgn(v quad) int {
	if v.negative() && !v.isNaN() {
		return -1
	}
	return 1
}

// sgn0 is MPC's MPC_MPFR_SIGN: 0 for a zero, else sgn.
func sgn0(v quad) int {
	if v.isZero() {
		return 0
	}
	return sgn(v)
}

// infOrNaN returns the infinity with the sign of s, or a NaN if s is 0.
func infOrNaN(s int) quad {
	if s == 0 {
		return quadNaN
	}
	return quadInf(s < 0)
}

func (o constOperand) isInf() bool    { return o.re.isInf() || o.im.isInf() }
func (o constOperand) isFinite() bool { return o.re.isFinite() && o.im.isFinite() }

func ratOf(v quad) *big.Rat { return v.rat() }

func ratMul(x, y quad) *big.Rat { return new(big.Rat).Mul(ratOf(x), ratOf(y)) }

// roundRat rounds the exact value q to the floating type kind as gcc does a
// result of MPC: to the precision of the type first, with any exponent, and
// then to the type. A zero is negative if negZero is set.
func roundRat(q *big.Rat, kind TypeKind, negZero bool) quad {
	if q.Sign() == 0 {
		return quad{}.withSign(negZero)
	}
	if kind == TypeQuad {
		x := new(big.Float).SetPrec(quadBits).SetRat(q)
		v, _ := quadFromBig(x)
		return v
	}
	x := new(big.Float).SetPrec(uint(fpPrecision(kind))).SetMode(big.ToNearestEven).SetRat(q)
	if kind == TypeFloat {
		v, _ := x.Float32()
		return quadOf(float64(v))
	}
	v, _ := x.Float64()
	return quadOf(v)
}

// mpcMul is mpc_mul: the product of two complex constants.
func mpcMul(kind TypeKind, b, c constOperand) (re, im quad) {
	switch {
	case b.isInf():
		return mpcMulInfinite(b, c)
	case c.isInf():
		return mpcMulInfinite(c, b)
	case b.re.isNaN() || b.im.isNaN() || c.re.isNaN() || c.im.isNaN():
		return quadNaN, quadNaN
	case b.im.isZero():
		return mpcMulReal(kind, c, b)
	case c.im.isZero():
		return mpcMulReal(kind, b, c)
	case b.re.isZero():
		return mpcMulImag(kind, c, b)
	case c.re.isZero():
		return mpcMulImag(kind, b, c)
	}
	// No part is zero. A part of the product that cancels is +0.
	x := new(big.Rat).Sub(ratMul(b.re, c.re), ratMul(b.im, c.im))
	y := new(big.Rat).Add(ratMul(b.re, c.im), ratMul(b.im, c.re))
	return roundRat(x, kind, false), roundRat(y, kind, false)
}

// mpcMulInfinite is MPC's mul_infinite: x*y where a part of x is infinite.
func mpcMulInfinite(x, y constOperand) (re, im quad) {
	xrs, xis, yrs, yis := sgn(x.re), sgn(x.im), sgn(y.re), sgn(y.im)
	inf := func(v quad) bool { return v.isInf() }
	// The signs of the parts, 0 for a NaN.
	var u, v int
	pick := func(nan bool, s int) int {
		if nan {
			return 0
		}
		return s
	}
	switch {
	case x.re.isNaN() || x.im.isNaN() || y.re.isNaN() || y.im.isNaN():
	case inf(x.re):
		u = pick(y.re.isZero() || inf(x.im) && y.im.isZero() || x.im.isZero() && inf(y.im) ||
			(inf(x.im) || inf(y.im)) && xrs*yrs == xis*yis, xrs*yrs)
		// MPC tests the imaginary part of x twice here, and so not that of y.
		v = pick(y.im.isZero() || inf(x.im) && y.re.isZero() || x.im.isZero() && inf(y.re) ||
			inf(x.im) && xrs*yis != xis*yrs, xrs*yis)
	default:
		u = pick(y.im.isZero() || x.re.isZero() && inf(y.re) || inf(y.re) && xrs*yrs == xis*yis, -xis*yis)
		v = pick(y.re.isZero() || x.re.isZero() && inf(y.im) || inf(y.im) && xrs*yis != xis*yrs, xis*yrs)
	}
	if u == 0 && v == 0 {
		// Both parts are NaNs: the infinity of Annex G.5.1.
		one := func(set bool) int {
			if set {
				return 1
			}
			return 0
		}
		xr, xi := one(inf(x.re)), one(inf(x.im))
		yr, yi := one(!y.re.isZero() && !y.re.isNaN()), one(!y.im.isZero() && !y.im.isNaN())
		if y.isInf() {
			yr, yi = one(inf(y.re)), one(inf(y.im))
		}
		u = xrs*xr*yrs*yr - xis*xi*yis*yi
		v = xrs*xr*yis*yi + xis*xi*yrs*yr
	}
	return infOrNaN(u), infOrNaN(v)
}

// mpcMulReal is MPC's mul_real: x*y where the imaginary part of y is zero.
func mpcMulReal(kind TypeKind, x, y constOperand) (re, im quad) {
	xrs, xis, yrs, yis := sgn(x.re), sgn(x.im), sgn(y.re), sgn(y.im)
	return roundRat(ratMul(x.re, y.re), kind, xrs != yrs && xis == yis),
		roundRat(ratMul(x.im, y.re), kind, xrs != yis && xis != yrs)
}

// mpcMulImag is MPC's mul_imag: x*y where the real part of y is zero and
// neither imaginary part is.
func mpcMulImag(kind TypeKind, x, y constOperand) (re, im quad) {
	xrs, xis, yrs, yis := sgn(x.re), sgn(x.im), sgn(y.re), sgn(y.im)
	return roundRat(new(big.Rat).Neg(ratMul(x.im, y.im)), kind, false),
		roundRat(ratMul(x.re, y.im), kind, yrs != xis && yis != xrs)
}

// mpcDiv is mpc_div: the quotient z/w of two complex constants.
func mpcDiv(kind TypeKind, z, w constOperand) (re, im quad) {
	add := func(x, y quad) quad { v, _ := quadArith("+", x, y); return v }
	mul := func(x, y quad) quad { v, _ := quadArith("*", x, y); return v }
	zrs, zis, wrs, wis := sgn(z.re), sgn(z.im), sgn(w.re), sgn(w.im)
	switch {
	case w.re.isZero() && w.im.isZero():
		// mpc_div_zero: an infinity with the sign of the real part of w, times z.
		part := func(v quad) quad {
			if v.isZero() || v.isNaN() {
				return quadNaN
			}
			return quadInf(wrs*sgn(v) < 0)
		}
		return part(z.re), part(z.im)

	case z.isInf() && w.isFinite():
		// mpc_div_inf_fin.
		var a, b, x, y int
		if z.re.isInf() {
			a = zrs
		}
		if z.im.isInf() {
			b = zis
		}
		if a == 0 || b == 0 {
			x = a*sgn0(w.re) + b*sgn0(w.im)
			y = b*sgn0(w.re) - a*sgn0(w.im)
		} else {
			sum, diff := sgn0(add(w.re, w.im)), sgn0(add(w.re, w.im.neg()))
			switch {
			case a == 1 && b == 1:
				x, y = sum, diff
			case a == 1:
				x, y = diff, -sum
			case b == 1:
				x, y = -diff, sum
			default:
				x, y = -sum, -diff
			}
		}
		return infOrNaN(x), infOrNaN(y)

	case z.isFinite() && w.isInf():
		// mpc_div_fin_inf: zeros, with the signs of z times the conjugate of w
		// after its infinite parts were made 1 and the others 0.
		unit := func(v quad) quad {
			if v.isInf() {
				return quadOf(float64(sgn(v)))
			}
			return quad{}.withSign(sgn(v) < 0)
		}
		c, d := unit(w.re), unit(w.im)
		x := add(mul(z.re, c), mul(z.im, d))
		y := add(mul(z.im, c), mul(z.re, d).neg())
		return quad{}.withSign(x.negative()), quad{}.withSign(y.negative())

	case !z.isFinite() || !w.isFinite():
		return quadNaN, quadNaN

	case w.im.isZero():
		// mpc_div_real.
		wr := ratOf(w.re)
		return roundRat(new(big.Rat).Quo(ratOf(z.re), wr), kind, zrs != wrs && zis != wis),
			roundRat(new(big.Rat).Quo(ratOf(z.im), wr), kind, zis != wrs && zrs == wis)

	case w.re.isZero():
		// mpc_div_imag.
		wi := ratOf(w.im)
		return roundRat(new(big.Rat).Quo(ratOf(z.im), wi), kind, zrs != wrs && zis != wis),
			roundRat(new(big.Rat).Quo(ratOf(z.re), new(big.Rat).Neg(wi)), kind, zis != wrs && zrs == wis)
	}
	// Neither part of w is zero: z times the conjugate of w, by mpc_mul, over
	// the norm of w. A part of the product that is zero keeps its sign.
	negRe, negIm := false, false
	if z.re.isZero() && z.im.isZero() {
		// mul_real(conj(w), z)
		negRe = wrs != zrs && -wis == zis
		negIm = wrs != zis && -wis != zrs
	}
	norm := new(big.Rat).Add(ratMul(w.re, w.re), ratMul(w.im, w.im))
	x := new(big.Rat).Add(ratMul(z.re, w.re), ratMul(z.im, w.im))
	y := new(big.Rat).Sub(ratMul(z.im, w.re), ratMul(z.re, w.im))
	return roundRat(x.Quo(x, norm), kind, negRe), roundRat(y.Quo(y, norm), kind, negIm)
}
