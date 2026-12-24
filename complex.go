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
// GNU C has complex types with integer parts as well, one for each integer
// type but _Bool: "_Complex int", "_Complex unsigned char". They are structs
// of two integers here too, which is how gcc lays them out and passes them
// (they are no homogeneous floating-point aggregates). complexint.go has what
// is particular to their arithmetic. _Imaginary, which gcc does not have
// either, is an error.

const (
	complexFloatTag      = "_Complex float"
	complexDoubleTag     = "_Complex double"
	complexLongDoubleTag = "_Complex long double"

	// The members of the structs, and the operators that select them.
	realMember = "__real__"
	imagMember = "__imag__"
)

// complexPartTypes are the types that the parts of a complex type can have.
// The struct behind the complex type has the tag "_Complex " and the name.
var complexPartTypes = []struct {
	name string
	kind TypeKind
	alt  bool // long long
}{
	{"float", TypeFloat, false},
	{"double", TypeDouble, false},
	{"long double", TypeLongDouble, false},
	{"char", TypeChar, false},
	{"signed char", TypeSignedChar, false},
	{"unsigned char", TypeUnsignedChar, false},
	{"short", TypeShort, false},
	{"unsigned short", TypeUnsignedShort, false},
	{"int", TypeInt, false},
	{"unsigned int", TypeUnsignedInt, false},
	{"long", TypeLong, false},
	{"unsigned long", TypeUnsignedLong, false},
	{"long long", TypeLong, true},
	{"unsigned long long", TypeUnsignedLong, true},
	{"__int128", TypeInt128, false},
	{"unsigned __int128", TypeUint128, false},
}

const complexTagPrefix = "_Complex "

// ── types ─────────────────────────────────────────────────────────────────────

// isLongDouble reports whether ct is long double, under either representation.
func isLongDouble(ct *CType) bool {
	return ct.Kind == TypeLongDouble || ct.Kind == TypeDouble && ct.Alt
}

// complexCType returns the complex type whose parts have the type real, or nil
// if real is not a floating type or an integer type other than _Bool. An
// enumerated type counts as the integer type it is compatible with.
func complexCType(real *CType) *CType {
	switch {
	case real == nil:
		return nil
	case isLongDouble(real):
		return structCType(complexLongDoubleTag)
	}
	longLong := real.Alt && intBits(real.Kind) == 64
	for _, t := range complexPartTypes {
		if t.kind == real.Kind && t.alt == longLong {
			return structCType(complexTagPrefix + t.name)
		}
	}
	return nil
}

// complexPart returns the type of the parts of the complex type with the given
// struct tag, or nil if the tag is that of a real struct or union.
func complexPart(tag string) *CType {
	if !strings.HasPrefix(tag, complexTagPrefix) {
		return nil
	}
	if tag == complexLongDoubleTag {
		return longDoubleCType()
	}
	for _, t := range complexPartTypes {
		if tag[len(complexTagPrefix):] == t.name {
			return &CType{Kind: t.kind, Alt: t.alt}
		}
	}
	return nil
}

