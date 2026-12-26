package main

import (
	"math"
	"math/big"
)

// bigmath.go: the elementary functions with as many bits as it takes to round
// the result to the nearest double or float, for mathfold.go. An argument is
// exact; a result has an error below 2^-300 of its size, much less than the
// distance to the midpoint of two doubles in any case that is not exact.

// workBits returns the precision for an argument x: the identities below lose
// as many bits as the exponent of a small argument has, and the reduction of a
// large one as many as that of the argument.
func workBits(x float64) uint {
	_, e := math.Frexp(x)
	return uint(400 + 3*max(e, -e))
}

func bigInt(prec uint, n int64) *big.Float { return newBig(prec).SetInt64(n) }

func newBig(prec uint) *big.Float { return new(big.Float).SetPrec(prec) }

// toBig returns x, exactly.
func toBig(prec uint, x float64) *big.Float { return newBig(max(prec, 64)).SetFloat64(x) }

func bigAdd(x, y *big.Float) *big.Float { return newBig(x.Prec()).Add(x, y) }
func bigSub(x, y *big.Float) *big.Float { return newBig(x.Prec()).Sub(x, y) }
func bigMul(x, y *big.Float) *big.Float { return newBig(x.Prec()).Mul(x, y) }
func bigDiv(x, y *big.Float) *big.Float { return newBig(x.Prec()).Quo(x, y) }
func bigSqrt(x *big.Float) *big.Float   { return newBig(x.Prec()).Sqrt(x) }

// bigShift returns x * 2^n.
func bigShift(x *big.Float, n int) *big.Float { return newBig(x.Prec()).SetMantExp(x, n) }

// negligible reports whether adding term does not change sum.
func negligible(term, sum *big.Float) bool {
	return term.Sign() == 0 || sum.Sign() != 0 && term.MantExp(nil) < sum.MantExp(nil)-int(sum.Prec())-2
}

// oddSeries returns z + s*z^3/3 + z^5/5 + s*z^7/7...: atanh for s = 1, and atan
// for s = -1. z is small.
func oddSeries(z *big.Float, s int64) *big.Float {
	sum, power := newBig(z.Prec()).Set(z), z
	square := bigMul(bigMul(z, z), bigInt(z.Prec(), s))
	for n := int64(3); ; n += 2 {
		power = bigMul(power, square)
		term := bigDiv(power, bigInt(z.Prec(), n))
		if negligible(term, sum) {
			return sum
		}
		sum = bigAdd(sum, term)
	}
}

var piCache, ln2Cache *big.Float

func bigPi(prec uint) *big.Float {
	if piCache == nil || piCache.Prec() < prec {
		// Machin: pi/4 = 4 atan(1/5) - atan(1/239)
		one := bigInt(prec, 1)
		a := oddSeries(bigDiv(one, bigInt(prec, 5)), -1)
		b := oddSeries(bigDiv(one, bigInt(prec, 239)), -1)
		piCache = bigShift(bigSub(bigShift(a, 2), b), 2)
	}
	return newBig(prec).Set(piCache)
}

func bigLn2(prec uint) *big.Float {
	if ln2Cache == nil || ln2Cache.Prec() < prec {
		ln2Cache = bigShift(oddSeries(bigDiv(bigInt(prec, 1), bigInt(prec, 3)), 1), 1)
	}
	return newBig(prec).Set(ln2Cache)
}

// bigLog returns the natural logarithm of x > 0.
func bigLog(x *big.Float) *big.Float {
	m := newBig(x.Prec())
	e := x.MantExp(m)
	if m.Cmp(big.NewFloat(0.7)) < 0 {
		m, e = bigShift(m, 1), e-1
	}
	one := bigInt(x.Prec(), 1)
	ln := bigShift(oddSeries(bigDiv(bigSub(m, one), bigAdd(m, one)), 1), 1)
	return bigAdd(ln, bigMul(bigInt(x.Prec(), int64(e)), bigLn2(x.Prec())))
}

