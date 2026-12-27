package main

// quadgen.go — operations on binary128 values, the long double of -musl, in IR.
//
// A value of TypeQuad is an object of 16 bytes in the frame, as a 128-bit
// integer is, or a constant (AddrFConst). AArch64 has no instructions for the
// type: arithmetic, comparisons and conversions are calls of the functions
// that libgcc has for them, which gcc calls too and which the linker supplies
// (quadrt.go). What concerns the sign or the class of a value looks at the bits.

// isWide reports whether a value of type t is a 16-byte object of the frame
// that quads name, and not a register's worth.
func isWide(t TypeKind) bool { return is128(t) || t == TypeQuad }

// quadCall calls the function name, whose arguments have the type from, and
// returns the result, of type to.
func (g *irGen) quadCall(name string, to, from TypeKind, args ...IRAddr) IRAddr {
	op := IRParam
	if isFPType(from) {
		op = IRFParam
	}
	for _, a := range args {
		g.emit(Quad{Op: op, Src1: a, TypeHint: from})
	}
	dst := g.callResult(to)
	g.emit(Quad{Op: IRCall, Extra: name, Dst: dst, Src1: constAddr(len(args)), TypeHint: to})
	return dst
}

// quadCompares are the functions behind the comparison operators: the operator
// holds if it holds between the result, an int, and 0.
var quadCompares = map[string]string{
	"==": "__eqtf2", "!=": "__netf2", "<": "__lttf2", "<=": "__letf2", ">": "__gttf2", ">=": "__getf2",
}

var quadOperators = map[string]string{
	"+": "__addtf3", "-": "__subtf3", "*": "__multf3", "/": "__divtf3",
}

// quadArith emits "l op r". The result of a comparison is an int.
func (g *irGen) quadArith(op string, l, r IRAddr) IRAddr {
	if fn, ok := quadCompares[op]; ok {
		return g.genArith(op, TypeInt, g.quadCall(fn, TypeInt, TypeQuad, l, r), constAddr(0))
	}
	return g.quadCall(quadOperators[op], TypeQuad, TypeQuad, l, r)
}

// convertToQuad converts val, of the arithmetic type from, to binary128. Every
// value of a type of up to 64 bits is one.
func (g *irGen) convertToQuad(val IRAddr, from TypeKind) IRAddr {
	switch {
	case isFPType(from):
		if val.Kind == AddrFConst && !val.FVal.isSignaling() {
			return val
		}
		return g.quadCall("__extenddftf2", TypeQuad, TypeDouble, val) // a float is held as a double
	case from == TypeInt128:
		return g.quadCall("__floattitf", TypeQuad, from, val)
	case from == TypeUint128:
		return g.quadCall("__floatuntitf", TypeQuad, from, val)
	case val.Kind == AddrConst:
		return g.fpConst(intToFPConst(int64(val.IVal), from, TypeQuad))
	case intBits(from) == 64 && (isUnsignedType(from) || isAddressType(from)):
		return g.quadCall("__floatunditf", TypeQuad, TypeUnsignedLong, val)
	case intBits(from) == 64:
		return g.quadCall("__floatditf", TypeQuad, TypeLong, val)
	case isUnsignedType(from):
		return g.quadCall("__floatunsitf", TypeQuad, TypeUnsignedInt, val)
	}
	return g.quadCall("__floatsitf", TypeQuad, TypeInt, val)
}

