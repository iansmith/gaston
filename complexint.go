package main

import (
	"fmt"
	"strings"
)

// complexint.go: the complex types with integer parts (GNU C), where they
// differ from those with floating parts (complex.go).
//
// There is no standard to follow, only gcc:
//
//   - A complex operand is not promoted: "_Complex char" times "_Complex char"
//     is computed in char and wraps around there. A real operand is promoted
//     first, so "_Complex char" plus a char is "_Complex int" (commonPart).
//   - The product is that of the formula, (ac - bd) + (ad + bc)i.
//   - The quotient is not: gcc divides integers by the method it has for wide
//     ranges of floating values, with an integer "ratio" that is mostly 0
//     (expand_complex_div_wide in tree-complex.cc). complexIntDivSource is that
//     method. So (7+3i)/(2-5i) is 0+1i, and (4+2i)/(2+1i) is 2+1i, not 2.
//   - A divisor that gcc knows to have no real part is divided by directly:
//     (a+bi)/(di) = b/d - (a/d)i, which is another value than the method above
//     gives when a/d is negated in an unsigned type or is the smallest integer.
//     gcc knows it of constants, and of what its propagation over the SSA form
//     derives from them, also through local variables: partLattices does the
//     same, but without regard to the flow of control (localLattices).
//   - A quotient of constants is computed by the method for wide ranges
//     whatever the divisor; it is not constant if a division by zero occurs.
//
// Known differences from gcc 13, all in which of the two ways a divisor is
// divided by, so in quotients with unsigned parts or the smallest integer:
//
//   - a local variable that is given a value without a real part here and
//     another value there: gcc knows which one reaches a division;
//   - an element or member of a const aggregate at file scope, which gcc reads
//     as the constant it is initialized with;
//   - what gcc's folding makes of an expression beyond the identities that
//     partLattices.binary knows.
//
// And one thing is rejected: an operation with a bit-field of 33 to 63 bits
// that gcc would do in a complex type of that width (wideBitField).

// complexConstOp marks, in Op, the call of __builtin_complex that stands for a
// complex constant with integer parts. A program cannot write one: the builtin
// takes floating arguments only.
const complexConstOp = "const"

// complexIntConst returns the complex constant re + im i with parts of the
// integer type part.
func complexIntConst(pos srcPos, part *CType, re, im int64) *Node {
	num := func(v int64) *Node {
		n := &Node{Pos: pos, Kind: KindNum, Val: int(v)}
		setType(n, part)
		return n
	}
	n := &Node{Pos: pos, Kind: KindCall, Name: builtinPrefix + "complex", Op: complexConstOp,
		Children: []*Node{num(re), num(im)}}
	setType(n, complexCType(part))
	return n
}

// partLattice is what gcc knows about the parts of a complex value with
// integer parts when it lowers complex arithmetic (tree-complex.cc): nothing
// yet, that only the real part can be other than zero, that only the imaginary
// part can, or neither. The values are gcc's: the union of two is their "or".
type partLattice uint8

const (
	latUninit partLattice = iota
	latReal
	latImag
	latVarying
)

// constLattice is the lattice value of the constant re + im i. Zero counts as
// real.
func constLattice(re, im int64) partLattice {
	switch {
	case re != 0 && im != 0:
		return latVarying
	case im != 0:
		return latImag
	}
	return latReal
}

// latMul is the lattice value of a product or a quotient: two operands of one
// kind give a real value and two of different kinds an imaginary one.
func latMul(a, b partLattice) partLattice {
	switch {
	case a == latVarying || b == latVarying:
		return latVarying
	case a == latUninit:
		return b
	case b == latUninit:
		return a
	case a == b:
		return latReal
	}
	return latImag
}

// intConstParts returns the parts of n if it is a complex constant with
// integer parts, in the form semcheck has brought every such constant into.
func intConstParts(n *Node) (re, im int64, ok bool) {
	if n.Kind != KindCall || n.Op != complexConstOp {
		return 0, 0, false
	}
	return int64(n.Children[0].Val), int64(n.Children[1].Val), true
}

