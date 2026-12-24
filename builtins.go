// builtins.go — the __builtin_* names that gcc gives a meaning and that no
// other part of the compiler handles: the library builtins, which are the C
// library function of the same name, and a few with semantics of their own.
//
// semcheck.go calls checkBuiltin for every call of a __builtin_ name and
// irgen.go calls genBuiltin. A name that neither this file nor the compiler's
// own predeclarations know is a compile error.
package main

import (
	"fmt"
	"math/big"
	"math/bits"
	"strings"
)

const builtinPrefix = "__builtin_"

// libraryBuiltins maps the name after __builtin_ to the prototype of the
// library function it stands for, used when the program declares none itself:
// the result, then the parameters. v void, p void *, s char *, P and S the
// same to const, i int, l long, z size_t, f float, d double, e long double,
// F D E the complex types of these three, . the variable arguments.
var libraryBuiltins = map[string]string{
	"abort": "v", "exit": "vi", "_Exit": "vi",

	"malloc": "pz", "calloc": "pzz", "realloc": "ppz", "free": "vp",

	"memcpy": "ppPz", "memmove": "ppPz", "memset": "ppiz", "memchr": "pPiz", "memcmp": "iPPz",
	"strlen": "zS", "strdup": "sS",
	"strcmp": "iSS", "strncmp": "iSSz",
	"strcpy": "ssS", "strncpy": "ssSz", "strcat": "ssS", "strncat": "ssSz",
	"strchr": "sSi", "strrchr": "sSi", "strstr": "sSS",

	"printf": "iS.", "fprintf": "ipS.", "sprintf": "isS.", "snprintf": "iszS.",
	"puts": "iS", "putchar": "ii",

	"abs": "ii", "labs": "ll", "llabs": "ll",
	"copysignf": "fff",

	// libgcc's, and the linker's own here (clearcache.go).
	"__clear_cache": "vpp",

	// <complex.h>. conj, creal, cimag and carg are in complexbuiltin.go.
	"cabs": "dD", "cabsf": "fF", "cabsl": "eE",
	"cacos": "DD", "cacosf": "FF", "cacosl": "EE",
	"cacosh": "DD", "cacoshf": "FF", "cacoshl": "EE",
	"casin": "DD", "casinf": "FF", "casinl": "EE",
	"casinh": "DD", "casinhf": "FF", "casinhl": "EE",
	"catan": "DD", "catanf": "FF", "catanl": "EE",
	"catanh": "DD", "catanhf": "FF", "catanhl": "EE",
	"ccos": "DD", "ccosf": "FF", "ccosl": "EE",
	"ccosh": "DD", "ccoshf": "FF", "ccoshl": "EE",
	"cexp": "DD", "cexpf": "FF", "cexpl": "EE",
	"clog": "DD", "clogf": "FF", "clogl": "EE",
	"cpow": "DDD", "cpowf": "FFF", "cpowl": "EEE",
	"cproj": "DD", "cprojf": "FF", "cprojl": "EE",
	"csin": "DD", "csinf": "FF", "csinl": "EE",
	"csinh": "DD", "csinhf": "FF", "csinhl": "EE",
	"csqrt": "DD", "csqrtf": "FF", "csqrtl": "EE",
	"ctan": "DD", "ctanf": "FF", "ctanl": "EE",
	"ctanh": "DD", "ctanhf": "FF", "ctanhl": "EE",
}

