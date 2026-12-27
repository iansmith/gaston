package main

import (
	"fmt"
	"math"
)

// fpclassify.go — the floating-point classification builtins. gcc expands them
// inline and they raise no floating-point exception, so they look at the bits
// of the value: no comparison runs and no library function is called.

// classifyBuiltin describes one of them: what it answers, and the type its
// argument is converted to first. TypeVoid stands for the type-generic ones,
// which take any floating-point type as it is.
type classifyBuiltin struct {
	op    string
	param TypeKind
}

func classifyBuiltins() map[string]classifyBuiltin {
	long := longDoubleCType().Kind
	m := map[string]classifyBuiltin{}
	for _, op := range []string{"isnan", "isinf", "isinf_sign", "isfinite", "isnormal",
		"issubnormal", "iszero", "signbit", "fpclassify"} {
		m[builtinPrefix+op] = classifyBuiltin{op, TypeVoid}
	}
	for _, f := range []struct {
		name, op string
		param    TypeKind
	}{
		{"isnanf", "isnan", TypeFloat}, {"isnanl", "isnan", long},
		{"isinff", "isinf", TypeFloat}, {"isinfl", "isinf", long},
		{"finite", "isfinite", TypeDouble}, {"finitef", "isfinite", TypeFloat}, {"finitel", "isfinite", long},
		{"signbitf", "signbit", TypeFloat}, {"signbitl", "signbit", long},
	} {
		m[builtinPrefix+f.name] = classifyBuiltin{f.op, f.param}
	}
	return m
}

// fpclassifyOrder is the order of the five answers that precede the value in
// the arguments of __builtin_fpclassify.
var fpclassifyOrder = []string{"isnan", "isinf", "isnormal", "issubnormal", "iszero"}

func (b classifyBuiltin) args() int {
	if b.op == "fpclassify" {
		return len(fpclassifyOrder) + 1
	}
	return 1
}

// check verifies the arguments, which the caller has checked as expressions.
func (b classifyBuiltin) check(n *Node, errs *[]string) {
	if len(n.Children) != b.args() {
		*errs = append(*errs, fmt.Sprintf("'%s' expects %d args, got %d", n.Name, b.args(), len(n.Children)))
		return
	}
	x := typeOf(n.Children[len(n.Children)-1]).Kind
	switch {
	case b.param == TypeVoid && !isFPType(x):
		*errs = append(*errs, fmt.Sprintf("non-floating-point argument in call to '%s'", n.Name))
	case isPtrType(x) || x == TypeStruct || x == TypeVoid:
		*errs = append(*errs, fmt.Sprintf("'%s': incompatible argument type", n.Name))
	}
}

// Bit patterns of a double, as which a value of any type but binary128 is held,
// so that only the smallest normal magnitude depends on the argument's type.
const (
	fpMagnitude   = math.MaxInt64      // all but the sign
	fpInfinity    = 0x7FF0000000000000 // magnitudes above it are NaNs
	doubleMinNorm = 0x0010000000000000 // DBL_MIN
	floatMinNorm  = 0x3810000000000000 // FLT_MIN as a double
)

func fpMinNormalBits(t TypeKind) int {
	if t == TypeFloat {
		return floatMinNorm
	}
	if isHalf(t) {
		_, least, _ := halfFormat(t)
		return (1023 + least) << 52
	}
	return doubleMinNorm
}

// fpMinNormal returns the smallest normal number of the type t.
func fpMinNormal(t TypeKind) quad {
	if t == TypeQuad {
		return quad{hi: 1 << 48}
	}
	return quadOf(math.Float64frombits(uint64(fpMinNormalBits(t))))
}

// classifyConst evaluates a classification of the constant v of type t.
func classifyConst(op string, v quad, t TypeKind) int64 {
	negative, finite, normal := v.negative(), v.isFinite(), !v.isZero() && v.abs().cmp(fpMinNormal(t)) >= 0
	var holds bool
	switch op {
	case "isnan":
		holds = v.isNaN()
	case "isinf":
		holds = v.isInf()
	case "isinf_sign":
		if !v.isInf() {
			return 0
		}
		if negative {
			return -1
		}
		return 1
	case "isfinite":
		holds = finite
	case "isnormal":
		holds = finite && normal
	case "issubnormal":
		holds = finite && !normal && !v.isZero()
	case "iszero":
		holds = v.isZero()
	case "signbit":
		holds = negative
	}
	if holds {
		return 1
	}
	return 0
}

