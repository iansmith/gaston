package main

import (
	"fmt"
	"math/big"
	"strings"
)

// roundbuiltin.go — gcc's own math functions, which no C library has: rounding
// with conversion to an integer type in one step (__builtin_ifloor, lfloor,
// llfloor, iceil, lceil, llceil, iround, irint) and a power with an integer
// exponent (__builtin_powi), each also with the suffix f or l. gcc knows them
// under these names only: powi and ifloor are names like any other.
//
// As with gcc -O0, floor and ceil are one instruction, which gives the nearest
// value of the type for an argument out of its range and 0 for a NaN; iround
// and irint call lround and lrint and convert the result to int; and powi is
// the loop of libgcc's __powidf2, from which its rounding errors come. A long
// double of 128 bits is rounded by floorl or ceill and then converted, and its
// power is __powitf2 (quadrt.go).

// roundBuiltin is one of the functions that round.
type roundBuiltin struct {
	how    string // floor, ceil, round, rint
	param  TypeKind
	result TypeKind
}

// roundBuiltins are they by name, without the prefix; roundProtos and
// powiProtos are the prototypes for builtinSig.
var (
	roundBuiltins = make(map[string]roundBuiltin)
	roundProtos   = make(map[string]string)
	powiProtos    = map[string]string{"powi": "ddi", "powif": "ffi", "powil": "eei"}
)

func init() {
	for _, r := range []struct {
		prefix, proto string
		result        TypeKind
	}{{"i", "i", TypeInt}, {"l", "l", TypeLong}, {"ll", "L", TypeLong}} {
		for _, how := range []string{"floor", "ceil", "round", "rint"} {
			if r.prefix != "i" && (how == "round" || how == "rint") {
				continue // functions of the C library
			}
			for _, p := range []struct {
				suffix, proto string
				param         TypeKind
			}{{"", "d", TypeDouble}, {"f", "f", TypeFloat}, {"l", "e", TypeLongDouble}} {
				name := r.prefix + how + p.suffix
				roundBuiltins[name] = roundBuiltin{how, p.param, r.result}
				roundProtos[name] = r.proto + p.proto
			}
		}
	}
}

func registerRoundBuiltins(st *symTable) {
	for _, protos := range []map[string]string{roundProtos, powiProtos} {
		for name, proto := range protos {
			st.funcs[builtinPrefix+name] = builtinSig(builtinPrefix+name, proto)
		}
	}
}

const roundHelperSource = `
long lround(double), lroundf(float), lroundl(long double), lrint(double), lrintf(float), lrintl(long double);
static int __gaston_iround(double x) { return lround(x); }
static int __gaston_iroundf(float x) { return lroundf(x); }
static int __gaston_iroundl(long double x) { return lroundl(x); }
static int __gaston_irint(double x) { return lrint(x); }
static int __gaston_irintf(float x) { return lrintf(x); }
static int __gaston_irintl(long double x) { return lrintl(x); }

static double __gaston_powi(double x, int m)
{
	unsigned n = m < 0 ? -(unsigned)m : m;
	double y = n % 2 ? x : 1;
	while (n >>= 1) {
		x = x * x;
		if (n % 2)
			y *= x;
	}
	return m < 0 ? 1 / y : y;
}

static float __gaston_powif(float x, int m)
{
	unsigned n = m < 0 ? -(unsigned)m : m;
	float y = n % 2 ? x : 1;
	while (n >>= 1) {
		x = x * x;
		if (n % 2)
			y *= x;
	}
	return m < 0 ? 1 / y : y;
}

static long double __gaston_powil(long double x, int m) { return __gaston_powi(x, m); }
`

// genRoundBuiltin generates a call n of the builtin name, without its prefix.
// It reports false if name is none of this file's.
func (g *irGen) genRoundBuiltin(n *Node, name string) (IRAddr, bool) {
	b, rounds := roundBuiltins[name]
	switch {
	case rounds && b.param == TypeLongDouble && useQuad && (b.how == "floor" || b.how == "ceil"):
		x := g.quadCall(b.how+"l", TypeQuad, TypeQuad, g.builtinArg(n, 0))
		return g.convertFromQuad(x, b.result), true
	case name == "powil" && useQuad:
		x, m := g.builtinArg(n, 0), g.builtinArg(n, 1)
		g.emit(Quad{Op: IRFParam, Src1: x, TypeHint: TypeQuad})
		g.emit(Quad{Op: IRParam, Src1: m, TypeHint: TypeInt})
		dst := g.callResult(TypeQuad)
		g.emit(Quad{Op: IRCall, Extra: "__powitf2", Dst: dst, Src1: constAddr(2), TypeHint: TypeQuad})
		return dst, true
	case rounds && (b.how == "floor" || b.how == "ceil"):
		op := IRFloorToInt
		if b.how == "ceil" {
			op = IRCeilToInt
		}
		x, dst := g.builtinArg(n, 0), g.newTemp()
		g.emit(Quad{Op: op, Dst: dst, Src1: x, TypeHint: b.result})
		return dst, true
	case name == "powil":
		g.needHelper("__gaston_powi")
	case !rounds && powiProtos[name] == "":
		return IRAddr{}, false
	}
	return g.callHelper(n, name), true
}