// builtinSig is the FuncSig that a libraryBuiltins prototype spells.
func builtinSig(name, proto string) *FuncSig {
	// The type of a letter: its kind, with what it points to or its tag.
	kind := func(c byte) (TypeKind, *CType, string) {
		switch c {
		case 'p':
			return TypePtr, leafCType(TypeVoid), ""
		case 's':
			return TypePtr, leafCType(TypeChar), ""
		case 'P':
			return TypePtr, qualified(leafCType(TypeVoid), qualConst), ""
		case 'S':
			return TypePtr, qualified(leafCType(TypeChar), qualConst), ""
		case 'i':
			return TypeInt, nil, ""
		case 'l':
			return TypeLong, nil, ""
		case 'z':
			return TypeUnsignedLong, nil, ""
		case 'f':
			return TypeFloat, nil, ""
		case 'd':
			return TypeDouble, nil, ""
		case 'e':
			return longDoubleCType().Kind, nil, ""
		case 'F':
			return TypeStruct, nil, complexFloatTag
		case 'D':
			return TypeStruct, nil, complexDoubleTag
		case 'E':
			return TypeStruct, nil, complexCType(longDoubleCType()).Tag
		}
		return TypeVoid, nil, ""
	}
	sig := &FuncSig{Name: name, IsExtern: true}
	sig.ReturnType, sig.ReturnPointee, sig.ReturnStructTag = kind(proto[0])
	sig.ReturnAlt = proto[0] == 'e' && longDoubleCType().Alt // long double, not double
	for i := 1; i < len(proto); i++ {
		if proto[i] == '.' {
			sig.IsVariadic = true
			break
		}
		t, pointee, tag := kind(proto[i])
		sig.Params = append(sig.Params, t)
		sig.ParamPointees = append(sig.ParamPointees, pointee)
		sig.ParamStructTags = append(sig.ParamStructTags, tag)
	}
	return sig
}

// registerBuiltins predeclares the builtins that genBuiltin expands, and the
// one irgen.go implements that semcheck.go does not predeclare.
func registerBuiltins(st *symTable) {
	for name, proto := range map[string]string{
		"trap": "v", "prefetch": "vP.", "return_address": "pi",
		"expect_with_probability": "llld",
		"assume_aligned":          "pPz.",
		"parity": "ii", "parityl": "il", "parityll": "il",
		"clrsb": "ii", "clrsbl": "il", "clrsbll": "il",
		"alloca": "pz",
		// gcc expands these inline; not every C library has all of them.
		"fabs": "dd", "fabsf": "ff", "fabsl": "ee",
		"fmax": "ddd", "fmaxf": "fff", "fmaxl": "eee",
		"carg": "dD", "cargf": "fF", "cargl": "eE", // atan2 of the parts: complexbuiltin.go
	} {
		st.funcs[builtinPrefix+name] = builtinSig(builtinPrefix+name, proto)
	}
	for name, o := range overflowBuiltins {
		sig := &FuncSig{Name: builtinPrefix + name, ReturnType: TypeBool, IsExtern: true}
		switch {
		case o.pred:
			sig.Params, sig.ParamPointees = []TypeKind{TypeLong, TypeLong, TypeLong}, []*CType{nil, nil, nil}
		case o.argType == TypeVoid:
			sig.Params, sig.ParamPointees = []TypeKind{TypeLong, TypeLong, TypePtr}, []*CType{nil, nil, leafCType(TypeVoid)}
		default:
			sig.Params = []TypeKind{o.argType, o.argType, TypePtr}
			sig.ParamPointees = []*CType{nil, nil, {Kind: o.argType, Alt: o.longLong}}
		}
		st.funcs[sig.Name] = sig
	}
}

// overflowOp describes an overflow builtin: the operator, the type that the
// operands are converted to (TypeVoid: none, the result is computed exactly
// from operands of any integer types) and whether it is a predicate, which
// takes a value for the type of the result instead of a pointer to store it.
// longLong tells the type of the ll forms from the one of the l forms.
type overflowOp struct {
	op       string
	argType  TypeKind
	longLong bool
	pred     bool
}

// overflowBuiltins are, by name after __builtin_: {add,sub,mul}_overflow,
// their predicates {add,sub,mul}_overflow_p, and the typed forms
// {s,u}{add,sub,mul}{,l,ll}_overflow.
var overflowBuiltins = func() map[string]overflowOp {
	m := map[string]overflowOp{}
	for name, op := range map[string]string{"add": "+", "sub": "-", "mul": "*"} {
		m[name+"_overflow"] = overflowOp{op: op}
		m[name+"_overflow_p"] = overflowOp{op: op, pred: true}
		for width, types := range map[string][2]TypeKind{
			"": {TypeInt, TypeUnsignedInt}, "l": {TypeLong, TypeUnsignedLong}, "ll": {TypeLong, TypeUnsignedLong},
		} {
			m["s"+name+width+"_overflow"] = overflowOp{op: op, argType: types[0], longLong: width == "ll"}
			m["u"+name+width+"_overflow"] = overflowOp{op: op, argType: types[1], longLong: width == "ll"}
		}
	}
	return m
}()

