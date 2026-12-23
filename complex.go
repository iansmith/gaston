package main

import (
	"fmt"
	"math"
	"strings"
)

// complex.go: the complex types (C11 6.2.5p11-13, GNU C for the rest).
//
// A complex type is, for layout, storage and the calling convention, a struct
// of two members of its real type: that is what C11 6.2.5p13 says about its
// representation, and AAPCS64 passes it as the homogeneous aggregate that such
// a struct is. So the type "double _Complex" is the predeclared struct with
// the tag "_Complex double", which no program can spell, and everything that
// lays out, copies, passes and returns structs handles complex values
// unchanged. As for any struct, the value of a complex expression in the IR is
// the address of its storage.
//
// What makes the type arithmetic is in this file: the type specifiers and
// constants, the conversions, the operators, __real__ and __imag__, and the
// folding of constants. Every conversion between a complex type and another
// type is made an explicit cast node by semcheck (convertComplex), so that
// irgen meets complex values only as operands of the operators it asks this
// file about, and of casts.
//
// long double _Complex has two long double parts: 32 bytes with 16-byte
// alignment by default, and with -mlong-double-64, where long double is
// double, the layout of double _Complex while remaining a distinct type.
//
// _Complex integer types (GNU C) and _Imaginary (which gcc does not have
// either) are errors.

const (
	complexFloatTag      = "_Complex float"
	complexDoubleTag     = "_Complex double"
	complexLongDoubleTag = "_Complex long double"

	// The members of the three structs, and the operators that select them.
	realMember = "__real__"
	imagMember = "__imag__"
)

var complexTags = []string{complexFloatTag, complexDoubleTag, complexLongDoubleTag}

// ── types ─────────────────────────────────────────────────────────────────────

// isLongDouble reports whether ct is long double, under either representation.
func isLongDouble(ct *CType) bool {
	return ct.Kind == TypeLongDouble || ct.Kind == TypeDouble && ct.Alt
}

// complexCType returns the complex type whose parts have the floating type
// real, or nil if real is no floating type.
func complexCType(real *CType) *CType {
	switch {
	case real == nil:
	case real.Kind == TypeFloat:
		return structCType(complexFloatTag)
	case isLongDouble(real):
		return structCType(complexLongDoubleTag)
	case real.Kind == TypeDouble:
		return structCType(complexDoubleTag)
	}
	return nil
}

// complexPart returns the type of the parts of the complex type with the given
// struct tag, or nil if the tag is that of a real struct or union.
func complexPart(tag string) *CType {
	switch tag {
	case complexFloatTag:
		return leafCType(TypeFloat)
	case complexDoubleTag:
		return leafCType(TypeDouble)
	case complexLongDoubleTag:
		return longDoubleCType()
	}
	return nil
}

func isComplexCT(ct *CType) bool {
	return ct != nil && ct.Kind == TypeStruct && complexPart(ct.Tag) != nil
}

// isComplex reports whether the declaration or checked expression n has a
// complex type.
func isComplex(n *Node) bool {
	return n != nil && n.Type == TypeStruct && complexPart(n.StructTag) != nil
}

// isArithCT reports whether ct is a real arithmetic type.
func isArithCT(ct *CType) bool {
	_, scalar := scalarSize(ct.Kind)
	return scalar && !isPtrType(ct.Kind)
}

// addComplexDefs predeclares the structs behind the complex types.
func addComplexDefs(defs map[string]*StructDef) {
	for _, tag := range complexTags {
		part := complexPart(tag)
		def := &Node{Kind: KindStructDef, Name: tag, Children: []*Node{
			ctNode(KindVarDecl, part, realMember),
			ctNode(KindVarDecl, part, imagMember),
		}}
		defs[tag] = buildStructDef(def, nil, nil)
	}
}

// typeName describes the type of a complex or arithmetic operand in a message.
func complexTypeName(ct *CType) string {
	switch {
	case isComplexCT(ct):
		return "a complex value"
	case ct.Kind == TypeStruct:
		return "a struct or union"
	case ct.Kind == TypeVoid:
		return "void"
	}
	return typeClass(ct.Kind)
}

