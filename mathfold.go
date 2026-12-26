package main

import (
	"math"
	"math/big"
	"strings"
)

// mathfold.go: calls of math functions with constant arguments, which GCC
// computes in the initializer of a static object and wherever else it wants a
// constant: "static double r = __builtin_sqrt(2);", and "sqrt(2)" if the
// program has declared the library's function. As GCC has it from MPFR, the
// result is the exact one rounded to nearest. What would set errno or raise
// overflow, underflow or division by zero is no constant.
//
// The error, gamma and Bessel functions are left out.

// mathArgs has the arguments of the functions that are folded: "f" for a value
// of the function's floating type, "i" for an integer. The type is double, or
// that of the suffix f or l.
var mathArgs = map[string]string{
	"sqrt": "f", "cbrt": "f", "exp": "f", "exp2": "f", "exp10": "f", "pow10": "f", "expm1": "f",
	"log": "f", "log2": "f", "log10": "f", "log1p": "f",
	"sin": "f", "cos": "f", "tan": "f", "asin": "f", "acos": "f", "atan": "f",
	"sinh": "f", "cosh": "f", "tanh": "f", "asinh": "f", "acosh": "f", "atanh": "f",
	"floor": "f", "ceil": "f", "trunc": "f", "round": "f", "roundeven": "f", "logb": "f", "significand": "f", "ilogb": "f",
	"pow": "ff", "atan2": "ff", "hypot": "ff", "fmod": "ff", "remainder": "ff", "drem": "ff",
	"fmin": "ff", "fmax": "ff", "fdim": "ff", "copysign": "ff", "nextafter": "ff",
	"ldexp": "fi", "scalbn": "fi", "scalbln": "fi", "fma": "fff",
}

// mathFunction splits the name of a function without __builtin_ into that of
// mathArgs and the type it has; integer tells of one of mathRounded.
func mathFunction(name string) (base string, t TypeKind, integer bool) {
	for _, suffix := range []string{"", "f", "l"} {
		short, ok := strings.CutSuffix(name, suffix)
		if !ok {
			continue
		}
		t, _ := fpBuiltinType(suffix)
		if mathArgs[short] != "" {
			return short, t, false
		}
		if short == "lround" || short == "llround" {
			return "round", t, true
		}
	}
	return "", 0, false
}

// evalMathBuiltin evaluates the call n of a math function.
func (st *symTable) evalMathBuiltin(n *Node) (constVal, bool) {
	none := constVal{}
	name, builtin := strings.CutPrefix(n.Name, builtinPrefix)
	base, t, integer := mathFunction(name)
	args := mathArgs[base]
	if base == "" || len(n.Children) != len(args) {
		return none, false
	}
	var x [3]quad
	var count int64
	rounded := false
	for i, c := range n.Children {
		v, ok := st.evalConst(c)
		if !ok || v.cplx || v.isAddr() || !isIntegerType(c.Type) && !isFPType(c.Type) {
			return none, false
		}
		if args[i] == 'i' {
			v, ok = v.convert(c.Type, TypeLong)
			count = v.ival
		} else {
			v, ok = v.convert(c.Type, t)
			x[i], rounded = v.fval, rounded || v.rounded
		}
		if !ok {
			return none, false
		}
	}
	if !builtin && !st.libraryCall(name) {
		return none, false
	}
	if base == "ilogb" {
		if x[0].isZero() || !x[0].isFinite() {
			return none, false
		}
		return constVal{ival: int64(x[0].exponent())}, true
	}
	var r quad
	var exact, ok bool
	if t == TypeQuad {
		r, exact, ok = foldMathQuad(base, x, count)
	} else {
		var v float64
		v, exact, ok = foldMath(base, [3]float64{x[0].float64(), x[1].float64(), x[2].float64()}, count, uint(fpPrecision(t)))
		r = quadOf(v)
	}
	if !ok {
		return none, false
	}
	if !integer {
		return constVal{isFP: true, fval: r, rounded: t == TypeLongDouble && (rounded || !exact)}, true
	}
	to := n.Type
	if !fitsInteger(r, to) {
		return none, false
	}
	return constVal{ival: fpToIntConst(r, to)}, true
}