// partKind returns the kind of the parts of the complex type with the tag.
func partKind(tag string) TypeKind { return complexPart(tag).Kind }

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
	for _, t := range complexPartTypes {
		tag := complexTagPrefix + t.name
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

// imaginarySuffixAgain consumes an imaginary suffix after the other suffix of
// a constant of the given kind, whose suffix starts at src[from], and returns
// whether the constant is imaginary; seen says that it had the suffix in front
// already, and a constant has it once.
func (l *lexer) imaginarySuffixAgain(seen bool, from int, kind string) bool {
	if !l.imaginarySuffix() {
		return seen
	}
	if seen {
		l.Error(fmt.Sprintf("invalid suffix \"%s\" on %s constant", l.src[from:l.pos], kind))
	}
	return true
}

// imaginaryNode builds an imaginary constant with parts of type kind, or of
// the long long type of that kind: v if the type is a floating one, else i.
func imaginaryNode(pos srcPos, v float64, i int, kind TypeKind, longLong bool) *Node {
	if !isFPType(kind) {
		return complexIntConst(pos, &CType{Kind: kind, Alt: longLong}, 0, int64(i))
	}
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
	return "invalid combination of type specifiers"
}

// ── type checking ─────────────────────────────────────────────────────────────

// commonComplex returns the type of an arithmetic operation on the checked
// operands a and b, one of which is complex (C11 6.3.1.8): the complex type
// whose parts have the common type of the parts of a complex operand and of
// the promoted type of a real one. It returns nil if neither is complex or one
// is not arithmetic.
func commonComplex(a, b *Node) *CType {
	real := func(n *Node) *CType {
		ct := decay(typeOf(n))
		switch {
		case isComplexCT(ct):
			return complexPart(ct.Tag)
		case !isArithCT(ct):
			return nil
		case isFPType(ct.Kind):
			return ct
		}
		t := promoted(n)
		return &CType{Kind: t.kind, Alt: t.alt}
	}
	ra, rb := real(a), real(b)
	if ra == nil || rb == nil || !isComplex(a) && !isComplex(b) {
		return nil
	}
	return complexCType(commonPart(ra, rb))
}

// commonPart returns the common type of the part types a and b, as gcc's
// c_common_type does: a floating type before an integer type and the wider
// integer type before the narrower, as for real operands. Two integer types of
// one width narrower than long, which the promotions would have made int in a
// real operation, give a if it is unsigned and b otherwise: "_Complex char"
// with "_Complex unsigned char" has the type of the left operand on AArch64.
func commonPart(a, b *CType) *CType {
	rank := func(ct *CType) int {
		switch {
		case isLongDouble(ct):
			return 3
		case ct.Kind == TypeDouble:
			return 2
		case ct.Kind == TypeFloat:
			return 1
		}
		return 0
	}
	if ra, rb := rank(a), rank(b); ra != 0 || rb != 0 {
		if rb > ra {
			return b
		}
		return a
	}
	switch wa, wb := intBits(a.Kind), intBits(b.Kind); {
	case wa > wb:
		return a
	case wb > wa:
		return b
	case wa == 64:
		kind := TypeLong
		if partUnsigned(a.Kind) || partUnsigned(b.Kind) {
			kind = TypeUnsignedLong
		}
		return &CType{Kind: kind, Alt: a.Alt || b.Alt}
	}
	if partUnsigned(a.Kind) {
		return a
	}
	return b
}

// wideBitField rejects an operation on the checked operands a and b where one
// is a bit-field of 33 to 63 bits and the other a complex value with narrower
// integer parts. gcc computes it in a complex type whose parts have the width
// of the bit-field, a type without a name that gaston does not have; computing
// in the declared type of the bit-field would give other quotients and other
// results of == for an unsigned bit-field.
func wideBitField(a, b *Node, errs *[]string) bool {
	for _, p := range [2][2]*Node{{a, b}, {b, a}} {
		ct := decay(typeOf(p[1]))
		if isComplex(p[0]) || !isIntegerType(p[0].Type) || !isComplexCT(ct) {
			continue
		}
		if t := promoted(p[0]); t.bits != 0 && intBits(partKind(ct.Tag)) < t.bits && !isFPType(partKind(ct.Tag)) {
			*errs = append(*errs, fmt.Sprintf("complex arithmetic of %s with a bit-field of %d bits is not supported: its type would be a complex type of that width", ct.Tag, t.bits))
			return true
		}
	}
	return false
}

// partUnsigned reports whether the integer type t is unsigned; plain char is
// that on AArch64.
func partUnsigned(t TypeKind) bool {
	return isUnsignedType(t) || t == TypeChar && !plainCharSigned
}

// implicitCast is the Op of the cast that convertComplex makes.
const implicitCast = "implicit"

// convertComplex converts the checked expression *e as if by assignment to
// the type to, if one of the two types is complex: *e becomes a cast, which is
// also returned. An expression of any other type, or of the type to itself, is
// left alone. what describes the conversion in a message.
func (st *symTable) convertComplex(e **Node, to *CType, what string, errs *[]string) *Node {
	from := decay(typeOf(*e))
	fc, tc := isComplexCT(from), isComplexCT(to)
	switch {
	case fc && tc && from.Tag == to.Tag:
		st.constOperand(e)
		return *e
	case !fc && !tc:
		return *e
	case tc && !fc && !isArithCT(from):
		*errs = append(*errs, fmt.Sprintf("%s: %s used where a complex value was expected", what, complexTypeName(from)))
		return *e
	case fc && !tc && !isArithCT(to):
		*errs = append(*errs, fmt.Sprintf("%s: a complex value cannot be converted to %s", what, complexTypeName(to)))
		return *e
	}
	c := &Node{Kind: KindCast, Op: implicitCast, Pos: (*e).Pos, Children: []*Node{*e}}
	setType(c, unqualified(to))
	st.constComplexInt(c)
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
		// A member of the struct, and an lvalue if the operand is one. Its
		// type has none of the operand's qualifiers, as in gcc: &__imag__ z
		// of a const float _Complex z is a float *. A store into a part of a
		// const object is still one into a read-only location (checkWritable).
		*n = Node{Kind: KindFieldAccess, Op: ".", Name: n.Op, Pos: n.Pos, Children: []*Node{e}}
		return setType(n, complexPart(ct.Tag)), true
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

// complexPartOf returns the complex operand of n if n is "__real__ z" or
// "__imag__ z" as complexUnary left it, else nil.
func complexPartOf(n *Node) *Node {
	if n.Kind == KindFieldAccess && n.Op == "." && (n.Name == realMember || n.Name == imagMember) && isComplex(n.Children[0]) {
		return n.Children[0]
	}
	return nil
}

// complexBinOp returns the type of the binary operation n, whose operands
// have been checked, if one of them is complex, else nil. It reports operators
// that complex operands do not have.
func (st *symTable) complexBinOp(n *Node, errs *[]string) *CType {
	lct, rct := decay(typeOf(n.Children[0])), decay(typeOf(n.Children[1]))
	if !isComplexCT(lct) && !isComplexCT(rct) {
		return nil
	}
	ct := commonComplex(n.Children[0], n.Children[1])
	if ct != nil && wideBitField(n.Children[0], n.Children[1], errs) {
		return ct
	}
	switch n.Op {
	case "+", "-", "*", "/":
		if ct != nil && st.canonComplexInt(n, ct) {
			return ct
		}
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
	ct := commonComplex(n.Children[1], n.Children[2])
	if ct != nil && !wideBitField(n.Children[1], n.Children[2], errs) {
		st.convertComplex(&n.Children[1], ct, "conditional expression", errs)
		st.convertComplex(&n.Children[2], ct, "conditional expression", errs)
		// gcc folds a constant condition away: see partLattices.
		if c := n.Children[0]; c.Kind != KindNum && isIntegerType(c.Type) && !is128(c.Type) {
			if v, ok := st.evalConst(c); ok && !v.isFP && !v.cplx && !v.isAddr() {
				// Cond says which arm is not compiled (deadcode.go).
				num := &Node{Pos: c.Pos, Kind: KindNum, Val: int(v.ival), Cond: c.Cond}
				setType(num, unqualified(typeOf(c)))
				n.Children[0] = num
			}
		}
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
	if n.Op == complexConstOp {
		return setType(n, complexCType(typeOf(n.Children[0])))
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

// parts returns the parts of a complex constant as real constants.
func (v constVal) parts() (re, im constVal) {
	if v.isFP {
		return constVal{isFP: true, fval: v.fval}, constVal{isFP: true, fval: v.imag}
	}
	return constVal{ival: v.ival, hi: v.hi}, constVal{ival: v.iimag, hi: v.ihi}
}

// complexOf returns the complex constant with the parts re and im, two real
// constants of one type.
func complexOf(re, im constVal) constVal {
	if re.isFP {
		return complexConst(re.fval, im.fval)
	}
	return constVal{cplx: true, ival: re.ival, hi: re.hi, iimag: im.ival, ihi: im.hi}
}

// convertParts converts a complex constant with parts of type from to one
// with parts of type to.
func (v constVal) convertParts(from, to TypeKind) (constVal, bool) {
	if v.isFP && isFPType(to) {
		return complexConst(roundFP(v.fval, to), roundFP(v.imag, to)), true
	}
	re, im := v.parts()
	re, reOK := re.convert(from, to)
	im, imOK := im.convert(from, to)
	return complexOf(re, im), reOK && imOK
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
		if !reOK || !imOK || re.isAddr() || im.isAddr() || re.cplx || im.cplx ||
			re.isFP != im.isFP || re.isFP != isFPType(partKind(n.StructTag)) {
			return v, false, true
		}
		return complexOf(re, im), true, true

	case KindCast:
		e := n.Children[0]
		if !isComplex(n) && !isComplex(e) {
			return v, false, false
		}
		x, ok := st.evalConst(e)
		if !ok || x.isAddr() {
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
			re, _ := x.parts()
			v, ok = re.convert(partKind(e.StructTag), n.Type)
			return v, ok, true
		}
		kind := partKind(n.StructTag)
		if isComplex(e) {
			v, ok = x.convertParts(partKind(e.StructTag), kind)
			return v, ok, true
		}
		if x, ok = x.convert(e.Type, kind); !ok || x.isFP != isFPType(kind) {
			return v, false, true
		}
		return complexOf(x, constVal{isFP: x.isFP}), true, true

	case KindUnary:
		e := n.Children[0]
		if !isComplex(e) || n.Op == "!" {
			return v, false, false
		}
		x, ok := st.evalConst(e)
		if !ok {
			return v, false, true
		}
		kind := partKind(e.StructTag)
		neg := func(c constVal) constVal {
			if c.isFP {
				c.fval = -c.fval
			} else {
				c.ival = canonConst(-c.ival, kind)
			}
			return c
		}
		re, im := x.parts()
		switch n.Op {
		case "-":
			re, im = neg(re), neg(im)
		case "~":
			im = neg(im)
		}
		return complexOf(re, im), true, true

	case KindFieldAccess:
		if n.Op != "." || !isComplex(n.Children[0]) {
			return v, false, false
		}
		x, ok := st.evalConst(n.Children[0])
		re, im := x.parts()
		if n.Name == imagMember {
			re = im
		}
		return re, ok, true

	case KindBinOp:
		ln, rn := n.Children[0], n.Children[1]
		ct := commonComplex(ln, rn)
		if ct == nil {
			return v, false, false
		}
		kind := partKind(ct.Tag)
		if !isFPType(kind) {
			v, ok = st.foldComplexInt(n.Op, kind, ln, rn)
			return v, ok, true
		}
		operand := func(e *Node) (o constOperand, ok bool) {
			x, ok := st.evalConst(e)
			if !ok {
				return o, false
			}
			if isComplex(e) {
				x, ok = x.convertParts(partKind(e.StructTag), kind)
				return constOperand{re: x.fval, im: x.imag}, ok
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
	if !v.isFP {
		for i, x := range [][2]int64{{v.ival, v.hi}, {v.iimag, v.ihi}} {
			for j := 0; j < size; j++ {
				buf[i*size+j] = byte(uint64(x[j/8]) >> (8 * uint(j%8)))
			}
		}
		return
	}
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
	// imagOnly says that an integer operand is known to have no real part. It
	// decides how to divide by it, see complexIntArith.
	imagOnly bool
}

// complexParts loads the parts of the complex value addr of the type tag.
func (g *irGen) complexParts(addr IRAddr, tag string) (re, im IRAddr) {
	part := complexPart(tag)
	base := g.aggregatePtr(addr)
	if is128(part.Kind) {
		// A 128-bit value is the address of its storage: a copy, so that it
		// outlives a store into the complex object.
		load := func(off int) IRAddr {
			slot := g.alloc128Slot()
			g.emit(Quad{Op: IRStructCopy, Dst: slot, Src1: g.addOffset(base, off), Src2: constAddr(16)})
			return slot
		}
		return load(0), load(16)
	}
	return g.loadMem(base, 0, part.Kind), g.loadMem(base, g.sizeof(part), part.Kind)
}

// newComplex returns a new complex value of the type tag with the given parts.
func (g *irGen) newComplex(tag string, re, im IRAddr) IRAddr {
	part := complexPart(tag)
	slot := g.allocStructSlot(tag)
	base := g.aggregatePtr(slot)
	if is128(part.Kind) {
		g.emit(Quad{Op: IRStructCopy, Dst: base, Src1: re, Src2: constAddr(16)})
		g.emit(Quad{Op: IRStructCopy, Dst: g.addOffset(base, 16), Src1: im, Src2: constAddr(16)})
		return slot
	}
	g.storeMem(base, 0, part.Kind, re)
	g.storeMem(base, g.sizeof(part), part.Kind, im)
	return slot
}

// partZero returns the zero of the part type kind.
func (g *irGen) partZero(kind TypeKind) IRAddr {
	switch {
	case isFPType(kind):
		return g.fpConst(0)
	case is128(kind):
		return g.widen128(constAddr(0), TypeInt)
	}
	return constAddr(0)
}

// partArith computes "x op y" in the part type kind. An integer type narrower
// than int has no arithmetic of its own: the result is computed in int and
// brought back into the range of the type, as an assignment would.
func (g *irGen) partArith(op string, kind TypeKind, x, y IRAddr) IRAddr {
	if isFPType(kind) || intBits(kind) >= 32 {
		return g.genArith(op, kind, x, y)
	}
	return g.convert(g.genArith(op, TypeInt, x, y), TypeInt, kind)
}

// partNeg negates a part of the type kind.
func (g *irGen) partNeg(kind TypeKind, v IRAddr) IRAddr {
	if !isFPType(kind) {
		return g.partArith("-", kind, g.partZero(kind), v)
	}
	dst := g.newTemp()
	g.emit(Quad{Op: IRFNeg, Dst: dst, Src1: v})
	return dst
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
		return g.newComplex(n.StructTag, g.convert(val, e.Type, kind), g.partZero(kind))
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
	kind := partKind(n.StructTag)
	neg := func(v IRAddr) IRAddr { return g.partNeg(kind, v) }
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
	ct := commonComplex(ln, rn)
	kind := complexPart(ct.Tag).Kind
	l, r := g.genExpr(ln), g.genExpr(rn)
	a, b := g.complexOperandOf(l, ln, kind), g.complexOperandOf(r, rn, kind)
	b.imagOnly = g.lattices.operand(rn, ct.Tag) == latImag
	if isComparison(n.Op) {
		return g.complexEqual(n.Op, kind, a, b)
	}
	return g.complexArith(n.Op, ct.Tag, a, b)
}

// complexEqual generates == or != of two operands with parts of type kind.
func (g *irGen) complexEqual(op string, kind TypeKind, a, b complexOperand) IRAddr {
	zero := func(o complexOperand) IRAddr {
		if o.real {
			return g.partZero(kind)
		}
		return o.im
	}
	if !isFPType(kind) {
		kind = promoteKind(kind) // the parts are in the range of their type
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
	f := func(op string, x, y IRAddr) IRAddr { return g.partArith(op, kind, x, y) }
	neg := func(v IRAddr) IRAddr { return g.partNeg(kind, v) }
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
		a.im = g.partZero(kind)
	}
	if !isFPType(kind) {
		return g.complexIntArith(op, tag, a, b)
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
	ct := commonComplex(lhs, rhs)
	kind := complexPart(ct.Tag).Kind
	a, b := g.complexOperandOf(old, lhs, kind), g.complexOperandOf(val, rhs, kind)
	b.imagOnly = g.lattices.operand(rhs, ct.Tag) == latImag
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