// intRange returns the least and the greatest value of an integer type of
// kind t, or of a bit-field of that type when bitWidth is not 0. The greatest
// value of a 64-bit unsigned type is returned as -1. ok is false for a 128-bit
// type.
func intRange(t TypeKind, bitWidth int) (lo, hi int64, ok bool) {
	bits, unsigned := intBits(t), isUnsignedType(t)
	if bitWidth > 0 {
		bits = bitWidth
	}
	switch {
	case bits > 64:
		return 0, 0, false
	case t == TypeBool:
		return 0, 1, true
	case unsigned && bits == 64:
		return 0, -1, true
	case unsigned:
		return 0, 1<<bits - 1, true
	}
	return -1 << (bits - 1), 1<<(bits-1) - 1, true
}

// genOverflowOp emits an overflow builtin (see overflowBuiltins): whether the
// exact result of "a op b" is outside the range of the result type. The typed
// forms first convert a and b to their type. The predicates take the type
// from their third argument, which may be a bit-field; the others store the
// result, converted, where the third argument points.
func (g *irGen) genOverflowOp(n *Node, o overflowOp) IRAddr {
	arg := func(i int) IRAddr {
		if o.argType != TypeVoid {
			return g.convert(g.genExprAs(n.Children[i], o.argType), o.argType, TypeInt128)
		}
		return g.genExprAs(n.Children[i], TypeInt128)
	}
	a := arg(0)
	b := arg(1)
	third := n.Children[2]
	var dst lval
	to, bitWidth := third.Type, third.BitWidth
	if o.pred {
		g.genExpr(third) // for its side effects
	} else {
		dst = lval{ct: decay(typeOf(third)).Pointee, base: g.genExpr(third)}
		to, bitWidth = dst.ct.Kind, 0
	}
	lo, hi, narrow := intRange(to, bitWidth)
	or := func(x, y IRAddr) IRAddr {
		t := g.newTemp()
		g.emit(Quad{Op: IRBitOr, Dst: t, Src1: x, Src2: y})
		return t
	}
	// outside reports whether v, a signed 128-bit value, is outside lo..hi.
	outside := func(v IRAddr) IRAddr {
		hiType := TypeLong
		if hi < 0 {
			hiType = TypeUnsignedLong // the upper half of the unsigned range
		}
		below := g.genArith("<", TypeInt128, v, g.widen128(constAddr(int(lo)), TypeLong))
		above := g.genArith(">", TypeInt128, v, g.widen128(constAddr(int(hi)), hiType))
		return or(below, above)
	}

	wide := func(i int) bool { return o.argType == TypeVoid && is128(n.Children[i].Type) }
	if narrow && !wide(0) && !wide(1) {
		// 128 bits hold the exact result, except for the largest unsigned
		// products: those wrap to values below every 64-bit one.
		exact := g.genArith(o.op, TypeInt128, a, b)
		if !o.pred {
			g.storeLVal(dst, g.convert(exact, TypeInt128, to))
		}
		return outside(exact)
	}

	// With a 128-bit type, the exact result is high·2^128 + low, where low is
	// the result modulo 2^128 and high a small number.
	const s, u = TypeInt128, TypeUint128
	zero := g.widen128(constAddr(0), TypeInt)
	flag := func(op string, x, y IRAddr) IRAddr { return g.genArith(op, TypeLong, x, y) }
	negative := func(i int, v IRAddr) IRAddr {
		if n.Children[i].Type == TypeUint128 {
			return constAddr(0)
		}
		return g.genArith("<", s, v, zero)
	}
	negA, negB := negative(0, a), negative(1, b)
	var low, high IRAddr
	lost := constAddr(0) // the product does not even fit 128 bits
	switch o.op {
	case "+":
		low = g.genArith("+", s, a, b)
		carry := g.genArith("<", u, low, a)
		high = flag("-", flag("-", carry, negA), negB)
	case "-":
		low = g.genArith("-", s, a, b)
		borrow := g.genArith("<", u, a, b)
		high = flag("-", flag("-", negB, negA), borrow)
	default:
		// Multiply the magnitudes: negated(v, 1) is -v, negated(v, 0) is v.
		negated := func(v, neg IRAddr) IRAddr {
			mask := g.genArith("-", s, zero, g.widen128(neg, TypeInt))
			return g.genArith("-", s, g.genArith("^", s, v, mask), mask)
		}
		ma, mb := negated(a, negA), negated(b, negB)
		product := g.genArith("*", u, ma, mb)
		// It wrapped if dividing it by ma, when that is not 0, does not
		// give mb.
		maZero := g.genArith("==", s, ma, zero)
		quotient := g.genArith("/", u, product, g.genArith("+", s, ma, g.widen128(maZero, TypeInt)))
		lost = flag("&", g.genArith("!=", s, quotient, mb), flag("^", maZero, constAddr(1)))
		negP := flag("&", flag("^", negA, negB), g.genArith("!=", s, product, zero))
		low = negated(product, negP)
		high = flag("-", constAddr(0), negP)
	}
	if !o.pred {
		g.storeLVal(dst, g.convert(low, s, to))
	}
	var bad IRAddr
	if to == TypeUint128 && bitWidth == 0 {
		bad = flag("!=", high, constAddr(0))
	} else {
		// The exact result must be low as a signed number.
		bad = flag("!=", flag("+", high, g.genArith("<", s, low, zero)), constAddr(0))
		if narrow {
			bad = or(bad, outside(low))
		}
	}
	return or(bad, lost)
}