// foldMath computes the function name of mathArgs, its value rounded to a
// floating type with that many bits. exact tells that nothing was rounded. ok
// is false for what GCC leaves to the running program.
func foldMath(name string, x [3]float64, count int64, bits uint) (v float64, exact, ok bool) {
	a, b := x[0], x[1]
	inf := math.IsInf(a, 0) || math.IsInf(b, 0) || math.IsInf(x[2], 0)
	nan := math.IsNaN(a) || math.IsNaN(b) || math.IsNaN(x[2])
	// Those that take any argument, and are exact.
	switch name {
	case "floor":
		return math.Floor(a), true, true
	case "ceil":
		return math.Ceil(a), true, true
	case "trunc":
		return math.Trunc(a), true, true
	case "round":
		return math.Round(a), true, true
	case "roundeven":
		return math.RoundToEven(a), true, true
	case "copysign":
		return math.Copysign(a, b), true, true
	case "logb":
		if a == 0 || nan {
			return 0, false, false
		}
		return math.Logb(a), true, true
	case "significand":
		if a == 0 || inf || nan {
			return a, true, !nan
		}
		m, _ := math.Frexp(a)
		return 2 * m, true, true
	case "nextafter":
		return foldNextAfter(a, b, bits)
	case "pow":
		if b == 0 && !nan {
			return 1, true, true
		}
	}
	if inf || nan {
		return 0, false, false
	}
	switch name {
	case "fmod":
		return math.Mod(a, b), true, b != 0
	case "remainder", "drem":
		return math.Remainder(a, b), true, b != 0
	case "fmin":
		return math.Min(a, b), true, true
	case "fmax":
		return math.Max(a, b), true, true
	case "ldexp", "scalbn", "scalbln":
		if a == 0 || count < -3000 || count > 3000 {
			return a, true, a == 0
		}
		return roundTo(bigShift(toBig(64, a), int(count)), bits)
	case "fma":
		if a == 0 || b == 0 || x[2] == 0 && a*b == 0 {
			return a*b + x[2], true, a == 0 || b == 0
		}
		const all = 4400 // from the largest double squared to the least
		sum := bigAdd(bigMul(toBig(all, a), toBig(all, b)), toBig(all, x[2]))
		return roundTo(sum, bits)
	case "pow":
		return foldPow(a, b, bits)
	case "atan2":
		if b == 0 && a == 0 || a == 0 {
			if math.Signbit(b) {
				v, _, ok := roundTo(bigPi(400), bits)
				return math.Copysign(v, a), false, ok
			}
			return a, true, true
		}
		prec := max(workBits(a), workBits(b))
		return roundTo(bigAtan2(toBig(prec, a), toBig(prec, b)), bits)
	case "hypot":
		const all = 4400
		return roundTo(bigSqrt(bigAdd(bigMul(toBig(all, a), toBig(all, a)), bigMul(toBig(all, b), toBig(all, b)))), bits)
	case "fdim":
		if a <= b {
			return 0, true, true
		}
		return roundTo(bigSub(toBig(2200, a), toBig(2200, b)), bits)
	}
	if a == 0 {
		// The odd ones keep the sign.
		switch name {
		case "exp", "exp2", "exp10", "pow10", "cos", "cosh":
			return 1, true, true
		case "log", "log2", "log10", "acosh":
			return 0, false, false
		case "acos":
			return roundTo(bigShift(bigPi(400), -1), bits)
		}
		return a, true, true
	}
	r := bigFunction(name, toBig(workBits(a), a), 1100)
	if r == nil {
		return 0, false, false
	}
	return roundTo(r, bits)
}

// roundTo rounds r to that many bits. A result that has no room for them, as
// it is too large or subnormal, is no constant for GCC unless it is exact.
func roundTo(r *big.Float, bits uint) (v float64, exact, ok bool) {
	short := newBig(bits).Set(r)
	if bits == 24 {
		f, acc := short.Float32()
		return float64(f), short.Acc() == big.Exact, acc == big.Exact
	}
	v, acc := short.Float64()
	return v, short.Acc() == big.Exact, acc == big.Exact
}

func foldNextAfter(a, b float64, bits uint) (v float64, exact, ok bool) {
	if math.IsNaN(a) || math.IsNaN(b) {
		return 0, false, false
	}
	if bits == 24 {
		v = float64(math.Nextafter32(float32(a), float32(b)))
	} else {
		v = math.Nextafter(a, b)
	}
	if a == b {
		v = b
	}
	return v, true, !math.IsInf(v, 0) || math.IsInf(a, 0)
}