// ── lexer and declaration specifiers ──────────────────────────────────────────

// complexWord returns the token of a keyword of the complex types, 0 if word
// is none.
func (l *lexer) complexWord(word string, lval *yySymType) int {
	switch word {
	case "_Complex", "__complex__", "__complex":
		return COMPLEX
	case "__real__", "__real":
		lval.sval = realMember
		return PARTOP
	case "__imag__", "__imag":
		lval.sval = imagMember
		return PARTOP
	case "_Imaginary":
		l.Error("_Imaginary types are not supported")
		return l.lex(lval)
	}
	return 0
}

// imaginarySuffix consumes the suffix of an imaginary constant (a GNU
// extension) at the current position, before or after the other suffixes.
func (l *lexer) imaginarySuffix() bool {
	if l.pos < len(l.src) && strings.IndexByte("iIjJ", l.src[l.pos]) >= 0 {
		l.pos++
		return true
	}
	return false
}

// imaginaryNode builds the imaginary constant v with parts of type kind.
func imaginaryNode(pos srcPos, v float64, kind TypeKind) *Node {
	part := func(v float64) *Node { return fnumNode(pos, v, kind) }
	return &Node{Pos: pos, Kind: KindCall, Name: builtinPrefix + "complex", Children: []*Node{part(0), part(v)}}
}

// complexSpecifiers returns the type denoted by a multiset of type keywords
// that has _Complex in it, or nil if there is none. As in GNU C, _Complex
// alone is double _Complex.
func complexSpecifiers(count map[int]int) *CType {
	if count[COMPLEX] > 1 {
		return nil
	}
	if len(count) == 1 {
		return structCType(complexDoubleTag)
	}
	rest := make(map[int]int)
	for tok, n := range count {
		if tok != COMPLEX {
			rest[tok] = n
		}
	}
	return complexCType(arithmeticType(rest))
}

// invalidSpecifiers is the message for type keywords that denote no type.
func invalidSpecifiers(count map[int]int) string {
	if count[COMPLEX] == 1 {
		rest := make(map[int]int)
		for tok, n := range count {
			if tok != COMPLEX {
				rest[tok] = n
			}
		}
		if ct := arithmeticType(rest); ct != nil && ct.Kind != TypeVoid {
			return "_Complex integer types are not supported"
		}
	}
	return "invalid combination of type specifiers"
}

// ── type checking ─────────────────────────────────────────────────────────────

// commonComplex returns the type of an arithmetic operation on operands of
// types a and b, one of which is complex (C11 6.3.1.8): the complex type whose
// parts have the common real type. It returns nil if neither is complex or one
// is not arithmetic.
func commonComplex(a, b *CType) *CType {
	real := func(ct *CType) (*CType, int) {
		if isComplexCT(ct) {
			ct = complexPart(ct.Tag)
		} else if !isArithCT(ct) {
			return nil, 0
		}
		switch {
		case isLongDouble(ct):
			return ct, 3
		case ct.Kind == TypeDouble:
			return ct, 2
		case ct.Kind == TypeFloat:
			return ct, 1
		}
		return ct, 0 // an integer
	}
	ra, ranka := real(a)
	rb, rankb := real(b)
	if ra == nil || rb == nil || !isComplexCT(a) && !isComplexCT(b) {
		return nil
	}
	if rankb > ranka {
		ra = rb
	}
	return complexCType(ra)
}

// convertComplex converts the checked expression *e as if by assignment to
// the type to, if one of the two types is complex: *e becomes a cast, which is
// also returned. An expression of any other type, or of the type to itself, is
// left alone. what describes the conversion in a message.
func (st *symTable) convertComplex(e **Node, to *CType, what string, errs *[]string) *Node {
	from := decay(typeOf(*e))
	fc, tc := isComplexCT(from), isComplexCT(to)
	switch {
	case !fc && !tc, fc && tc && from.Tag == to.Tag:
		return *e
	case tc && !fc && !isArithCT(from):
		*errs = append(*errs, fmt.Sprintf("%s: %s used where a complex value was expected", what, complexTypeName(from)))
		return *e
	case fc && !tc && !isArithCT(to):
		*errs = append(*errs, fmt.Sprintf("%s: a complex value cannot be converted to %s", what, complexTypeName(to)))
		return *e
	}
	c := &Node{Kind: KindCast, Pos: (*e).Pos, Children: []*Node{*e}}
	setType(c, unqualified(to))
	*e = c
	return c
}

