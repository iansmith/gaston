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
	"strings"
)

const builtinPrefix = "__builtin_"

// libraryBuiltins maps the name after __builtin_ to the prototype of the
// library function it stands for, used when the program declares none itself:
// the result, then the parameters. v void, p void *, s char *, i int, l long,
// z size_t, f float, d double, e long double, . the variable arguments.
var libraryBuiltins = map[string]string{
	"abort": "v", "exit": "vi", "_Exit": "vi",

	"malloc": "pz", "calloc": "pzz", "realloc": "ppz", "free": "vp",

	"memcpy": "pppz", "memmove": "pppz", "memset": "ppiz", "memchr": "ppiz", "memcmp": "ippz",
	"strlen": "zp", "strdup": "sp",
	"strcmp": "ipp", "strncmp": "ippz",
	"strcpy": "spp", "strncpy": "sppz", "strcat": "spp", "strncat": "sppz",
	"strchr": "spi", "strrchr": "spi", "strstr": "spp",

	"printf": "ip.", "fprintf": "ipp.", "sprintf": "ipp.", "snprintf": "ipzp.",
	"puts": "ip", "putchar": "ii",

	"abs": "ii", "labs": "ll", "llabs": "ll",
	"copysignf": "fff",
}

// builtinSig is the FuncSig that a libraryBuiltins prototype spells.
func builtinSig(name, proto string) *FuncSig {
	kind := func(c byte) (TypeKind, *CType) {
		switch c {
		case 'p':
			return TypePtr, leafCType(TypeVoid)
		case 's':
			return TypePtr, leafCType(TypeChar)
		case 'i':
			return TypeInt, nil
		case 'l':
			return TypeLong, nil
		case 'z':
			return TypeUnsignedLong, nil
		case 'f':
			return TypeFloat, nil
		case 'd':
			return TypeDouble, nil
		case 'e':
			return longDoubleCType().Kind, nil
		}
		return TypeVoid, nil
	}
	sig := &FuncSig{Name: name, IsExtern: true}
	sig.ReturnType, sig.ReturnPointee = kind(proto[0])
	for i := 1; i < len(proto); i++ {
		if proto[i] == '.' {
			sig.IsVariadic = true
			break
		}
		t, pointee := kind(proto[i])
		sig.Params = append(sig.Params, t)
		sig.ParamPointees = append(sig.ParamPointees, pointee)
	}
	return sig
}

// registerBuiltins predeclares the builtins that genBuiltin expands, and the
// one irgen.go implements that semcheck.go does not predeclare.
func registerBuiltins(st *symTable) {
	for name, proto := range map[string]string{
		"trap": "v", "prefetch": "vp.", "return_address": "pi",
		"expect_with_probability": "llld",
		"assume_aligned":          "ppz.",
		"parity": "ii", "parityl": "il", "parityll": "il",
		"clrsb": "ii", "clrsbl": "il", "clrsbll": "il",
		"alloca": "pz",
		// gcc expands these inline; not every C library has all of them.
		"fabs": "dd", "fabsf": "ff", "fabsl": "ee",
		"fmax": "ddd", "fmaxf": "fff", "fmaxl": "eee",
	} {
		st.funcs[builtinPrefix+name] = builtinSig(builtinPrefix+name, proto)
	}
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
	switch n.Name {
	case builtinPrefix + "constant_p":
		if len(n.Children) != 1 {
			return fail("'%s' expects 1 arg", n.Name)
		}
		// The argument is not evaluated: only whether it is a constant counts.
		checkExpr(n.Children[0], st, errs)
		v, ok := st.evalConst(n.Children[0])
		answer := 0
		if ok && (!v.isAddr() || v.lit != nil) {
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
		ct := typeOf(n.Children[0])
		class := 1 // every integer type, char, _Bool and enums included
		switch {
		case isFPType(ct.Kind):
			class = 8
		case isPtrType(ct.Kind) || ct.Kind == TypeIntArray || ct.Kind == TypeFuncPtr:
			class = 5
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
		chosen := n.Children[2]
		if v.isTrue() {
			chosen = n.Children[1]
		}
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
	switch name {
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

// unqualified returns ct without its top-level qualifiers.
func unqualified(ct *CType) *CType {
	if !ct.Const {
		return ct
	}
	c := *ct
	c.Const = false
	return &c
}

// typesCompatible reports whether a and b are compatible types (C11 6.2.7),
// as __builtin_types_compatible_p has it. long and long long are one type
// here, and an enumerated type is known as such only where it is written, not
// as the type of an expression.
func typesCompatible(a, b *CType) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.EnumID != 0 && b.EnumID != 0 && a.EnumID != b.EnumID {
		return false
	}
	plain := func(ct *CType) *CType {
		switch {
		case ct.Kind == TypeCharPtr:
			return ptrCType(leafCType(TypeChar))
		case ct.Kind == TypeInt && ct.UnsignedEnum:
			return leafCType(TypeUnsignedInt) // the type gcc gives such an enum
		}
		return ct
	}
	a, b = plain(a), plain(b)
	if a.IsFuncType || b.IsFuncType {
		return a.IsFuncType && b.IsFuncType && funcTypesCompatible(a.Fn, b.Fn)
	}
	if a.Kind != b.Kind || a.Const != b.Const {
		return false
	}
	switch a.Kind {
	case TypeStruct:
		return a.Tag == b.Tag
	case TypeIntArray:
		sized := a.Len >= 0 && b.Len >= 0 && a.SizeVar == "" && b.SizeVar == ""
		return (!sized || a.Len == b.Len) && typesCompatible(a.Pointee, b.Pointee)
	case TypePtr, TypeFuncPtr:
		if a.Pointee == nil || b.Pointee == nil {
			return a.Kind == TypeFuncPtr // a function type that is not known
		}
		return typesCompatible(a.Pointee, b.Pointee)
	}
	return true
}

func funcTypesCompatible(a, b *FuncType) bool {
	if a == nil || b == nil {
		return true // not known
	}
	if !typesCompatible(unqualified(a.Ret), unqualified(b.Ret)) {
		return false
	}
	if a.NoProto || b.NoProto {
		return !a.Variadic && !b.Variadic
	}
	if a.Variadic != b.Variadic || len(a.Params) != len(b.Params) {
		return false
	}
	for i := range a.Params {
		if !typesCompatible(unqualified(a.Params[i]), unqualified(b.Params[i])) {
			return false
		}
	}
	return true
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
	return constVal{}, false
}