// foldPow computes a^b, b != 0. Where the result may be as long as to lie in
// the middle of two others, it is computed with all its bits.
func foldPow(a, b float64, bits uint) (v float64, exact, ok bool) {
	whole := b == math.Trunc(b)
	odd := whole && math.Abs(b) < 1<<53 && math.Mod(b, 2) != 0
	switch {
	case a == 0:
		if b < 0 {
			return 0, false, false
		}
		if odd {
			return a, true, true
		}
		return 0, true, true
	case a < 0 && !whole:
		return 0, false, false
	case math.Abs(a) == 1:
		if a < 0 && odd {
			return -1, true, true
		}
		return 1, true, true
	}
	if twice := 2 * b; !whole && twice == math.Trunc(twice) {
		// a may be a square.
		if root := bigSqrt(toBig(600, a)); root.MinPrec() <= 53 {
			f, _ := root.Float64()
			return foldPow(f, twice, bits)
		}
	}
	if whole && math.Abs(b) <= 64 {
		p, x := bigInt(64*53+64, 1), toBig(64*53+64, a)
		for range int(math.Abs(b)) {
			p = bigMul(p, x)
		}
		if b < 0 {
			p = bigDiv(bigInt(p.Prec(), 1), p)
		}
		v, exact, ok := roundTo(p, bits)
		// GCC multiplies here too, with 160 bits, and if they are enough it
		// takes the infinity or zero that the result becomes.
		return v, exact, ok || p.MinPrec() <= 160
	}
	if math.Abs(math.Log2(math.Abs(a))*b) > 1200 {
		return 0, false, false // it overflows or underflows
	}
	// The logarithm of a number near 1 is as small as that is near.
	near := math.Abs(math.Abs(a) - 1)
	prec := workBits(b) + workBits(math.Max(near, 0x1p-60)) + 64
	r := bigExp(bigMul(toBig(prec, b), bigLog(toBig(prec, math.Abs(a)))))
	if a < 0 && odd {
		r.Neg(r)
	}
	return roundTo(r, bits)
}

// bigFunction computes a function of one argument, finite and not 0. It returns
// nil where the function has no finite value, and where the argument is so
// large, above limit, that the exponential of it is out of any range.
func bigFunction(name string, x *big.Float, limit float64) *big.Float {
	prec, one := x.Prec(), bigInt(x.Prec(), 1)
	magnitude := new(big.Float).Abs(x)
	size, _ := magnitude.Float64()
	unit := magnitude.Cmp(one) // of |x| to 1
	negative := x.Sign() < 0
	switch name {
	case "sqrt":
		if negative {
			return nil
		}
		return bigSqrt(x)
	case "cbrt":
		return bigCbrt(x)
	case "log", "log2", "log10":
		if negative {
			return nil
		}
		if unit == 0 {
			return newBig(prec)
		}
		ln := bigLog(x)
		switch name {
		case "log2":
			return bigDiv(ln, bigLn2(prec))
		case "log10":
			return bigDiv(ln, bigLog(bigInt(prec, 10)))
		}
		return ln
	case "log1p":
		if negative && unit >= 0 {
			return nil
		}
		return bigLog(bigAdd(one, x))
	case "sin", "cos", "tan":
		sin, cos := bigSinCos(x)
		switch name {
		case "sin":
			return sin
		case "cos":
			return cos
		}
		return bigDiv(sin, cos)
	case "atan":
		return bigAtan(x)
	case "asin", "acos":
		if unit > 0 {
			return nil
		}
		other := bigSqrt(bigSub(one, bigMul(x, x)))
		if name == "asin" {
			return bigAtan2(x, other)
		}
		if unit == 0 && !negative {
			return newBig(prec)
		}
		if unit == 0 {
			return bigPi(prec)
		}
		return bigAtan2(other, x)
	case "asinh":
		r := bigLog(bigAdd(magnitude, bigSqrt(bigAdd(bigMul(x, x), one))))
		if negative {
			r.Neg(r)
		}
		return r
	case "acosh":
		if negative || unit < 0 {
			return nil
		}
		if unit == 0 {
			return newBig(prec)
		}
		return bigLog(bigAdd(x, bigSqrt(bigSub(bigMul(x, x), one))))
	case "atanh":
		if unit >= 0 {
			return nil
		}
		return bigShift(bigLog(bigDiv(bigAdd(one, x), bigSub(one, x))), -1)
	case "tanh":
		if size > 400 {
			return bigInt(prec, int64(x.Sign())) // but for its last bits, which are none of the result
		}
		e := bigExpm1(bigShift(x, 1))
		return bigDiv(e, bigAdd(e, bigInt(prec, 2)))
	case "expm1":
		if size > limit {
			if !negative {
				return nil
			}
			return bigInt(prec, -1)
		}
		return bigExpm1(x)
	case "exp10", "pow10":
		if x.IsInt() && size < 5000 {
			p := bigInt(1200, 1)
			for range int(size) {
				p = bigMul(p, bigInt(1200, 10))
			}
			if negative {
				p = bigDiv(bigInt(1200, 1), p)
			}
			return p
		}
		x = bigMul(x, bigLog(bigInt(prec, 10)))
	case "exp2":
		x = bigMul(x, bigLn2(prec))
	}
	if size > limit {
		return nil
	}
	switch name {
	case "sinh":
		return bigShift(bigSub(bigExpm1(x), bigExpm1(newBig(prec).Neg(x))), -1)
	case "cosh":
		return bigShift(bigAdd(bigExp(x), bigExp(newBig(prec).Neg(x))), -1)
	case "exp", "exp2", "exp10", "pow10":
		return bigExp(x)
	}
	return nil
}