// checkBuiltin resolves a call of a __builtin_ name. When it reports done, t
// is the call's type and nothing more is to be checked. Otherwise the call is
// checked as any other, under the library function's name if it has one.
func (st *symTable) checkBuiltin(n *Node, errs *[]string) (t TypeKind, done bool) {
	fail := func(format string, args ...any) (TypeKind, bool) {
		*errs = append(*errs, fmt.Sprintf(format, args...))
		n.Type = TypeInt
		return TypeInt, true
	}
	if t, done := st.checkComplexBuiltin(n, errs); done {
		return t, true
	}
	switch n.Name {
	case builtinPrefix + "constant_p":
		if len(n.Children) != 1 {
			return fail("'%s' expects 1 arg", n.Name)
		}
		// The argument is not evaluated: only whether it is a constant counts.
		// Of the addresses, gcc counts that of a string literal, not a place
		// inside one or any other object.
		checkExpr(n.Children[0], st, errs)
		st.checkUnevaluated(n.Children[0], errs)
		v, ok := st.evalConst(n.Children[0])
		answer := 0
		if ok && (!v.isAddr() || v.lit != nil && v.lit.Kind == KindStrLit && v.ival == 0) {
			answer = 1
		}
		*n = Node{Kind: KindNum, Val: answer, Type: TypeInt, Pos: n.Pos}
		return TypeInt, true

	case builtinPrefix + "classify_type":
		if len(n.Children) != 1 {
			return fail("'%s' expects 1 arg", n.Name)
		}
		// GCC's type classes, as its C front end gives them. The argument is
		// not evaluated.
		checkExpr(n.Children[0], st, errs)
		st.checkUnevaluated(n.Children[0], errs)
		ct := typeOf(n.Children[0])
		class := 1 // every integer type, char, _Bool and enums included
		switch {
		case isFPType(ct.Kind):
			class = 8
		case isPtrType(ct.Kind) || ct.Kind == TypeIntArray || ct.Kind == TypeFuncPtr:
			class = 5
		case isComplexCT(ct):
			class = 9
		case ct.Kind == TypeStruct:
			class = 12
			if sd := st.structDefs[ct.Tag]; sd != nil && sd.IsUnion {
				class = 13
			}
		case ct.Kind == TypeVoid:
			class = 0
		}
		*n = Node{Kind: KindNum, Val: class, Type: TypeInt, Pos: n.Pos}
		return TypeInt, true

	case builtinPrefix + "complex":
		return st.checkBuiltinComplex(n, errs), true

	case builtinPrefix + "object_size", builtinPrefix + "dynamic_object_size":
		if len(n.Children) != 2 {
			return fail("'%s' expects 2 args", n.Name)
		}
		// The size of the object that the pointer points into is never
		// known here: (size_t)-1 for the maximum (types 0 and 1), 0 for
		// the minimum (2 and 3). The pointer is not evaluated.
		checkExpr(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
		if !isPtrType(decay(typeOf(n.Children[0])).Kind) {
			return fail("'%s': the first argument is not a pointer", n.Name)
		}
		v, ok := st.evalConst(n.Children[1])
		if ok && !v.isAddr() {
			v, ok = v.convert(n.Children[1].Type, TypeInt)
		}
		if !ok || v.isAddr() || v.ival < 0 || v.ival > 3 {
			return fail("'%s': the last argument is not an integer constant between 0 and 3", n.Name)
		}
		unknown := -1
		if v.ival >= 2 {
			unknown = 0
		}
		*n = Node{Kind: KindNum, Val: unknown, Type: TypeUnsignedLong, Pos: n.Pos} // size_t
		return n.Type, true

	case builtinPrefix + "choose_expr":
		if len(n.Children) != 3 {
			return fail("'%s' expects 3 args", n.Name)
		}
		checkExpr(n.Children[0], st, errs)
		v, ok := st.evalConst(n.Children[0])
		if !ok {
			return fail("'%s': the first argument is not a constant", n.Name)
		}
		chosen, other := n.Children[2], n.Children[1]
		if v.isTrue() {
			chosen, other = other, chosen
		}
		checkExpr(other, st, errs) // not evaluated, but it must be valid
		*n = *chosen
		return checkExpr(n, st, errs), true
	}

	if b, ok := classifyBuiltins()[n.Name]; ok {
		for _, a := range n.Children {
			checkExpr(a, st, errs)
		}
		b.check(n, errs)
		n.Type = TypeInt
		return TypeInt, true
	}

	if n.Name == builtinPrefix+"assume_aligned" && len(n.Children) > 3 {
		return fail("'%s' expects 2 or 3 args, got %d", n.Name, len(n.Children))
	}

	// The level of a return address is any constant expression.
	if n.Name == builtinPrefix+"return_address" && len(n.Children) == 1 {
		checkExpr(n.Children[0], st, errs)
		v, ok := st.evalConst(n.Children[0])
		if !ok || v.isAddr() || v.ival < 0 {
			return fail("'%s': the level is not a constant", n.Name)
		}
		n.Children[0] = &Node{Kind: KindNum, Val: int(v.ival), Type: TypeInt, Pos: n.Pos}
	}

	name := strings.TrimPrefix(n.Name, builtinPrefix)
	if proto, ok := libraryBuiltins[name]; ok {
		n.Name = name
		if st.funcs[name] == nil {
			st.funcs[name] = builtinSig(name, proto)
		}
		return TypeVoid, false
	}
	if st.funcs[n.Name] == nil {
		return fail("unsupported builtin '%s'", n.Name)
	}
	return TypeVoid, false
}

// genBuiltin generates a call that registerBuiltins predeclared. It reports
// false for every other call.
func (g *irGen) genBuiltin(n *Node) (IRAddr, bool) {
	name, ok := strings.CutPrefix(n.Name, builtinPrefix)
	if !ok {
		return IRAddr{}, false
	}
	binary := func(op IROpCode, a, b IRAddr) IRAddr {
		dst := g.newTemp()
		g.emit(Quad{Op: op, Dst: dst, Src1: a, Src2: b})
		return dst
	}
	if b, ok := classifyBuiltins()[n.Name]; ok {
		return g.genClassify(b, n), true
	}
	if o, ok := overflowBuiltins[name]; ok {
		return g.genOverflowOp(n, o), true
	}
	switch name {
	case "complex":
		return g.genBuiltinComplex(n), true

	case "carg", "cargf", "cargl":
		return g.genCarg(n, name), true

	case "fabs", "fabsf", "fabsl":
		dst := g.newTemp()
		g.emit(Quad{Op: IRFAbs, Dst: dst, Src1: g.builtinArg(n, 0)})
		return dst, true

	case "fmax", "fmaxf", "fmaxl":
		x, y := g.builtinArg(n, 0), g.builtinArg(n, 1)
		return binary(IRFMaxNum, x, y), true

	case "trap":
		g.emit(Quad{Op: IRTrap})
		return IRAddr{}, true

	case "assume_aligned":
		// The pointer, of which nothing is assumed; the alignment and the
		// offset are evaluated for their side effects.
		p := g.builtinArg(n, 0)
		for _, arg := range n.Children[1:] {
			g.genExpr(arg)
		}
		return p, true

	case "prefetch":
		// A hint: the arguments are evaluated for their side effects.
		for _, arg := range n.Children {
			g.genExpr(arg)
		}
		return IRAddr{}, true

	case "return_address":
		// Every frame starts with its caller's frame pointer and, above it,
		// the link register: follow the chain, then read the latter.
		load := func(base IRAddr, offset int) IRAddr {
			dst := g.newTemp()
			g.emit(Quad{Op: IRFieldLoad, Dst: dst, Src1: base, Src2: constAddr(offset), TypeHint: TypeLong})
			return dst
		}
		fp := g.newTemp()
		g.emit(Quad{Op: IRFrameAddr, Dst: fp})
		for range n.Children[0].Val { // checkBuiltin folded it
			fp = load(fp, 0)
		}
		dst := load(fp, 8)
		return dst, true

	case "parity", "parityl", "parityll":
		hint := TypeUnsignedLong
		if name == "parity" {
			hint = TypeUnsignedInt
		}
		count := g.newTemp()
		g.emit(Quad{Op: IRPopcount, Dst: count, Src1: g.builtinArg(n, 0), TypeHint: hint})
		return binary(IRBitAnd, count, constAddr(1)), true

	case "clrsb", "clrsbl", "clrsbll":
		// The redundant sign bits are the leading zeros, less one, of
		// x with its sign folded away.
		x, width, hint := g.builtinArg(n, 0), 64, TypeUnsignedLong
		if name == "clrsb" {
			width, hint = 32, TypeUnsignedInt
			ext := g.newTemp()
			g.emit(Quad{Op: IRSignExtend, Dst: ext, Src1: x, Src2: constAddr(32)})
			x = ext
		}
		folded := binary(IRBitXor, x, binary(IRShr, x, constAddr(width-1)))
		zeros := g.newTemp()
		g.emit(Quad{Op: IRCLZ, Dst: zeros, Src1: folded, TypeHint: hint})
		return binary(IRSub, zeros, constAddr(1)), true
	}
	return IRAddr{}, false
}

// operandType returns the type that a KindTypeName names.
func (st *symTable) operandType(n *Node, errs *[]string) *CType {
	expr := n.TypeofExpr
	if expr == nil && n.CT != nil {
		return n.CT
	}
	whole := n.Type == TypeTypeof
	resolveTypeof(n, st, errs)
	if whole && expr != nil && expr.Kind == KindStrLit {
		return strLitType(expr.Name, strElem(expr)) // an array, as for sizeof
	}
	if whole && expr != nil && isFuncName(expr, st) && expr.Pointee != nil {
		return expr.Pointee // typeof(f) is the function type, not a pointer to it
	}
	return typeOf(n)
}

// expectsCondition reports whether the first argument of the builtin name is a
// condition that the builtin returns.
func expectsCondition(name string) bool {
	return name == builtinPrefix+"expect" || name == builtinPrefix+"expect_with_probability"
}

// evalBuiltin evaluates a call of a builtin that is a constant expression
// when its arguments are.
func (st *symTable) evalBuiltin(n *Node) (constVal, bool) {
	name, ok := strings.CutPrefix(n.Name, builtinPrefix)
	if !ok || len(n.Children) == 0 {
		return constVal{}, false
	}
	switch name {
	case "expect", "expect_with_probability":
		// Whatever the hints are.
		if v, ok := st.evalConst(n.Children[0]); ok && !v.isAddr() {
			return v.convert(n.Children[0].Type, TypeLong)
		}
	}
	if v, ok := st.evalBitBuiltin(name, n); ok {
		return v, true
	}
	if o, ok := overflowBuiltins[name]; ok && o.pred && len(n.Children) == 3 {
		// The exact result, against the range of the third argument's type.
		operand := func(e *Node) *big.Int {
			v, ok := st.evalConst(e)
			if !ok || v.isAddr() || v.isFP || !isIntegerType(e.Type) {
				return nil
			}
			if isUnsignedType(e.Type) && !is128(e.Type) {
				return new(big.Int).SetUint64(uint64(v.ival))
			}
			return intValue(v, e.Type)
		}
		a, b := operand(n.Children[0]), operand(n.Children[1])
		third := n.Children[2]
		lo, hi, ok := intRange(third.Type, third.BitWidth)
		if a == nil || b == nil || !isIntegerType(third.Type) {
			return constVal{}, false
		}
		exact := new(big.Int)
		switch o.op {
		case "+":
			exact.Add(a, b)
		case "-":
			exact.Sub(a, b)
		default:
			exact.Mul(a, b)
		}
		least, greatest := big.NewInt(lo), big.NewInt(hi)
		switch {
		case !ok && third.Type == TypeUint128:
			greatest.Lsh(big.NewInt(1), 128).Sub(greatest, big.NewInt(1))
		case !ok:
			greatest.Lsh(big.NewInt(1), 127).Sub(greatest, big.NewInt(1))
			least.Lsh(big.NewInt(-1), 127)
		case hi < 0:
			greatest.SetUint64(uint64(hi))
		}
		return boolConst(exact.Cmp(least) < 0 || exact.Cmp(greatest) > 0)
	}
	return constVal{}, false
}

// evalBitBuiltin evaluates a call of clz, ctz, popcount, parity, ffs or clrsb,
// of their l and ll forms, or of bswap16, bswap32 or bswap64 with a constant
// argument. clz and ctz of 0 have no value in C; they give the width of the
// type, which is what the AArch64 instructions give at run time and what gcc
// folds them to for this target.
func (st *symTable) evalBitBuiltin(name string, n *Node) (constVal, bool) {
	width, base := 32, name
	if b, ok := strings.CutPrefix(name, "bswap"); ok {
		base = "bswap"
		switch b {
		case "16":
			width = 16
		case "32":
		case "64":
			width = 64
		default:
			return constVal{}, false
		}
	} else if b, ok := strings.CutSuffix(name, "ll"); ok {
		width, base = 64, b
	} else if b, ok := strings.CutSuffix(name, "l"); ok {
		width, base = 64, b
	}
	switch base {
	case "bswap", "clz", "ctz", "popcount", "parity", "ffs", "clrsb":
	default:
		return constVal{}, false
	}
	if len(n.Children) != 1 {
		return constVal{}, false
	}
	v, ok := st.evalConst(n.Children[0])
	if ok && !v.isAddr() {
		v, ok = v.convert(n.Children[0].Type, TypeLong)
	}
	if !ok || v.isAddr() {
		return constVal{}, false
	}
	x := uint64(v.ival) << (64 - width) >> (64 - width) // the argument as the unsigned parameter
	var result int
	switch base {
	case "bswap":
		return intConst(int64(bits.ReverseBytes64(x) >> (64 - width)))
	case "clz":
		result = bits.LeadingZeros64(x) - (64 - width)
	case "ctz":
		result = min(bits.TrailingZeros64(x), width)
	case "popcount":
		result = bits.OnesCount64(x)
	case "parity":
		result = bits.OnesCount64(x) & 1
	case "ffs":
		if x != 0 {
			result = bits.TrailingZeros64(x) + 1
		}
		return intConst(int64(result))
	case "clrsb":
		signed := int64(x<<(64-width)) >> (64 - width)
		if signed < 0 {
			signed = ^signed
		}
		return intConst(int64(bits.LeadingZeros64(uint64(signed)) - (64 - width) - 1))
	}
	return intConst(int64(result))
}