// isConstInt reports whether the operand n is the integer constant v, real or
// complex.
func isConstInt(n *Node, v int64) bool {
	if re, im, ok := intConstParts(n); ok {
		return re == v && im == 0
	}
	x, ok := realConst(n)
	return ok && x == v
}

// realConst returns the value of n if it is an integer constant of a real
// type as semcheck leaves one: a number, possibly converted.
func realConst(n *Node) (int64, bool) {
	switch {
	case isComplex(n) || !isIntegerType(n.Type) || is128(n.Type):
	case n.Kind == KindNum:
		return int64(n.Val), true
	case n.Kind == KindCast:
		if v, ok := realConst(n.Children[0]); ok {
			return canonConst(v, n.Type), true
		}
	}
	return 0, false
}

// sumOfOne returns the one term that is not a constant in the sum or
// difference n, computed in the complex type tag, if there is one such term
// and the constants add up to zero, as in "z + 1 - 1": gcc brings the
// constants of a sum together and is left with z.
func sumOfOne(n *Node, tag string) *Node {
	kind := partKind(tag)
	var term *Node
	var re, im int64
	terms := 0
	var add func(e *Node, neg bool)
	add = func(e *Node, neg bool) {
		sign := int64(1)
		if neg {
			sign = -1
		}
		if e.Kind == KindBinOp && (e.Op == "+" || e.Op == "-") && e.StructTag == tag {
			add(e.Children[0], neg)
			add(e.Children[1], neg != (e.Op == "-"))
		} else if x, y, ok := intConstParts(e); ok {
			re, im = re+sign*canonConst(x, kind), im+sign*canonConst(y, kind)
		} else if x, ok := realConst(e); ok {
			re += sign * canonConst(x, kind)
		} else {
			term = e
			terms++
		}
	}
	add(n, false)
	if !partUnsigned(kind) && intBits(kind) < 64 && (re != 0 || im != 0) {
		return nil // not zero without wrapping around
	}
	if terms != 1 || canonConst(re, kind) != 0 || canonConst(im, kind) != 0 {
		return nil
	}
	return term
}

// partLattices has the lattice value of the variables of a function that gcc
// follows: see localLattices.
type partLattices map[string]partLattice

// of returns the lattice value of the checked expression n of a complex type
// with integer parts, as gcc derives it from the tree its front end builds:
//
//   - a constant by its parts, a variable by what it is given;
//   - a sign or a conjugation as its operand, a comma as its last operand, a
//     conditional as both arms together;
//   - a sum or difference as both operands together, a product or quotient by
//     latMul, each after the identities that gcc folds away first (x + 0,
//     x + 1 - 1, x * 1, x / 1);
//   - a conversion from a real value as real, and from another complex type
//     as varying unless the operand is a constant: gcc converts part by part.
func (m partLattices) of(n *Node) partLattice {
	if !isComplex(n) {
		return latReal
	}
	part := partKind(n.StructTag)
	if isFPType(part) {
		return latVarying
	}
	if re, im, ok := intConstParts(n); ok {
		return constLattice(re, im)
	}
	switch n.Kind {
	case KindVar:
		if l, ok := m[n.Name]; ok {
			return l
		}
	case KindCast:
		return m.operand(n.Children[0], n.StructTag)
	case KindUnary:
		if n.Op == "-" || n.Op == "~" || n.Op == "+" {
			return m.of(n.Children[0])
		}
	case KindCommaExpr:
		return m.of(n.Children[len(n.Children)-1])
	case KindTernary:
		if c := n.Children[0]; c.Kind == KindNum && c.Val != 0 {
			return m.of(n.Children[1])
		} else if c.Kind == KindNum {
			return m.of(n.Children[2])
		}
		return m.of(n.Children[1]) | m.of(n.Children[2])
	case KindAssign:
		return m.operand(n.Children[1], n.StructTag)
	case KindCompoundAssign:
		return m.update(n)
	case KindPreInc, KindPreDec:
		return m.of(n.Children[0]) | latReal
	case KindPostInc, KindPostDec:
		return m.of(n.Children[0])
	case KindBinOp:
		return m.binary(n.Op, n.Children[0], n.Children[1], n.StructTag)
	}
	return latVarying
}