// checkComplexCast checks a cast of n to the type to if either type is
// complex, and reports whether it did.
func (st *symTable) checkComplexCast(n *Node, to *CType, errs *[]string) bool {
	from := decay(typeOf(n))
	switch {
	case isComplexCT(to):
		if !isComplexCT(from) && !isArithCT(from) {
			*errs = append(*errs, fmt.Sprintf("cast: %s used where a complex value was expected", complexTypeName(from)))
		}
		return true
	case !isComplexCT(from):
		return false
	case to.Kind == TypeVoid || isArithCT(to):
		return true
	case isPtrType(to.Kind):
		*errs = append(*errs, "cast: a complex value cannot be converted to a pointer")
		return true
	}
	return false
}

// complexUnary types the unary expression n, whose operand has been checked,
// if it is __real__ or __imag__, or + - ~ of a complex operand. done reports
// that it was one of these.
func (st *symTable) complexUnary(n *Node, errs *[]string) (t TypeKind, done bool) {
	e := n.Children[0]
	ct := decay(typeOf(e))
	if n.Op != realMember && n.Op != imagMember {
		if !isComplexCT(ct) || n.Op == "!" {
			return 0, false
		}
		return setType(n, unqualified(ct)), true // ~z is the conjugate
	}
	switch {
	case isComplexCT(ct):
		// A member of the struct, and an lvalue if the operand is one. A part
		// of an atomic object is not atomic, as in gcc.
		part := qualified(complexPart(ct.Tag), ct.quals()&^qualAtomic)
		*n = Node{Kind: KindFieldAccess, Op: ".", Name: n.Op, Pos: n.Pos, Children: []*Node{e}}
		return setType(n, part), true
	case !isArithCT(ct):
		*errs = append(*errs, fmt.Sprintf("invalid operand of %s: %s", n.Op, complexTypeName(ct)))
		n.Type = TypeInt
		return TypeInt, true
	case n.Op == realMember:
		*n = *e // the real part of a real value is the value
		return n.Type, true
	}
	// The imaginary part of a real value: zero, once the operand is evaluated.
	zero := &Node{Kind: KindNum, Type: TypeInt, Pos: n.Pos}
	if isFPType(ct.Kind) {
		zero = &Node{Kind: KindFNum, Pos: n.Pos}
	}
	setType(zero, unqualified(ct))
	if _, constant := st.evalConst(e); constant {
		*n = *zero
		return n.Type, true
	}
	*n = Node{Kind: KindCommaExpr, Pos: n.Pos, Children: []*Node{e, zero}}
	return setType(n, unqualified(ct)), true
}

// complexBinOp returns the type of the binary operation n, whose operands
// have been checked, if one of them is complex, else nil. It reports operators
// that complex operands do not have.
func (st *symTable) complexBinOp(n *Node, errs *[]string) *CType {
	lct, rct := decay(typeOf(n.Children[0])), decay(typeOf(n.Children[1]))
	if !isComplexCT(lct) && !isComplexCT(rct) {
		return nil
	}
	ct := commonComplex(lct, rct)
	switch n.Op {
	case "+", "-", "*", "/":
	case "==", "!=":
		if ct != nil {
			return leafCType(TypeInt)
		}
	default:
		ct = nil
	}
	if ct == nil {
		*errs = append(*errs, fmt.Sprintf("invalid operands of %s: %s and %s", n.Op, complexTypeName(lct), complexTypeName(rct)))
		return leafCType(TypeInt)
	}
	return ct
}