// evalClassify is evalConst for a call of a classification builtin.
func (st *symTable) evalClassify(b classifyBuiltin, n *Node) (constVal, bool) {
	if len(n.Children) != b.args() {
		return constVal{}, false
	}
	arg := n.Children[len(n.Children)-1]
	x, ok := st.evalConst(arg)
	t := decay(typeOf(arg)).Kind
	if ok && b.param != TypeVoid {
		x, ok = x.convert(t, b.param)
		t = b.param
	}
	if !ok || !x.isFP {
		return constVal{}, false
	}
	if b.op != "fpclassify" {
		return intConst(classifyConst(b.op, x.fval, t))
	}
	for i, class := range fpclassifyOrder {
		if classifyConst(class, x.fval, t) != 0 {
			v, ok := st.evalConst(n.Children[i])
			return v, ok && !v.isFP && !v.isAddr()
		}
	}
	return constVal{}, false
}

func (g *irGen) genClassify(b classifyBuiltin, n *Node) IRAddr {
	var answers []IRAddr // of fpclassify, evaluated before the value
	for _, a := range n.Children[:len(n.Children)-1] {
		answers = append(answers, g.genExprAs(a, TypeInt))
	}
	arg := n.Children[len(n.Children)-1]
	t := decay(typeOf(arg)).Kind
	var x IRAddr
	if b.param != TypeVoid {
		x, t = g.genExprAs(arg, b.param), b.param
	} else {
		x = g.genExpr(arg)
	}

	if t == TypeQuad {
		return b.answer(g, g.quadClass(x), answers)
	}
	bits := g.newTemp()
	g.emit(Quad{Op: IRFBits, Dst: bits, Src1: x})
	magnitude := g.genArith("&", TypeLong, bits, constAddr(fpMagnitude))
	cmp := func(a IRAddr, op string, c int) IRAddr {
		return g.genArith(op, TypeLong, a, constAddr(c))
	}
	both := func(a, b IRAddr) IRAddr { return g.genArith("&", TypeInt, a, b) }
	test := func(op string) IRAddr {
		switch op {
		case "isnan":
			return cmp(magnitude, ">", fpInfinity)
		case "isinf":
			return cmp(magnitude, "==", fpInfinity)
		case "isfinite":
			return cmp(magnitude, "<", fpInfinity)
		case "isnormal":
			return both(cmp(magnitude, ">=", fpMinNormalBits(t)), cmp(magnitude, "<", fpInfinity))
		case "issubnormal":
			return both(cmp(magnitude, "!=", 0), cmp(magnitude, "<", fpMinNormalBits(t)))
		case "iszero":
			return cmp(magnitude, "==", 0)
		case "signbit":
			return cmp(bits, "<", 0)
		}
		panic("unknown classification " + op)
	}
	return b.answer(g, test, answers)
}

// answer emits what the builtin says of a value, given the test for a class;
// answers are the arguments of fpclassify.
func (b classifyBuiltin) answer(g *irGen, test func(class string) IRAddr, answers []IRAddr) IRAddr {
	both := func(a, b IRAddr) IRAddr { return g.genArith("&", TypeInt, a, b) }
	switch b.op {
	case "isinf_sign": // inf - 2*(inf & negative): 1, -1 or 0
		inf := test("isinf")
		neg := both(inf, test("signbit"))
		return g.genArith("-", TypeInt, inf, g.genArith("+", TypeInt, neg, neg))
	case "fpclassify": // exactly one class holds
		var sum IRAddr
		for i, class := range fpclassifyOrder {
			term := g.genArith("*", TypeInt, test(class), answers[i])
			if i == 0 {
				sum = term
			} else {
				sum = g.genArith("+", TypeInt, sum, term)
			}
		}
		return sum
	}
	return test(b.op)
}