// operand returns the lattice value of x converted to the complex type tag,
// in which an operation takes it.
func (m partLattices) operand(x *Node, tag string) partLattice {
	if !isComplex(x) {
		return latReal
	}
	if x.StructTag == tag {
		return m.of(x)
	}
	if re, im, ok := intConstParts(x); ok {
		kind := partKind(tag)
		return constLattice(canonConst(re, kind), canonConst(im, kind))
	}
	// gcc converts the last operand of a comma, and the arm that a constant
	// condition selects.
	switch x.Kind {
	case KindCommaExpr:
		return m.operand(x.Children[len(x.Children)-1], tag)
	case KindTernary:
		if c := x.Children[0]; c.Kind == KindNum && c.Val != 0 {
			return m.operand(x.Children[1], tag)
		} else if c.Kind == KindNum {
			return m.operand(x.Children[2], tag)
		}
	}
	return latVarying
}

// binary returns the lattice value of "l op r" computed in the complex type
// tag.
func (m partLattices) binary(op string, l, r *Node, tag string) partLattice {
	a, b := m.operand(l, tag), m.operand(r, tag)
	switch op {
	case "+", "-":
		sum := &Node{Kind: KindBinOp, Op: op, Children: []*Node{l, r}, Type: TypeStruct, StructTag: tag}
		if x := sumOfOne(sum, tag); x != nil {
			return m.operand(x, tag)
		}
		return a | b
	case "*":
		switch {
		case isConstInt(r, 1):
			return a
		case isConstInt(l, 1):
			return b
		case isConstInt(l, 0) || isConstInt(r, 0):
			return latReal
		}
		return latMul(a, b)
	case "/":
		if isConstInt(r, 1) {
			return a
		}
		return latMul(a, b)
	}
	return latVarying
}

// update returns the lattice value that the compound assignment n, or the
// increment or decrement n, gives its complex operand.
func (m partLattices) update(n *Node) partLattice {
	lhs := n.Children[0]
	if n.Kind != KindCompoundAssign || len(n.Children) < 2 || n.Children[1] == nil {
		return m.of(lhs) | latReal
	}
	rhs := n.Children[1]
	if ct := commonComplex(lhs, rhs); ct == nil || ct.Tag != lhs.StructTag {
		return latVarying // computed in another type and converted back
	}
	return m.binary(n.Op, lhs, rhs, lhs.StructTag)
}

// globalLattices returns the lattice values of the objects declared at file
// scope that gcc reads as constants: const and not volatile, with a constant
// initializer.
func globalLattices(prog *Node) partLattices {
	m := make(partLattices)
	for _, decl := range prog.Children {
		ct := typeOf(decl)
		if decl.Kind != KindVarDecl || !isComplexCT(ct) || isFPType(partKind(ct.Tag)) || !ct.Const || ct.Volatile {
			continue
		}
		if p := decl.Init; !decl.IsExtern && p != nil && len(p.Leaves) == 1 {
			if v := p.Leaves[0].Const; v != nil && v.cplx && !v.isFP {
				m[decl.Name] = constLattice(v.ival, v.iimag)
			}
		}
	}
	return m
}