// evalRoundBuiltin folds a call of a function that rounds, also lround and
// llround, with a constant argument. The result of irint depends on the
// rounding mode and is no constant. Nor is, as in gcc, one whose absolute value
// needs more bits than the type has; one that needs all of them wraps around.
func (st *symTable) evalRoundBuiltin(name string, n *Node) (constVal, bool) {
	b, ok := roundBuiltins[name]
	if base := strings.TrimPrefix(name, "l"); !ok && strings.HasPrefix(name, "l") {
		if base == "round" || base == "roundf" || base == "roundl" || base == "lround" || base == "lroundf" || base == "lroundl" {
			b, ok = roundBuiltins["i"+strings.TrimPrefix(base, "l")], true
			b.result = TypeLong
		}
	}
	if !ok || b.how == "rint" || len(n.Children) != 1 {
		return constVal{}, false
	}
	v, ok := st.evalConst(n.Children[0])
	if !ok || v.isAddr() || v.cplx {
		return constVal{}, false
	}
	kind := b.param
	if kind == TypeLongDouble {
		kind = longDoubleCType().Kind
	}
	if v, ok = v.convert(n.Children[0].Type, kind); !ok || !v.fval.isFinite() {
		return constVal{}, false
	}
	// floor returns the largest integer that is not above x.
	floor := func(x *big.Rat) *big.Int { return new(big.Int).Div(x.Num(), x.Denom()) }
	x := v.fval.rat()
	var r *big.Int
	switch b.how {
	case "floor":
		r = floor(x)
	case "ceil":
		r = floor(x.Neg(x))
		r.Neg(r)
	default: // a half away from 0
		r = floor(new(big.Rat).Add(new(big.Rat).Abs(x), big.NewRat(1, 2)))
		if x.Sign() < 0 {
			r.Neg(r)
		}
	}
	if r.BitLen() > intBits(b.result) {
		return constVal{}, false
	}
	result := int64(new(big.Int).Abs(r).Uint64())
	if r.Sign() < 0 {
		result = -result
	}
	return intConst(canonConst(result, b.result))
}

// foldPowi makes a call n of __builtin_powi with constant arguments the
// constant that gcc makes of it, also without optimization. gcc computes it
// with 192 bits (real_powi) and rounds once, so the last bit may be another
// than at run time. It reports whether it did.
func (st *symTable) foldPowi(n *Node, errs *[]string) bool {
	name := strings.TrimPrefix(n.Name, builtinPrefix)
	if powiProtos[name] == "" || len(n.Children) != 2 {
		return false
	}
	var args [2]constVal
	kind, _ := fpBuiltinType(strings.TrimPrefix(name, "powi"))
	for i, to := range []TypeKind{kind, TypeInt} {
		arg := n.Children[i]
		before := len(*errs)
		from := checkExpr(arg, st, errs)
		if len(*errs) > before || !isFPType(from) && !isIntegerType(from) {
			return false
		}
		v, ok := st.evalConst(arg)
		if ok && !v.isAddr() && !v.cplx {
			v, ok = v.convert(from, to)
		}
		if !ok || v.isAddr() || v.cplx {
			return false
		}
		args[i] = v
	}
	value := powi(args[0].fval, args[1].ival, kind)
	if name == "powil" {
		kind = TypeLongDouble // of the mode: fnumNode
	}
	*n = *fnumNode(n.Pos, value, kind)
	return true
}

// powi is x to the power n, rounded to the type kind.
func powi(x quad, n int64, kind TypeKind) quad {
	if n == 0 {
		return quadOf(1)
	}
	if x.isNaN() {
		return x
	}
	float := func() *big.Float { return new(big.Float).SetPrec(192).SetMode(big.ToZero) }
	base := float().SetInf(x.negative())
	if x.isFinite() {
		base.Set(x.big())
	}
	t, bits := float().Set(base), fmt.Sprintf("%b", max(n, -n))
	for _, bit := range bits[1:] {
		t = float().Mul(t, t)
		if bit == '1' {
			t = float().Mul(t, base)
		}
	}
	if n < 0 {
		t = float().Quo(float().SetInt64(1), t)
	}
	t.SetMode(big.ToNearestEven)
	switch kind {
	case TypeFloat:
		r, _ := t.Float32()
		return quadOf(float64(r))
	case TypeQuad:
		r, _ := quadFromBig(t)
		return r
	}
	r, _ := t.Float64()
	return quadOf(r)
}
