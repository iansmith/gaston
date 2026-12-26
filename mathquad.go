package main

import (
	"math"
	"math/big"
)

// mathquad.go: mathfold.go for binary128. The rule of what is a constant is the
// same.

// exponent returns the exponent of q, neither zero nor infinite, as logb does.
func (q quad) exponent() int { return q.big().MantExp(nil) - 1 }

// roundQuad rounds r as roundTo does: to the precision of the type first, and a
// result out of the range of normal numbers has to be exact.
func roundQuad(r *big.Float) (v quad, exact, ok bool) {
	short := newBig(quadBits).Set(r)
	v, ok = quadFromBig(short)
	return v, short.Acc() == big.Exact, ok
}

// roundWhole rounds q to an integer: up, down or, if neither, to nearest, where
// halves go away from zero, or to even.
func (q quad) roundWhole(name string) quad {
	whole := q.trunc()
	if whole == q {
		return q
	}
	away := false
	half := new(big.Float).Abs(new(big.Float).Sub(q.big(), whole.big())).Cmp(big.NewFloat(0.5))
	switch name {
	case "floor":
		away = q.negative()
	case "ceil":
		away = !q.negative()
	case "round":
		away = half >= 0
	case "roundeven":
		i, _ := whole.big().Int(nil)
		away = half > 0 || half == 0 && i.Bit(0) == 1
	}
	if away {
		whole, _ = quadArith("+", whole, quadOf(1).withSign(q.negative()))
	}
	return whole.withSign(q.negative())
}

// quadNext returns the number next to a in the direction of b.
func quadNext(a, b quad) quad {
	switch {
	case a.equal(b):
		return b
	case a.isZero():
		return quad{lo: 1}.withSign(b.negative())
	case (a.cmp(b) < 0) == a.negative(): // toward zero
		if a.lo == 0 {
			a.hi--
		}
		a.lo--
	default:
		a.lo++
		if a.lo == 0 {
			a.hi++
		}
	}
	return a
}