// complexTernary converts the arms of the conditional expression n to their
// common type if one of them is complex and the other arithmetic, and returns
// that type, else nil.
func (st *symTable) complexTernary(n *Node, errs *[]string) *CType {
	ct := commonComplex(decay(typeOf(n.Children[1])), decay(typeOf(n.Children[2])))
	if ct != nil {
		st.convertComplex(&n.Children[1], ct, "conditional expression", errs)
		st.convertComplex(&n.Children[2], ct, "conditional expression", errs)
	}
	return ct
}

// checkBuiltinComplex types __builtin_complex(re, im), which is also how an
// imaginary constant is spelled in the tree.
func (st *symTable) checkBuiltinComplex(n *Node, errs *[]string) TypeKind {
	fail := func(msg string) TypeKind {
		*errs = append(*errs, "'"+n.Name+"' "+msg)
		n.Type = TypeInt
		return TypeInt
	}
	if len(n.Children) != 2 {
		return fail(fmt.Sprintf("expects 2 args, got %d", len(n.Children)))
	}
	for _, arg := range n.Children {
		checkExpr(arg, st, errs)
	}
	re, im := unqualified(typeOf(n.Children[0])), unqualified(typeOf(n.Children[1]))
	switch {
	case !isFPType(re.Kind) || !isFPType(im.Kind):
		return fail("operand not of real binary floating-point type")
	case !compatible(re, im):
		return fail("operands of different types")
	}
	return setType(n, complexCType(re))
}

// ── constant expressions ──────────────────────────────────────────────────────

func complexConst(re, im float64) constVal {
	return constVal{isFP: true, cplx: true, fval: re, imag: im}
}

// constOperand is an operand of a complex operation: a complex value, or a
// real one that the operation does not convert to complex.
type constOperand struct {
	re, im float64
	real   bool
}

// evalComplexConst evaluates n if it is one of the constant expressions that
// have a complex value or operand. done reports that it was one, ok that it is
// constant.
func (st *symTable) evalComplexConst(n *Node) (v constVal, ok, done bool) {
	switch n.Kind {
	case KindCall:
		if n.Name != builtinPrefix+"complex" || len(n.Children) != 2 || !isComplex(n) {
			return v, false, false
		}
		re, reOK := st.evalConst(n.Children[0])
		im, imOK := st.evalConst(n.Children[1])
		if !reOK || !imOK || !re.isFP || !im.isFP {
			return v, false, true
		}
		return complexConst(re.fval, im.fval), true, true

	case KindCast:
		e := n.Children[0]
		if !isComplex(n) && !isComplex(e) {
			return v, false, false
		}
		x, ok := st.evalConst(e)
		if !ok {
			return v, false, true
		}
		if !isComplex(n) { // the real part, converted
			switch n.Type {
			case TypeVoid:
				return v, false, true
			case TypeBool:
				v, ok = boolConst(x.isTrue())
				return v, ok, true
			}
			v, ok = constVal{isFP: true, fval: x.fval}.convert(complexPart(e.StructTag).Kind, n.Type)
			return v, ok, true
		}
		kind := complexPart(n.StructTag).Kind
		if isComplex(e) {
			return complexConst(roundFP(x.fval, kind), roundFP(x.imag, kind)), true, true
		}
		if x, ok = x.convert(e.Type, kind); !ok || !x.isFP {
			return v, false, true
		}
		return complexConst(x.fval, 0), true, true

	case KindUnary:
		if !isComplex(n.Children[0]) || n.Op == "!" {
			return v, false, false
		}
		x, ok := st.evalConst(n.Children[0])
		switch n.Op {
		case "-":
			x.fval, x.imag = -x.fval, -x.imag
		case "~":
			x.imag = -x.imag
		}
		return x, ok, true

	case KindFieldAccess:
		if n.Op != "." || !isComplex(n.Children[0]) {
			return v, false, false
		}
		x, ok := st.evalConst(n.Children[0])
		if n.Name == imagMember {
			x.fval = x.imag
		}
		return constVal{isFP: true, fval: x.fval}, ok, true

	case KindBinOp:
		ln, rn := n.Children[0], n.Children[1]
		ct := commonComplex(decay(typeOf(ln)), decay(typeOf(rn)))
		if ct == nil {
			return v, false, false
		}
		kind := complexPart(ct.Tag).Kind
		operand := func(e *Node) (o constOperand, ok bool) {
			x, ok := st.evalConst(e)
			if !ok {
				return o, false
			}
			if isComplex(e) {
				return constOperand{re: roundFP(x.fval, kind), im: roundFP(x.imag, kind)}, true
			}
			x, ok = x.convert(e.Type, kind)
			return constOperand{re: x.fval, real: true}, ok && x.isFP
		}
		a, aOK := operand(ln)
		b, bOK := operand(rn)
		if !aOK || !bOK {
			return v, false, true
		}
		switch n.Op {
		case "==":
			v, ok = boolConst(a.re == b.re && a.im == b.im)
		case "!=":
			v, ok = boolConst(a.re != b.re || a.im != b.im)
		case "+", "-", "*", "/":
			re, im := foldComplex(n.Op, kind, a, b)
			v, ok = complexConst(re, im), true
		}
		return v, ok, true
	}
	return v, false, false
}

