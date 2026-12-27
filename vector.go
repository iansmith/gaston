package main

import (
	"fmt"
	"math/big"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

// vector.go: the vector types of GNU C ("typedef int v4si
// __attribute__((vector_size(16)));"), and what semcheck does with them.
//
// A vector type is, for layout, storage, initialization and passing, a struct
// with one member, the array of its elements, as a complex type is a struct of
// its parts (complex.go). It has the tag "__vector(4) int", gcc's name of the
// type, which no program can write. Everything that lays out, copies and
// passes structs handles vectors unchanged, and as for any struct the value
// of a vector expression in the IR is the address of its storage. "v[i]" is
// the element i of the member.
//
// The types of a header of the machine, such as <arm_neon.h>, are of this kind
// too, with tags of their own ("neon int32x4_t", targetBuiltins.vector): gcc has
// them as distinct types as well, which it converts to and from the type of GNU C
// with the same elements.
//
// Which type a tag means is computed from the tag, vectorOf. The struct
// definitions are made when a type is first used (symTable.vectorType), and
// the later phases get the list of the tags (Node.Vectors).
//
// vectorgen.go generates code for the operators.

const (
	vectorTagPrefix = "__vector("
	ownVectorPrefix = "neon " // of the types of the machine

	// vectorMember is the member that holds the elements.
	vectorMember = "[]"
)

// vecType is a vector type: n elements of the type elem.
type vecType struct {
	elem *CType
	n    int
	// own is the name of a type of the machine. ownElem is for one with elements
	// that are none of C's, though they have the type elem: polynomials.
	own     string
	ownElem bool
}

// vectorElems are the types that the elements of a vector can have, with
// gcc's names.
var vectorElems = []struct {
	name string
	kind TypeKind
	alt  bool // long long
}{
	{"char", TypeChar, false},
	{"signed char", TypeSignedChar, false},
	{"unsigned char", TypeUnsignedChar, false},
	{"short int", TypeShort, false},
	{"short unsigned int", TypeUnsignedShort, false},
	{"int", TypeInt, false},
	{"unsigned int", TypeUnsignedInt, false},
	{"long int", TypeLong, false},
	{"long unsigned int", TypeUnsignedLong, false},
	{"long long int", TypeLong, true},
	{"long long unsigned int", TypeUnsignedLong, true},
	{"__int128", TypeInt128, false},
	{"__int128 unsigned", TypeUint128, false},
	{"__fp16", TypeFP16, false},
	{"_Float16", TypeFloat16, false},
	{"__bf16", TypeBF16, false},
	{"float", TypeFloat, false},
	{"double", TypeDouble, false},
	{"long double", TypeLongDouble, false},
}

// vectorOf returns the vector type with the given struct tag, or nil if the
// tag is that of something else.
func vectorOf(tag string) *vecType {
	if strings.HasPrefix(tag, ownVectorPrefix) {
		return tgt.front.builtins().vector(tag[len(ownVectorPrefix):])
	}
	if !strings.HasPrefix(tag, vectorTagPrefix) {
		return nil
	}
	count, name, _ := strings.Cut(tag[len(vectorTagPrefix):], ") ")
	n, err := strconv.Atoi(count)
	if err != nil {
		return nil
	}
	if name == "long double" {
		return &vecType{elem: longDoubleCType(), n: n}
	}
	for _, e := range vectorElems {
		if e.name == name {
			return &vecType{elem: &CType{Kind: e.kind, Alt: e.alt}, n: n}
		}
	}
	return nil
}

// vectorTag returns the tag of the vector of n elements of the type elem, ""
// if there are no vectors of that type. An enumerated type counts as the
// integer type it is compatible with.
func vectorTag(elem *CType, n int) string {
	name := ""
	if isLongDouble(elem) {
		name = "long double"
	} else {
		longLong := elem.Alt && intBits(elem.Kind) == 64
		for _, e := range vectorElems {
			if e.kind == elem.Kind && e.alt == longLong {
				name = e.name
			}
		}
	}
	if name == "" || elem.IsFuncType {
		return ""
	}
	return fmt.Sprintf("%s%d) %s", vectorTagPrefix, n, name)
}

// vectorName returns the name of the vector type tag in a message.
func vectorName(tag string) string { return strings.TrimPrefix(tag, ownVectorPrefix) }

// elemSize returns the size of an element.
func (v *vecType) elemSize() int {
	size, _ := scalarSize(v.elem.Kind)
	return size
}

func (v *vecType) size() int { return v.n * v.elemSize() }

func (v *vecType) isFP() bool { return isFPType(v.elem.Kind) }

// vectorCT returns the vector type that ct is, or nil.
func vectorCT(ct *CType) *vecType {
	if ct == nil || ct.Kind != TypeStruct {
		return nil
	}
	return vectorOf(ct.Tag)
}

// vectorNode returns the vector type of the declaration or checked expression
// n, or nil.
func vectorNode(n *Node) *vecType {
	if n == nil || n.Type != TypeStruct {
		return nil
	}
	return vectorOf(n.StructTag)
}

// defineVector puts the struct behind the vector type tag into defs. gcc
// aligns a vector to its size, to 16 at most.
func defineVector(defs map[string]*StructDef, tag string) {
	v := vectorOf(tag)
	if v == nil || defs[tag] != nil {
		return
	}
	defs[tag] = buildStructDef(&Node{Kind: KindStructDef, Name: tag, Align: min(v.size(), 16),
		Children: []*Node{ctNode(KindVarDecl, arrayCType(v.elem, v.n), vectorMember)}}, nil, defs)
}

// useVector makes the vector type with the given tag known to this phase of
// the compiler and to the later ones, and returns it.
func (st *symTable) useVector(tag string) *CType {
	if st.vectors == nil {
		st.vectors = make(map[string]bool)
	}
	st.vectors[tag] = true
	defineVector(st.structDefs, tag)
	return structCType(tag)
}

// knowVectors makes the vector types that the parser met known to semcheck,
// and those of semcheck to what follows.
func (st *symTable) knowVectors(prog *Node) {
	if prog.Vectors == nil {
		prog.Vectors = make(map[string]bool)
	}
	st.vectors = prog.Vectors
	for tag := range prog.Vectors {
		defineVector(st.structDefs, tag)
	}
}

// vectorType returns the vector of n elements of the type elem.
func (st *symTable) vectorType(elem *CType, n int) *CType {
	return st.useVector(vectorTag(elem, n))
}

// ── the attribute ─────────────────────────────────────────────────────────────

// The value of an ATTR_MODE token for the attribute "vector_size", and for
// "mode" with a vector mode: the flag, the size in bytes, and the number of
// the mode that the elements have, 0 if the declaration tells their type.
const (
	vectorModeFlag  = 1 << 60
	vectorModeShift = 20
	vectorElemMode  = 1<<8 - 1
)

// attrModeOf returns the machine mode that the value of an ATTR_MODE token means.
func attrModeOf(num int) machineMode {
	if num&vectorModeFlag == 0 {
		return machineModes[num-1]
	}
	m := machineMode{name: "vector_size", class: modeVector, size: (num &^ vectorModeFlag) >> vectorModeShift}
	if e := num & vectorElemMode; e != 0 {
		m.name = machineModes[e-1].name // that of the elements
	}
	return m
}

// addMode returns the value for the attributes a and b, which follow each
// other. The last mode counts, but a vector takes the mode in front of it for
// its elements: "mode(TI), vector_size(32)".
func addMode(a, b int) int {
	switch {
	case b == 0:
		return a
	case b&vectorModeFlag != 0 && b&vectorElemMode == 0 && a != 0 && a&vectorModeFlag == 0:
		return b | a
	}
	return b
}

// vectorSizeArg returns the token value for the argument of "vector_size", 0
// with the error reported.
func (l *lexer) vectorSizeArg(at lexPos) int {
	n := l.constArg(at)
	if n <= 0 || n >= 1<<31 {
		l.Error("argument of attribute 'vector_size' is not a positive size")
		return 0
	}
	return vectorModeFlag | n<<vectorModeShift
}

// vectorMode returns the token value for a vector mode: V4SI and the others
// that the target has registers for (typeFacts.vectorModes).
func vectorMode(name string) (num int, isVector bool) {
	digits := strings.TrimPrefix(name, "V")
	if digits == name || digits == "" || !isDigit(digits[0]) {
		return 0, strings.HasPrefix(name, "VNx")
	}
	i := 0
	for i < len(digits) && isDigit(digits[i]) {
		i++
	}
	n, _ := strconv.Atoi(digits[:i])
	for e, m := range machineModes {
		if m.name == digits[i:] && (m.class == modeInt || m.class == modeFloat) {
			if size := n * m.size; m.size <= 8 && slices.Contains(tgt.facts.vectorModes, size) && bits.OnesCount(uint(n)) == 1 {
				return vectorModeFlag | size<<vectorModeShift | (e + 1), true
			}
		}
	}
	return 0, true
}

// vectorOfType returns the type ct with the mode m, a vector: as in gcc the
// attribute is for what a pointer points to, for the elements of an array and
// for the result of a function.
func (l *lexer) vectorOfType(ct *CType, m machineMode) *CType {
	switch {
	case ct.IsFuncType && ct.Fn != nil:
		out, fn := *ct, *ct.Fn
		fn.Ret = l.vectorOfType(ct.Fn.Ret, m)
		out.Fn = &fn
		return &out
	case ct.Kind == TypeCharPtr:
		out := *ct
		out.Kind, out.Pointee = TypePtr, l.vectorOfType(charPtee, m)
		return &out
	case (isPtrType(ct.Kind) || ct.Kind == TypeIntArray) && ct.Pointee != nil:
		out := *ct
		out.Pointee = l.vectorOfType(ct.Pointee, m)
		return &out
	}
	elem := unqualified(ct)
	for _, e := range machineModes {
		if e.name == m.name {
			elem = l.modeType(elem, e)
		}
	}
	size, scalar := scalarSize(elem.Kind)
	switch tag := vectorTag(elem, 1); {
	case !scalar || isPtrType(elem.Kind) || tag == "":
		l.Error("invalid vector type for attribute 'vector_size'")
	case m.size%size != 0:
		l.Error("vector size not an integral multiple of component size")
	case bits.OnesCount(uint(m.size/size)) != 1:
		l.Error(fmt.Sprintf("number of vector components %d not a power of two", m.size/size))
	default:
		return alignedType(qualified(l.sym.vectorType(elem, m.size/size), ct.quals()), ct.Align)
	}
	return ct
}

// ── conversions ───────────────────────────────────────────────────────────────

// splatOp is the Op of the cast that makes a vector of copies of a scalar.
const splatOp = "splat"

// vectorCast makes *e a cast to the vector type to, which is also returned.
func vectorCast(e **Node, to *CType, op string) *Node {
	c := &Node{Kind: KindCast, Op: op, Pos: (*e).Pos, Children: []*Node{*e}}
	setType(c, unqualified(to))
	*e = c
	return c
}

// sameElems reports whether a and b have the same number of elements of the
// same type, which makes a type of GNU C and one of the machine convertible.
func (v *vecType) sameElems(w *vecType) bool {
	return v.n == w.n && v.ownElem == w.ownElem && compatible(v.elem, w.elem)
}

// opaque reports whether the vector n is what a comparison gave: gcc converts
// that to every vector type of its size, if both have integer elements.
func opaque(n *Node) bool {
	switch n.Kind {
	case KindBinOp:
		if isComparison(n.Op) {
			return vectorNode(n) != nil
		}
		if l := n.Children[0]; l.Op != splatOp || l.Kind != KindCast {
			return opaque(l)
		}
		return opaque(n.Children[1])
	case KindUnary:
		return opaque(n.Children[0])
	case KindCommaExpr:
		return opaque(n.Children[1])
	}
	return false
}

// convertVector converts the checked expression *e as if by assignment to the
// type to, if one of the two types is a vector: *e becomes a cast if they
// differ. done is false if neither is one.
func (st *symTable) convertVector(e **Node, to *CType, what string, errs *[]string) (n *Node, done bool) {
	from := decay(typeOf(*e))
	fv, tv := vectorCT(from), vectorCT(to)
	switch {
	case fv == nil && tv == nil:
		return *e, false
	case fv != nil && tv != nil && from.Tag == to.Tag:
		return *e, true
	case fv != nil && tv != nil && (fv.sameElems(tv) || opaque(*e) && fv.size() == tv.size() && !fv.isFP() && !tv.isFP()):
		return vectorCast(e, to, implicitCast), true
	case to.Kind == TypeVoid || from.Kind == TypeVoid:
		return *e, true // reported elsewhere
	}
	*errs = append(*errs, fmt.Sprintf("%s: incompatible types '%s' and '%s'", what,
		st.gccTypeText(unqualified(to), ""), st.gccTypeText(unqualified(from), "")))
	return *e, true
}

// checkVectorCast checks a cast of n to the type to if either is a vector, and
// reports whether it did. The bits stay the same.
func (st *symTable) checkVectorCast(n *Node, to *CType, errs *[]string) bool {
	from := decay(typeOf(n))
	fv, tv := vectorCT(from), vectorCT(to)
	size := func(ct *CType) int {
		if v := vectorCT(ct); v != nil {
			return v.size()
		}
		s, _ := scalarSize(ct.Kind)
		return s
	}
	isInt := func(ct *CType) bool { return isIntegerType(ct.Kind) && ct.Kind != TypeBool }
	switch {
	case fv == nil && tv == nil:
		return false
	case to.Kind == TypeVoid && to.Enum == "":
	case to.Kind == TypeStruct && tv == nil:
		*errs = append(*errs, "cast to a struct type")
	case tv != nil && fv == nil && (!isInt(from) || from.Enum != ""):
		*errs = append(*errs, "cast: cannot convert value to a vector")
	case to.Kind == TypeBool:
		*errs = append(*errs, "cast: used vector type where scalar is required")
	case fv != nil && isPtrType(to.Kind):
		*errs = append(*errs, "cast: cannot convert a vector to a pointer type")
	case tv == nil && !isInt(to):
		*errs = append(*errs, "cast: aggregate value used where a floating-point was expected")
	case size(from) != size(to):
		*errs = append(*errs, fmt.Sprintf("cannot convert a value of type '%s' to type '%s' which has different size",
			st.gccTypeText(unqualified(from), ""), st.gccTypeText(unqualified(to), "")))
	}
	return true
}

// fitsElement reports whether gcc converts the scalar n to the elements of a
// vector of the other operand: not if a value of its type, or the value that
// a constant has, could be cut off or rounded.
func (st *symTable) fitsElement(n *Node, elem *CType) bool {
	from := n.Type
	c, isConst := st.evalConst(n)
	isConst = isConst && !c.isAddr() && !c.cplx && !is128(from)
	precision := func(t TypeKind) int {
		return map[TypeKind]int{TypeFP16: 11, TypeFloat16: 11, TypeBF16: 8, TypeFloat: 24, TypeDouble: 53}[t]
	}
	toFP, fromFP := isFPType(elem.Kind), isFPType(from)
	switch {
	case toFP && precision(elem.Kind) == 0:
		return true // long double has every value
	case toFP && isConst:
		v := c.fval
		if !fromFP {
			v = quadFromInt(intValue(c, from))
		}
		return v.isNaN() || roundFP(v, elem.Kind).equal(v)
	case toFP && fromFP:
		return precision(from) != 0 && precision(from) <= precision(elem.Kind)
	case toFP:
		width := intBits(from)
		if !partUnsigned(from) {
			width--
		}
		return width <= precision(elem.Kind)
	case !isConst:
		return intBits(from) <= intBits(elem.Kind)
	}
	x, one := intValue(c, from), big.NewInt(1)
	fits := func(bits int, unsigned bool) bool {
		low, end := new(big.Int), new(big.Int).Lsh(one, uint(bits))
		if !unsigned {
			end.Rsh(end, 1)
			low.Neg(end)
		}
		return x.Cmp(low) >= 0 && x.Cmp(end) < 0
	}
	switch to, un := partUnsigned(elem.Kind), partUnsigned(from); {
	case to && !un && x.Sign() < 0, !to && un && !fits(intBits(from), false):
		return true // to gcc the sign alone changes
	default:
		return fits(intBits(elem.Kind), to)
	}
}

// ── operators ─────────────────────────────────────────────────────────────────

// vectorMask returns the type of the result of a comparison of vectors of the
// type v: signed integers as wide as the elements.
func (st *symTable) vectorMask(v *vecType) *CType {
	return st.vectorType(leafCType(modeIntKind(v.elemSize(), false)), v.n)
}

// vectorBinOp types the binary or compound assignment operator n, whose
// operands have been checked, if one of them is a vector; else it returns nil.
// A scalar operand becomes a vector.
func (st *symTable) vectorBinOp(n *Node, errs *[]string) *CType {
	lct, rct := decay(typeOf(n.Children[0])), decay(typeOf(n.Children[1]))
	lv, rv := vectorCT(lct), vectorCT(rct)
	if lv == nil && rv == nil {
		return nil
	}
	fail := func(format string, args ...any) *CType {
		*errs = append(*errs, fmt.Sprintf(format, args...))
		if lv != nil {
			return unqualified(lct)
		}
		return unqualified(rct)
	}
	invalid := func() *CType {
		return fail("invalid operands to binary %s (have '%s' and '%s')", n.Op,
			st.gccTypeText(unqualified(lct), ""), st.gccTypeText(unqualified(rct), ""))
	}
	if n.Kind == KindCompoundAssign && lv == nil {
		return fail("assignment: incompatible types '%s' and '%s'",
			st.gccTypeText(unqualified(lct), ""), st.gccTypeText(unqualified(rct), ""))
	}
	// A scalar next to a vector.
	isShift := n.Op == "<<" || n.Op == ">>"
	for i, v := range []*vecType{rv, lv} { // of the other operand
		scalar, ct, vct := n.Children[i], lct, rct
		if i == 1 {
			ct, vct = rct, lct
		}
		if vectorCT(ct) != nil {
			continue
		}
		isInt := isIntegerType(ct.Kind) && ct.Kind != TypeBool && ct.Enum == ""
		switch {
		case !isInt && !isFPType(ct.Kind) || isFPType(ct.Kind) && (!v.isFP() || isShift):
			return invalid()
		case isShift && i == 1 && v.isFP():
			return invalid()
		case isShift && i == 1: // the count may have any integer type
		case !st.fitsElement(scalar, v.elem):
			return fail("conversion of scalar '%s' to vector '%s' involves truncation",
				st.gccTypeText(unqualified(ct), ""), st.gccTypeText(unqualified(vct), ""))
		}
		vectorCast(&n.Children[i], vct, splatOp)
		if i == 0 {
			lct, lv = unqualified(rct), rv
		} else {
			rct, rv = unqualified(lct), lv
		}
	}
	sameKind := lv.elemSize() == rv.elemSize() && lv.isFP() == rv.isFP() &&
		(lv.elem.Alt == rv.elem.Alt || lv.isFP())
	switch {
	case isComparison(n.Op) && !sameKind:
		return fail("comparing vectors with different element types")
	case isComparison(n.Op) && lv.n != rv.n:
		return fail("comparing vectors with different number of elements")
	case !sameKind || lv.n != rv.n:
		return invalid()
	case isComparison(n.Op):
		return st.vectorMask(lv)
	}
	switch n.Op {
	case "+", "-", "*", "/":
	default:
		if lv.isFP() {
			return invalid()
		}
	}
	return unqualified(lct)
}

// vectorUnary types + - ~ of a vector, done reports that n is that.
func (st *symTable) vectorUnary(n *Node, errs *[]string) (t TypeKind, done bool) {
	ct := decay(typeOf(n.Children[0]))
	v := vectorCT(ct)
	if v == nil {
		return 0, false
	}
	switch n.Op {
	case "~":
		if v.isFP() {
			*errs = append(*errs, "wrong type argument to bit-complement")
		}
	case "+", "-":
	case "!":
		*errs = append(*errs, "wrong type argument to unary exclamation mark")
	default:
		*errs = append(*errs, "wrong type argument to "+n.Op)
	}
	return setType(n, unqualified(ct)), true
}

// vectorIndex makes the base of the subscript n the array of the elements, if
// it is a vector.
func (st *symTable) vectorIndex(n *Node) {
	if v := vectorNode(n.Children[0]); v != nil {
		base := &Node{Kind: KindFieldAccess, Op: ".", Name: vectorMember, Pos: n.Pos, Children: []*Node{n.Children[0]}}
		setType(base, qualified(arrayCType(v.elem, v.n), typeOf(n.Children[0]).quals()&^(qualRestrict|qualAtomic)))
		n.Children[0] = base
	}
}

// isVectorElems reports whether n is the array of the elements of a vector, as
// vectorIndex makes it.
func isVectorElems(n *Node) bool {
	return n.Kind == KindFieldAccess && n.Name == vectorMember && vectorNode(n.Children[0]) != nil
}