// foldMathQuad is foldMath for binary128.
func foldMathQuad(name string, x [3]quad, count int64) (v quad, exact, ok bool) {
	a, b, c := x[0], x[1], x[2]
	none := quad{}
	nan := a.isNaN() || b.isNaN() || c.isNaN()
	finite := a.isFinite() && b.isFinite() && c.isFinite()
	switch name {
	case "floor", "ceil", "trunc", "round", "roundeven":
		if !finite {
			return a, true, true
		}
		return a.roundWhole(name), true, true
	case "copysign":
		return a.withSign(b.negative()), true, true
	case "logb":
		switch {
		case a.isZero() || nan:
			return none, false, false
		case !finite:
			return quadInf(false), true, true
		}
		return quadOf(float64(a.exponent())), true, true
	case "significand":
		if a.isZero() || !finite {
			return a, true, !nan
		}
		return roundQuad(bigShift(a.big(), -a.exponent()))
	case "nextafter":
		if nan {
			return none, false, false
		}
		v := quadNext(a, b)
		return v, true, !v.isInf() || a.isInf()
	case "pow":
		if b.isZero() && !nan {
			return quadOf(1), true, true
		}
	}
	if !finite {
		return none, false, false
	}
	fa := newBig(1000).Set(a.big())
	fb := newBig(1000).Set(b.big())
	switch name {
	case "fmod", "remainder", "drem":
		if b.isZero() {
			return none, false, false
		}
		q := new(big.Rat).Quo(a.rat(), b.rat())
		n := new(big.Int).Quo(q.Num(), q.Denom())
		if name != "fmod" {
			// To nearest, ties to even.
			rest := new(big.Rat).Sub(q, new(big.Rat).SetInt(n))
			if h := rest.Abs(rest).Cmp(big.NewRat(1, 2)); h > 0 || h == 0 && n.Bit(0) == 1 {
				n.Add(n, big.NewInt(int64(q.Sign())))
			}
		}
		r := new(big.Rat).Sub(a.rat(), new(big.Rat).Mul(new(big.Rat).SetInt(n), b.rat()))
		if r.Sign() == 0 {
			return quad{}.withSign(a.negative()), true, true
		}
		v, exact := quadFromRat(r)
		return v, exact, exact
	case "fmin", "fmax":
		order := a.cmp(b)
		if order == 0 && a.negative() != b.negative() { // zeros
			return quad{}.withSign(name == "fmin"), true, true
		}
		if (order < 0) == (name == "fmin") {
			return a, true, true
		}
		return b, true, true
	case "ldexp", "scalbn", "scalbln":
		if a.isZero() || count < -40000 || count > 40000 {
			return a, true, a.isZero()
		}
		return roundQuad(bigShift(a.big(), int(count)))
	case "fma":
		if a.isZero() || b.isZero() {
			product, _ := quadArith("*", a, b)
			v, _ := quadArith("+", product, c)
			return v, true, true
		}
		sum := new(big.Rat).Add(new(big.Rat).Mul(a.rat(), b.rat()), c.rat())
		if sum.Sign() == 0 {
			return none, true, true
		}
		return roundQuad(new(big.Float).SetPrec(quadBits).SetRat(sum))
	case "pow":
		return foldPowQuad(a, b)
	case "atan2":
		if a.isZero() {
			if b.negative() {
				v, _, ok := roundQuad(bigPi(1000))
				return v.withSign(a.negative()), false, ok
			}
			return a, true, true
		}
		if b.isZero() || a.exponent()-b.exponent() > -400 {
			return roundQuad(bigAtan2(fa, fb))
		}
		if b.negative() {
			v, _, ok := roundQuad(bigPi(1000))
			return v.withSign(a.negative()), false, ok
		}
		return roundQuad(bigDiv(fa, fb))
	case "hypot":
		sum := bigAdd(bigMul(fa, fa), bigMul(fb, fb))
		if sum.Sign() == 0 {
			return none, true, true
		}
		return roundQuad(bigSqrt(sum))
	case "fdim":
		if a.cmp(b) <= 0 {
			return none, true, true
		}
		v, exact := quadArith("-", a, b)
		return v, exact, !v.isInf()
	}
	if a.isZero() {
		switch name {
		case "exp", "exp2", "exp10", "pow10", "cos", "cosh":
			return quadOf(1), true, true
		case "log", "log2", "log10", "acosh":
			return none, false, false
		case "acos":
			return roundQuad(bigShift(bigPi(1000), -1))
		}
		return a, true, true
	}
	e := a.exponent()
	if e < -130 {
		// The next term of the series is far below the last bit.
		switch name {
		case "sin", "tan", "asin", "atan", "sinh", "tanh", "asinh", "atanh", "expm1", "log1p":
			return a, false, a.abs().cmp(fpMinNormal(TypeQuad)) >= 0
		case "cos", "cosh", "exp", "exp2", "exp10", "pow10":
			return quadOf(1), false, true
		}
	}
	prec := uint(1200)
	if name == "sin" || name == "cos" || name == "tan" {
		prec += uint(max(e, 0))
	}
	r := bigFunction(name, newBig(prec).Set(a.big()), 17000)
	if r == nil {
		return none, false, false
	}
	return roundQuad(r)
}

// foldPowQuad computes a^b, b != 0, as foldPow does.
func foldPowQuad(a, b quad) (v quad, exact, ok bool) {
	none, one := quad{}, quadOf(1)
	whole := b.isWhole()
	odd := false
	if whole {
		i, _ := b.big().Int(nil)
		odd = i.Bit(0) == 1
	}
	switch {
	case a.isZero():
		if b.negative() {
			return none, false, false
		}
		return quad{}.withSign(odd && a.negative()), true, true
	case a.negative() && !whole:
		return none, false, false
	case a.abs() == one:
		return one.withSign(a.negative() && odd), true, true
	}
	const prec = 64*quadBits + 64
	if twice, _ := quadArith("+", b, b); !whole && twice.isWhole() {
		if root := bigSqrt(newBig(prec).Set(a.big())); root.MinPrec() <= quadBits { // a may be a square
			r, _ := quadFromBig(root)
			return foldPowQuad(r, twice)
		}
	}
	size := math.Abs(b.float64())
	if whole && size <= 64 {
		p, x := bigInt(prec, 1), newBig(prec).Set(a.big())
		for range int(size) {
			p = bigMul(p, x)
		}
		if b.negative() {
			p = bigDiv(bigInt(prec, 1), p)
		}
		v, exact, ok := roundQuad(p)
		return v, exact, ok || p.MinPrec() <= 160
	}
	log := bigMul(newBig(1200).Set(b.big()), bigLog(newBig(1200).Set(a.abs().big())))
	if l, _ := log.Float64(); math.Abs(l) > 12000 {
		return none, false, false
	}
	r := bigExp(log)
	if a.negative() && odd {
		r.Neg(r)
	}
	return roundQuad(r)
}