// foldComplex computes "a op b" for parts of the floating type kind. The
// operations with one real operand are those of complexArith, which see.
func foldComplex(op string, kind TypeKind, a, b constOperand) (re, im float64) {
	f := func(op string, x, y float64) float64 { return foldFP(op, kind, x, y) }
	switch {
	case op == "+" || op == "-":
		re = f(op, a.re, b.re)
		switch {
		case b.real:
			im = a.im
		case a.real && op == "+":
			im = b.im
		case a.real:
			im = -b.im
		default:
			im = f(op, a.im, b.im)
		}
		return re, im
	case b.real:
		return f(op, a.re, b.re), f(op, a.im, b.re)
	case a.real && op == "*":
		return f(op, a.re, b.re), f(op, a.re, b.im)
	}
	if a.real {
		a.im = 0
	}
	if op == "*" {
		return mpcMul(kind, a, b)
	}
	return mpcDiv(kind, a, b)
}

// putComplexConst stores a folded complex constant in the initial data of an
// object of the complex type with the given tag.
func putComplexConst(buf []byte, tag string, v constVal) {
	part := complexPart(tag)
	size, _ := scalarSize(part.Kind)
	for i, f := range []float64{v.fval, v.imag} {
		bits, n := math.Float64bits(f), 8
		if part.Kind == TypeFloat {
			bits, n = uint64(math.Float32bits(float32(f))), 4
		}
		for j := 0; j < n; j++ {
			buf[i*size+j] = byte(bits >> (8 * uint(j)))
		}
	}
}

// ── IR ────────────────────────────────────────────────────────────────────────

// complexOperand is an operand of a complex operation in the IR: the parts,
// converted to the floating type the operation is done in, of a complex value,
// or a real value (re) that the operation does not convert to complex.
type complexOperand struct {
	re, im IRAddr
	real   bool
	// named says that a real operand is a variable or a constant. It decides
	// only the order of the operands of an addition, see complexArith.
	named bool
}

// complexParts loads the parts of the complex value addr of the type tag.
func (g *irGen) complexParts(addr IRAddr, tag string) (re, im IRAddr) {
	part := complexPart(tag)
	base := g.aggregatePtr(addr)
	return g.loadMem(base, 0, part.Kind), g.loadMem(base, g.sizeof(part), part.Kind)
}

// newComplex returns a new complex value of the type tag with the given parts.
func (g *irGen) newComplex(tag string, re, im IRAddr) IRAddr {
	part := complexPart(tag)
	slot := g.allocStructSlot(tag)
	base := g.aggregatePtr(slot)
	g.storeMem(base, 0, part.Kind, re)
	g.storeMem(base, g.sizeof(part), part.Kind, im)
	return slot
}