// localLattices returns the lattice values of the variables of the function
// fn: those of globals, unless hidden, and those of the local complex objects
// with integer parts that are automatic, not volatile and without a use of
// their address, which gcc keeps in its SSA form. Such a variable has the
// union of the values it is given. A store into one part gives it the other
// kind if a constant zero is stored, and makes it varying otherwise.
//
// gcc propagates over the SSA form, so along the flow of control: a variable
// that is real here and imaginary there has each value where it holds. Here it
// has the union everywhere, which is "varying".
func localLattices(fn *Node, globals partLattices) partLattices {
	m := make(partLattices)
	for name, l := range globals {
		m[name] = l
	}
	defs := make(map[string][]func() partLattice) // what gives a candidate its values
	varying := make(map[string]bool)
	candidate := func(n *Node) bool {
		_, ok := defs[n.Name]
		return n.Kind == KindVar && ok && isComplex(n)
	}
	def := func(name string, f func() partLattice) { defs[name] = append(defs[name], f) }
	constant := func(l partLattice) func() partLattice { return func() partLattice { return l } }
	// stored: n is modified, or its address used, in a way that is not followed.
	var walk func(n *Node, stored bool)
	walk = func(n *Node, stored bool) {
		if n == nil {
			return
		}
		switch n.Kind {
		case KindVar:
			if stored {
				varying[n.Name] = true
			}
			return
		case KindParam:
			varying[n.Name] = true
		case KindVarDecl:
			ct := typeOf(n)
			if !isComplexCT(ct) || isFPType(partKind(ct.Tag)) || n.IsStatic || n.IsExtern || ct.Volatile {
				varying[n.Name] = true
				break
			}
			if defs[n.Name] == nil {
				defs[n.Name] = []func() partLattice{}
			}
			if len(n.Children) > 0 {
				if init := n.Children[0]; init.Kind == KindInitList {
					varying[n.Name] = true
				} else {
					def(n.Name, func() partLattice { return m.operand(init, ct.Tag) })
				}
			}
		case KindAssign:
			lhs, rhs := n.Children[0], n.Children[1]
			part := lhs.Kind == KindFieldAccess && lhs.Op == "." && (lhs.Name == realMember || lhs.Name == imagMember)
			switch {
			case candidate(lhs):
				def(lhs.Name, func() partLattice { return m.operand(rhs, lhs.StructTag) })
			case part && candidate(lhs.Children[0]) && isConstInt(rhs, 0):
				// gcc: v = COMPLEX_EXPR <0, IMAGPART_EXPR <v>>
				def(lhs.Children[0].Name, constant(map[bool]partLattice{true: latImag, false: latReal}[lhs.Name == realMember]))
			default:
				walk(lhs, true)
			}
			walk(rhs, false)
			return
		case KindCompoundAssign, KindPreInc, KindPreDec, KindPostInc, KindPostDec:
			if lhs := n.Children[0]; candidate(lhs) {
				def(lhs.Name, func() partLattice { return m.update(n) })
			} else {
				walk(lhs, true)
			}
			if len(n.Children) > 1 {
				walk(n.Children[1], false)
			}
			return
		case KindAddrOf:
			walk(n.Children[0], true)
			return
		case KindFieldAccess:
			walk(n.Children[0], stored && n.Op == ".")
			return
		}
		for _, c := range n.Children {
			walk(c, false)
		}
	}
	for _, c := range fn.Children {
		walk(c, false)
	}
	if fn.Nest != nil {
		for name := range fn.Nest.captured {
			varying[name] = true
		}
	}

	for name := range defs {
		m[name] = latUninit
	}
	for name := range varying {
		m[name] = latVarying
		delete(defs, name)
	}
	for changed := true; changed; {
		changed = false
		for name, d := range defs {
			for _, f := range d {
				if l := m[name] | f(); l != m[name] {
					m[name], changed = l, true
				}
			}
		}
	}
	return m
}

// canonComplexInt brings the operation n, a binary operation or a compound
// assignment whose type or common type ct is complex with integer parts, into
// the form that partLattices reads: an operation on constants becomes its
// value, as gcc folds it, and a real operand that is an integer constant
// becomes a number. It reports whether n is now a constant.
func (st *symTable) canonComplexInt(n *Node, ct *CType) bool {
	part := complexPart(ct.Tag)
	if isFPType(part.Kind) || is128(part.Kind) {
		return false
	}
	if n.Kind == KindBinOp {
		if v, ok := st.evalConst(n); ok && v.cplx && !v.isFP {
			*n = *complexIntConst(n.Pos, part, v.ival, v.iimag)
			return true
		}
	}
	for i, e := range n.Children[:2] {
		if e == nil || isComplex(e) {
			st.constOperand(&n.Children[i])
			continue
		}
		if e.Kind == KindNum || !isIntegerType(e.Type) || is128(e.Type) {
			continue
		}
		if v, ok := st.evalConst(e); ok && !v.isFP && !v.cplx && !v.isAddr() {
			num := &Node{Pos: e.Pos, Kind: KindNum, Val: int(v.ival)}
			setType(num, unqualified(typeOf(e)))
			num.sameBits(e)
			n.Children[i] = num
		}
	}
	return false
}