// convertFromQuad converts val, a binary128 value, to the type to.
func (g *irGen) convertFromQuad(val IRAddr, to TypeKind) IRAddr {
	if val.Kind == AddrFConst {
		switch v := val.FVal; {
		case isFPType(to):
			if r := roundFP(v, to); r.equal(v) || v.isNaN() && !v.isSignaling() {
				return g.fpConst(r)
			}
		case !is128(to):
			return constAddr(int(fpToIntConst(v, to)))
		}
	}
	switch to {
	case TypeFP16, TypeFloat16, TypeBF16:
		return g.convert(g.quadCall("__trunctfdf2", TypeDouble, TypeQuad, g.quadSticky(val)), TypeDouble, to)
	case TypeFloat:
		return g.quadCall("__trunctfsf2", to, TypeQuad, val)
	case TypeDouble, TypeLongDouble:
		return g.quadCall("__trunctfdf2", TypeDouble, TypeQuad, val)
	case TypeInt128:
		return g.quadCall("__fixtfti", to, TypeQuad, val)
	case TypeUint128:
		return g.quadCall("__fixunstfti", to, TypeQuad, val)
	}
	// As gcc converts to a type narrower than int: by way of int or unsigned.
	unsigned := isUnsignedType(to) || isAddressType(to)
	switch {
	case intBits(to) == 64 && unsigned:
		return g.quadCall("__fixunstfdi", TypeUnsignedLong, TypeQuad, val)
	case intBits(to) == 64:
		return g.quadCall("__fixtfdi", TypeLong, TypeQuad, val)
	case unsigned:
		return g.convert(g.quadCall("__fixunstfsi", TypeUnsignedInt, TypeQuad, val), TypeUnsignedInt, to)
	}
	return g.convert(g.quadCall("__fixtfsi", TypeInt, TypeQuad, val), TypeInt, to)
}

// quadBits emits the operation op on the bits of two binary128 values.
func (g *irGen) quadBits(op string, x, y IRAddr) IRAddr {
	return g.gen128Arith(op, TypeUint128, x, y)
}

func (g *irGen) quadNeg(x IRAddr) IRAddr {
	if x.Kind == AddrFConst {
		return g.fpConst(x.FVal.neg())
	}
	return g.quadBits("^", x, g.fpConst(quad{hi: quadSign}))
}

func (g *irGen) quadAbs(x IRAddr) IRAddr {
	return g.quadBits("&", x, g.fpConst(quad{lo: ^uint64(0), hi: ^uint64(quadSign)}))
}

// quadCopySign returns the magnitude of x with the sign of y.
func (g *irGen) quadCopySign(x, y IRAddr) IRAddr {
	return g.quadBits("|", g.quadAbs(x), g.quadBits("&", y, g.fpConst(quad{hi: quadSign})))
}

// quadClass returns the function that tells whether x is of a class of
// classifyBuiltin, with no exception for any value.
func (g *irGen) quadClass(x IRAddr) func(class string) IRAddr {
	magnitude := g.quadAbs(x)
	cmp := func(op string, y quad) IRAddr { return g.quadBits(op, magnitude, g.fpConst(y)) }
	inf, least := quadInf(false), fpMinNormal(TypeQuad)
	both := func(a, b IRAddr) IRAddr { return g.genArith("&", TypeInt, a, b) }
	return func(class string) IRAddr {
		switch class {
		case "isnan":
			return cmp(">", inf)
		case "isinf":
			return cmp("==", inf)
		case "isfinite":
			return cmp("<", inf)
		case "isnormal":
			return both(cmp(">=", least), cmp("<", inf))
		case "issubnormal":
			return both(cmp("!=", quad{}), cmp("<", least))
		case "iszero":
			return cmp("==", quad{})
		case "signbit":
			return g.quadBits(">=", x, g.fpConst(quad{hi: quadSign}))
		}
		panic("unknown classification " + class)
	}
}

// quadQuietCompare emits one of quietCompares: false for operands that are not
// ordered, which __unordtf2 finds out without an exception for a quiet NaN.
func (g *irGen) quadQuietCompare(name string, x, y IRAddr) IRAddr {
	unordered := g.quadCall("__unordtf2", TypeInt, TypeQuad, x, y)
	if name == "__builtin_isunordered" {
		return g.genArith("!=", TypeInt, unordered, constAddr(0))
	}
	op := map[string]string{
		"__builtin_isless": "<", "__builtin_islessequal": "<=", "__builtin_isgreater": ">",
		"__builtin_isgreaterequal": ">=", "__builtin_islessgreater": "!=",
	}[name]
	holds, end := g.newTemp(), g.newLabel()
	g.emit(Quad{Op: IRCopy, Dst: holds, Src1: constAddr(0)})
	g.emit(Quad{Op: IRJumpT, Src1: unordered, Extra: end})
	g.emit(Quad{Op: IRCopy, Dst: holds, Src1: g.quadArith(op, x, y)})
	g.emitLabel(end)
	return holds
}