// complexOperandOf makes val, the value of n, an operand of an operation on
// parts of the floating type kind.
func (g *irGen) complexOperandOf(val IRAddr, n *Node, kind TypeKind) complexOperand {
	if !isComplex(n) {
		named := n.Kind == KindVar || n.Kind == KindNum || n.Kind == KindFNum
		return complexOperand{re: g.convert(val, n.Type, kind), real: true, named: named}
	}
	from := complexPart(n.StructTag).Kind
	re, im := g.complexParts(val, n.StructTag)
	return complexOperand{re: g.convert(re, from, kind), im: g.convert(im, from, kind)}
}

// genComplexCast generates the cast n to or from a complex type.
func (g *irGen) genComplexCast(n *Node) IRAddr {
	e := n.Children[0]
	val := g.genExpr(e)
	switch {
	case !isComplex(n):
		// The imaginary part is discarded; _Bool asks whether the value is 0.
		if n.Type == TypeVoid {
			return val
		}
		if n.Type == TypeBool {
			return g.complexNonzero(val, e.StructTag)
		}
		re, _ := g.complexParts(val, e.StructTag)
		return g.convert(re, complexPart(e.StructTag).Kind, n.Type)
	case !isComplex(e):
		kind := complexPart(n.StructTag).Kind
		return g.newComplex(n.StructTag, g.convert(val, e.Type, kind), g.fpConst(0))
	case e.StructTag == n.StructTag:
		return val
	}
	o := g.complexOperandOf(val, e, complexPart(n.StructTag).Kind)
	return g.newComplex(n.StructTag, o.re, o.im)
}

// complexNonzero returns 1 if the complex value compares unequal to 0, else 0.
func (g *irGen) complexNonzero(val IRAddr, tag string) IRAddr {
	re, im := g.complexParts(val, tag)
	kind := complexPart(tag).Kind
	return g.binTemp(IRBitOr, g.genNonzero(re, kind), g.genNonzero(im, kind))
}

// genComplexUnary generates + - ~ of a complex operand.
func (g *irGen) genComplexUnary(n *Node) IRAddr {
	val := g.genExpr(n.Children[0])
	if n.Op == "+" {
		return val
	}
	neg := func(v IRAddr) IRAddr {
		dst := g.newTemp()
		g.emit(Quad{Op: IRFNeg, Dst: dst, Src1: v})
		return dst
	}
	re, im := g.complexParts(val, n.StructTag)
	if n.Op == "-" {
		re = neg(re)
	}
	return g.newComplex(n.StructTag, re, neg(im))
}

// genComplexBinOp generates the arithmetic or equality operator n, one of whose
// operands is complex.
func (g *irGen) genComplexBinOp(n *Node) IRAddr {
	ln, rn := n.Children[0], n.Children[1]
	ct := commonComplex(decay(typeOf(ln)), decay(typeOf(rn)))
	kind := complexPart(ct.Tag).Kind
	l, r := g.genExpr(ln), g.genExpr(rn)
	a, b := g.complexOperandOf(l, ln, kind), g.complexOperandOf(r, rn, kind)
	if isComparison(n.Op) {
		return g.complexEqual(n.Op, kind, a, b)
	}
	return g.complexArith(n.Op, ct.Tag, a, b)
}

// complexEqual generates == or != of two operands with parts of type kind.
func (g *irGen) complexEqual(op string, kind TypeKind, a, b complexOperand) IRAddr {
	zero := func(o complexOperand) IRAddr {
		if o.real {
			return g.fpConst(0)
		}
		return o.im
	}
	re := g.genArith(op, kind, a.re, b.re)
	im := g.genArith(op, kind, zero(a), zero(b))
	if op == "==" {
		return g.binTemp(IRBitAnd, re, im)
	}
	return g.binTemp(IRBitOr, re, im)
}