// constOperand replaces the expression *e of a complex type with integer
// parts by its value if it is a constant.
func (st *symTable) constOperand(e **Node) {
	n := *e
	if n == nil || !isComplex(n) {
		return
	}
	part := complexPart(n.StructTag)
	if _, _, done := intConstParts(n); done || isFPType(part.Kind) || is128(part.Kind) {
		return
	}
	if v, ok := st.evalConst(n); ok && v.cplx && !v.isFP {
		*e = complexIntConst(n.Pos, part, v.ival, v.iimag)
	}
}

// constComplexInt replaces the conversion n to a complex type with integer
// parts by its value if the operand is a constant.
func (st *symTable) constComplexInt(n *Node) {
	if n.Kind != KindCast || !isComplex(n) {
		return
	}
	part := complexPart(n.StructTag)
	if isFPType(part.Kind) || is128(part.Kind) || !isArithCT(decay(typeOf(n.Children[0]))) && !isComplex(n.Children[0]) {
		return
	}
	if v, ok := st.evalConst(n); ok && v.cplx && !v.isFP {
		*n = *complexIntConst(n.Pos, part, v.ival, v.iimag)
	}
}

// foldComplexInt computes "l op r" for constant operands, one of them complex,
// in the complex type with parts of the integer type kind.
func (st *symTable) foldComplexInt(op string, kind TypeKind, ln, rn *Node) (v constVal, ok bool) {
	type part struct{ lo, hi int64 } // hi is that of a type of 128 bits
	type operand struct {
		re, im part
		real   bool
	}
	eval := func(e *Node) (o operand, ok bool) {
		x, ok := st.evalConst(e)
		if !ok || x.isAddr() {
			return o, false
		}
		if isComplex(e) {
			x, ok = x.convertParts(partKind(e.StructTag), kind)
			return operand{re: part{x.ival, x.hi}, im: part{x.iimag, x.ihi}}, ok && !x.isFP
		}
		x, ok = x.convert(e.Type, kind)
		return operand{re: part{x.ival, x.hi}, real: true}, ok && !x.isFP && !x.isAddr()
	}
	a, aOK := eval(ln)
	b, bOK := eval(rn)
	if !aOK || !bOK {
		return v, false
	}
	// The operations of the part type: results wrap around in it.
	valid := true
	f := func(op string, x, y part) part {
		if is128(kind) {
			r, ok := foldBinOp128(op, kind, constVal{ival: x.lo, hi: x.hi}, constVal{ival: y.lo, hi: y.hi}, kind, kind)
			valid = valid && ok
			return part{r.ival, r.hi}
		}
		r, ok := foldInt(op, promoteKind(kind), x.lo, y.lo)
		valid = valid && ok
		return part{lo: canonConst(r, kind)}
	}
	abs := func(x part) part {
		if !partUnsigned(kind) && (x.lo < 0 && !is128(kind) || x.hi < 0) {
			return f("-", part{}, x)
		}
		return x
	}
	less := func(x, y part) bool {
		switch {
		case is128(kind):
			return f("<", x, y).lo != 0
		case kind == TypeUnsignedLong:
			return uint64(x.lo) < uint64(y.lo)
		}
		return x.lo < y.lo
	}
	var re, im part
	switch {
	case op == "==":
		return boolConst(a.re == b.re && a.im == b.im)
	case op == "!=":
		return boolConst(a.re != b.re || a.im != b.im)
	case op == "+" || op == "-":
		re, im = f(op, a.re, b.re), f(op, a.im, b.im)
	case op == "*":
		re = f("-", f("*", a.re, b.re), f("*", a.im, b.im))
		im = f("+", f("*", a.re, b.im), f("*", a.im, b.re))
	case op != "/":
		return v, false
	case b.real:
		re, im = f("/", a.re, b.re), f("/", a.im, b.re)
	case less(abs(b.re), abs(b.im)):
		ratio := f("/", b.re, b.im)
		div := f("+", f("*", b.re, ratio), b.im)
		re = f("/", f("+", f("*", a.re, ratio), a.im), div)
		im = f("/", f("-", f("*", a.im, ratio), a.re), div)
	default:
		ratio := f("/", b.im, b.re)
		div := f("+", f("*", b.im, ratio), b.re)
		re = f("/", f("+", f("*", a.im, ratio), a.re), div)
		im = f("/", f("-", a.im, f("*", a.re, ratio)), div)
	}
	return constVal{cplx: true, ival: re.lo, hi: re.hi, iimag: im.lo, ihi: im.hi}, valid
}