// bigExpm1 returns e^x - 1, with full precision for a small x.
func bigExpm1(x *big.Float) *big.Float {
	prec := x.Prec()
	if x.Sign() == 0 {
		return x
	}
	if x.MantExp(nil) > -4 {
		return bigSub(bigExp(x), bigInt(prec, 1))
	}
	sum, term := newBig(prec).Set(x), x
	for n := int64(2); ; n++ {
		term = bigDiv(bigMul(term, x), bigInt(prec, n))
		if negligible(term, sum) {
			return sum
		}
		sum = bigAdd(sum, term)
	}
}

// bigExp returns e^x. The caller has seen to it that x is not large.
func bigExp(x *big.Float) *big.Float {
	prec := x.Prec()
	q := bigDiv(x, bigLn2(prec))
	k, _ := bigAdd(q, big.NewFloat(math.Copysign(0.5, float64(q.Sign())))).Int64()
	r := bigSub(x, bigMul(bigInt(prec, k), bigLn2(prec)))
	const halvings = 8
	r = bigShift(r, -halvings)
	one := bigInt(prec, 1)
	e := bigAdd(bigExpm1(r), one)
	for range halvings {
		e = bigMul(e, e)
	}
	return bigShift(e, int(k))
}

// bigSinCos returns the sine and the cosine of x.
func bigSinCos(x *big.Float) (sin, cos *big.Float) {
	prec := x.Prec()
	half := bigShift(bigPi(prec), -1)
	q, _ := bigAdd(bigDiv(x, half), big.NewFloat(math.Copysign(0.5, float64(x.Sign())))).Int(nil)
	r := bigSub(x, bigMul(newBig(prec).SetInt(q), half))
	series := func(sum *big.Float, n int64) *big.Float {
		term, square := sum, bigMul(r, r)
		square.Neg(square)
		for ; ; n += 2 {
			term = bigDiv(bigMul(term, square), bigInt(prec, n*(n+1)))
			if negligible(term, sum) {
				return sum
			}
			sum = bigAdd(sum, term)
		}
	}
	sin, cos = series(newBig(prec).Set(r), 2), series(bigInt(prec, 1), 1)
	quadrant := new(big.Int).And(q, big.NewInt(3)).Int64()
	if quadrant&1 != 0 {
		sin, cos = cos, newBig(prec).Neg(sin)
	}
	if quadrant&2 != 0 {
		sin.Neg(sin)
		cos.Neg(cos)
	}
	return sin, cos
}

// bigAtan returns the arc tangent of x.
func bigAtan(x *big.Float) *big.Float {
	one := bigInt(x.Prec(), 1)
	halvings := 0
	for ; x.MantExp(nil) > -4; halvings++ {
		// atan x = 2 atan (x / (1 + sqrt(1 + x^2)))
		x = bigDiv(x, bigAdd(one, bigSqrt(bigAdd(one, bigMul(x, x)))))
	}
	return bigShift(oddSeries(x, -1), halvings)
}

// bigAtan2 returns the angle of the point (x, y), which is not on the x axis.
func bigAtan2(y, x *big.Float) *big.Float {
	prec := y.Prec()
	if x.Sign() == 0 {
		half := bigShift(bigPi(prec), -1)
		if y.Sign() < 0 {
			half.Neg(half)
		}
		return half
	}
	a := bigAtan(bigDiv(y, x))
	if x.Sign() < 0 {
		pi := bigPi(prec)
		if y.Sign() < 0 {
			pi.Neg(pi)
		}
		a = bigAdd(a, pi)
	}
	return a
}

// bigCbrt returns the cube root of x != 0.
func bigCbrt(x *big.Float) *big.Float {
	prec := x.Prec()
	e := x.MantExp(nil)
	r := bigShift(bigInt(prec, int64(x.Sign())), e/3)
	for range 200 { // Newton
		next := bigDiv(bigAdd(bigShift(r, 1), bigDiv(x, bigMul(r, r))), bigInt(prec, 3))
		if negligible(bigShift(bigSub(next, r), -8), r) {
			return next
		}
		r = next
	}
	return r
}