// complexArith generates "a op b" in the complex type tag. As in gcc, a real
// operand is not converted to complex, whose imaginary zero would change the
// sign of zeros and make NaNs of infinities, except as the dividend of a
// complex divisor:
//
//	(a+bi) ± x = (a±x) + bi      x + (c+di) = (x+c) + di    x - (c+di) = (x-c) - di
//	(a+bi) * x = xa + xbi        x * (c+di) = xc + xdi      (a+bi) / x = a/x + (b/x)i
//
// The order of the operands of an addition and of a multiplication shows when
// both are NaNs: the result is the first one. gcc multiplies with the real
// operand first, and adds a variable or a constant on the left as if it were on
// the right. Beyond that its order depends on how it expands the expression (it
// differs between "z + x" and "z += x"), and is followed here only as far as
// testdata/complex/arith.c and nanorder.c go.
func (g *irGen) complexArith(op, tag string, a, b complexOperand) IRAddr {
	kind := complexPart(tag).Kind
	f := func(op string, x, y IRAddr) IRAddr { return g.genArith(op, kind, x, y) }
	neg := func(v IRAddr) IRAddr {
		dst := g.newTemp()
		g.emit(Quad{Op: IRFNeg, Dst: dst, Src1: v})
		return dst
	}
	switch {
	case op == "+" || op == "-":
		re := f(op, a.re, b.re)
		if op == "+" && a.named {
			re = f(op, b.re, a.re)
		}
		switch {
		case b.real:
			return g.newComplex(tag, re, a.im)
		case a.real && op == "+":
			return g.newComplex(tag, re, b.im)
		case a.real:
			return g.newComplex(tag, re, neg(b.im))
		}
		return g.newComplex(tag, re, f(op, a.im, b.im))
	case b.real && op == "*":
		return g.newComplex(tag, f(op, b.re, a.re), f(op, b.re, a.im))
	case b.real:
		return g.newComplex(tag, f(op, a.re, b.re), f(op, a.im, b.re))
	case a.real && op == "*":
		return g.newComplex(tag, f(op, a.re, b.re), f(op, a.re, b.im))
	case a.real:
		a.im = g.fpConst(0)
	}
	return g.complexLibCall(op, tag, a, b)
}

// genComplexUpdate is genUpdate for "lv op= val" where either side is complex,
// and for ++ and -- of a complex object.
func (g *irGen) genComplexUpdate(lv lval, lhs *Node, op string, val IRAddr, rhs *Node, post bool) IRAddr {
	old := g.loadLVal(lv)
	if post {
		// The value must survive the store.
		re, im := g.complexParts(old, lhs.StructTag)
		old = g.newComplex(lhs.StructTag, re, im)
	}
	res := g.storeLVal(lv, g.complexUpdated(old, lhs, op, val, rhs))
	if post {
		return old
	}
	return res
}

// complexUpdated returns "old op val" in the type of lhs, where old is a value
// of that type, rhs the node val came from, and either type is complex. An
// atomic object gets its new value from here too (atomictype.go).
func (g *irGen) complexUpdated(old IRAddr, lhs *Node, op string, val IRAddr, rhs *Node) IRAddr {
	ct := commonComplex(decay(typeOf(lhs)), decay(typeOf(rhs)))
	kind := complexPart(ct.Tag).Kind
	a, b := g.complexOperandOf(old, lhs, kind), g.complexOperandOf(val, rhs, kind)
	if op == "+" && b.real {
		// "z += x" adds as "x + z" with x not named does, as gcc's does.
		a, b = b, a
		a.named = false
	}
	res := g.complexArith(op, ct.Tag, a, b)
	// Back to the type of lhs.
	switch {
	case !isComplex(lhs):
		re, _ := g.complexParts(res, ct.Tag)
		res = g.convert(re, kind, lhs.Type)
	case lhs.StructTag != ct.Tag:
		to := complexPart(lhs.StructTag).Kind
		re, im := g.complexParts(res, ct.Tag)
		res = g.newComplex(lhs.StructTag, g.convert(re, kind, to), g.convert(im, kind, to))
	}
	return res
}

// genBuiltinComplex generates __builtin_complex(re, im).
func (g *irGen) genBuiltinComplex(n *Node) IRAddr {
	re := g.genExpr(n.Children[0])
	im := g.genExpr(n.Children[1])
	return g.newComplex(n.StructTag, re, im)
}