// complexIntArith generates the product or the quotient of two complex
// operands with parts of the integer type of the complex type tag.
func (g *irGen) complexIntArith(op, tag string, a, b complexOperand) IRAddr {
	kind := partKind(tag)
	f := func(op string, x, y IRAddr) IRAddr { return g.partArith(op, kind, x, y) }
	switch {
	case op == "*":
		re := f("-", f("*", a.re, b.re), f("*", a.im, b.im))
		im := f("+", f("*", a.re, b.im), f("*", a.im, b.re))
		return g.newComplex(tag, re, im)
	case b.imagOnly:
		return g.newComplex(tag, f("/", a.im, b.im), g.partNeg(kind, f("/", a.re, b.im)))
	}
	name := complexIntDivName(tag)
	if g.complexHelpers == nil {
		g.complexHelpers = make(map[string]bool)
	}
	g.complexHelpers[name] = true
	for _, v := range []IRAddr{a.re, a.im, b.re, b.im} {
		g.emit(Quad{Op: IRParam, Src1: v, TypeHint: kind})
	}
	slot := g.allocStructSlot(tag)
	g.emit(Quad{Op: IRCall, Extra: name, Src1: constAddr(4), Src2: slot, TypeHint: TypeStruct, StructTag: tag})
	return slot
}

// complexIntDivName is the name of the division routine of a complex type.
func complexIntDivName(tag string) string {
	return "__gaston_divc_" + strings.ReplaceAll(strings.TrimPrefix(tag, complexTagPrefix), " ", "_")
}

// complexIntDivSource returns the division routines of the complex types with
// integer parts that the program divides in, as C source. It is gcc's
// expand_complex_div_wide; each intermediate result has the type of the parts.
func complexIntDivSource(used map[string]bool) string {
	var src strings.Builder
	for _, t := range complexPartTypes {
		name := complexIntDivName(complexTagPrefix + t.name)
		if isFPType(t.kind) || !used[name] {
			continue
		}
		abs := func(x string) string {
			if partUnsigned(t.kind) {
				return x
			}
			return fmt.Sprintf("(%[1]s)(%[2]s < 0 ? -%[2]s : %[2]s)", t.name, x)
		}
		fmt.Fprintf(&src, `
static _Complex %[1]s %[2]s(%[1]s ar, %[1]s ai, %[1]s br, %[1]s bi)
{
	_Complex %[1]s q;
	%[1]s ratio, div, tr, ti;
	if (%[3]s < %[4]s) {
		ratio = br / bi;
		div = (%[1]s)(br * ratio) + bi;
		tr = (%[1]s)(ar * ratio) + ai;
		ti = (%[1]s)(ai * ratio) - ar;
	} else {
		ratio = bi / br;
		div = (%[1]s)(bi * ratio) + br;
		tr = (%[1]s)(ai * ratio) + ar;
		ti = ai - (%[1]s)(ar * ratio);
	}
	__real__ q = tr / div;
	__imag__ q = ti / div;
	return q;
}
`, t.name, name, abs("br"), abs("bi"))
	}
	return src.String()
}
