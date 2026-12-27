package main

// valuesem.go — C value semantics for IR generation: integer promotions, the
// usual arithmetic conversions, and conversion of a value from one type to
// another.
//
// Invariant: an IR address holding a value of an integer type narrower than 64
// bits is canonical, i.e. sign-extended to 64 bits when the type is signed and
// zero-extended when it is unsigned. Arithmetic is done on 64-bit registers;
// operations that can leave the range of a 32-bit type carry that type in
// Quad.TypeHint and the backend re-extends the result. Variables and memory have
// the width of their type; loading one extends it.
//
// Floating-point values are held as doubles. A value of type float is a double
// that is exactly representable in single precision. long double has the
// precision of double, except with -musl (quadgen.go).

import (
	"fmt"
	"math/big"
)

// ── types ─────────────────────────────────────────────────────────────────────

// isNarrowInt reports whether t is an integer type of fewer than 64 bits.
func isNarrowInt(t TypeKind) bool { return intBits(t) < 64 }

// intBits returns the width of a non-FP scalar type. Everything that is not an
// integer type narrower than long (pointers, arrays, functions) is 64 bits wide.
func intBits(t TypeKind) int {
	if size, ok := scalarSize(t); ok && !isFPType(t) {
		return size * 8
	}
	return 64
}

// isAddressType reports whether a value of type t is an address.
func isAddressType(t TypeKind) bool { return isPtrType(t) || t == TypeIntArray }

// promoteKind applies the integer promotions (C11 §6.3.1.1p2).
func promoteKind(t TypeKind) TypeKind {
	if intBits(t) < 32 {
		return TypeInt
	}
	if t == TypeFP16 {
		return TypeFloat
	}
	return t
}

// promotedType returns the type of n after the integer promotions. A bit-field
// whose values all fit in int promotes to int whatever its declared type.
func promotedType(n *Node) TypeKind {
	if n.BitWidth > 0 && n.BitWidth <= 32 {
		if n.BitWidth == 32 && isUnsignedType(n.Type) {
			return TypeUnsignedInt
		}
		return TypeInt
	}
	return promoteKind(n.Type)
}

// arithKind returns the common type of two promoted arithmetic types (the
// usual arithmetic conversions, C11 §6.3.1.8).
func arithKind(a, b TypeKind) TypeKind {
	for _, t := range [...]TypeKind{TypeQuad, TypeLongDouble, TypeDouble, TypeFloat, TypeFP16, TypeFloat16, TypeBF16,
		TypeUint128, TypeInt128, TypeUnsignedLong, TypeLong, TypeUnsignedInt} {
		if a == t || b == t {
			return t
		}
	}
	return TypeInt
}

// arithType is the type of an arithmetic operation. As in GCC, a bit-field of 33
// to 63 bits has an integer type of just that width, which the promotions leave
// alone: kind is then the declared type and bits the width. Otherwise bits is 0.
//
// A value of such a type is canonical if it is extended from its width to 64
// bits, so it is a canonical value of kind as well.
type arithType struct {
	kind TypeKind
	bits int
	alt  bool // long long, where kind says long, or long double, where it says double: see CType.Alt
}

func promoted(n *Node) arithType {
	t := arithType{kind: promotedType(n)}
	if n.BitWidth > 32 && n.BitWidth < intBits(t.kind) {
		t.bits = n.BitWidth
	}
	t.alt = n.CT != nil && n.CT.Alt && (t.isLong() || t.kind == TypeDouble)
	return t
}

// isLong reports whether t is long or unsigned long, which long long and
// unsigned long long are represented as.
func (t arithType) isLong() bool {
	return t.bits == 0 && (t.kind == TypeLong || t.kind == TypeUnsignedLong)
}

// width returns the number of bits of an integer type.
func (t arithType) width() int {
	if t.bits != 0 {
		return t.bits
	}
	return intBits(t.kind)
}

// setArithType makes t the type of expression n.
func (n *Node) setArithType(t arithType) TypeKind {
	n.Type, n.BitWidth, n.CT = t.kind, t.bits, nil
	if t.alt {
		n.CT = &CType{Kind: t.kind, Alt: true}
	}
	return n.Type
}

// sameBits gives n, whose value is that of e, the bit-field width of e.
func (n *Node) sameBits(e *Node) { n.BitWidth = e.BitWidth }

// commonType returns the common type of two promoted operands.
func commonType(a, b arithType) arithType {
	t := a
	switch wa, wb := a.width(), b.width(); {
	case a.bits == 0 && b.bits == 0 || isFPType(a.kind) || isFPType(b.kind):
		t = arithType{kind: arithKind(a.kind, b.kind)}
	case wa < wb || wa == wb && isUnsignedType(b.kind):
		t = b
	}
	// long long has the higher rank, and unsigned long does not fit in it.
	// Under -mlong-double-64 long double, a double here, has the higher rank
	// as well.
	if t.isLong() {
		t.alt = a.alt && a.isLong() || b.alt && b.isLong()
	} else {
		t.alt = t.kind == TypeDouble && (a.alt && a.kind == TypeDouble || b.alt && b.kind == TypeDouble)
	}
	return t
}

// binOpType returns the type in which "l op r" is computed, for arithmetic
// operands: the promoted left type for shifts, else the common type.
func binOpType(op string, l, r *Node) arithType {
	if op == "<<" || op == ">>" {
		return promoted(l)
	}
	return commonType(promoted(l), promoted(r))
}

func isComparison(op string) bool {
	switch op {
	case "<", "<=", ">", ">=", "==", "!=":
		return true
	}
	return false
}

// constant returns v converted to integer type t.
func (t arithType) constant(v int64) int64 {
	if t.bits != 0 {
		return extendConst(uint64(v), 0, t.bits, !isUnsignedType(t.kind))
	}
	return canonConst(v, t.kind)
}

// canonConst returns v converted to integer type t, as a canonical 64-bit
// value. Conversion to _Bool is not a truncation: see boolConst.
func canonConst(v int64, t TypeKind) int64 {
	if !isNarrowInt(t) {
		return v
	}
	return extendConst(uint64(v), 0, intBits(t), isSignedMem(t))
}

// fpToIntConst converts a floating-point constant to integer type t the way the
// generated code does: toward zero, saturating at 32 or 64 bits.
func fpToIntConst(v quad, t TypeKind) int64 {
	if v.isNaN() {
		return 0
	}
	unsigned, width := isUnsignedType(t), uint(64)
	if isNarrowInt(t) {
		width = 32
	}
	end := new(big.Int).Lsh(big.NewInt(1), width)
	least := new(big.Int)
	if !unsigned {
		end.Rsh(end, 1)
		least.Neg(end)
	}
	x := end.Sub(end, big.NewInt(1)) // the greatest value
	if v.isInf() {
		if v.negative() {
			x = least
		}
	} else if i, _ := v.big().Int(nil); i.Cmp(least) < 0 {
		x = least
	} else if i.Cmp(x) < 0 {
		x = i
	}
	if x.IsUint64() {
		return canonConst(int64(x.Uint64()), t)
	}
	return canonConst(x.Int64(), t)
}

// intToFPConst converts a canonical integer of type t to floating-point type to.
func intToFPConst(v int64, t, to TypeKind) quad {
	return roundFP(quadFromInt(intValue(constVal{ival: v}, t)), to) // a quad has every integer of 64 bits
}

// foldInt computes "a op b" on canonical operands of type t. ok is false when
// the operation must be left to run time (division by zero, a shift by a
// negative count or by 2^31 or more). A shift by the width of the type or
// more is what GCC folds it to (wideShift, constexpr.go).
func foldInt(op string, t TypeKind, a, b int64) (v int64, ok bool) {
	b2i := func(c bool) (int64, bool) {
		if c {
			return 1, true
		}
		return 0, true
	}
	unsigned := isUnsignedType(t) || isAddressType(t)
	switch op {
	case "+":
		v = a + b
	case "-":
		v = a - b
	case "*":
		v = a * b
	case "/", "%":
		if b == 0 {
			return 0, false
		}
		switch {
		case unsigned && op == "/":
			v = int64(uint64(a) / uint64(b))
		case unsigned:
			v = int64(uint64(a) % uint64(b))
		case op == "/":
			v = a / b
		default:
			v = a % b
		}
	case "&":
		v = a & b
	case "|":
		v = a | b
	case "^":
		v = a ^ b
	case "<<", ">>":
		if b < 0 || b >= wideShiftLimit {
			return 0, false
		}
		switch {
		case b >= int64(intBits(t)):
			v = wideShift(op, a < 0 && !unsigned)
		case op == "<<":
			v = a << uint(b)
		case unsigned:
			v = int64(uint64(a) >> uint(b))
		default:
			v = a >> uint(b)
		}
	case "==":
		return b2i(a == b)
	case "!=":
		return b2i(a != b)
	case "<", ">", "<=", ">=":
		less, greater := a < b, a > b
		if unsigned {
			less, greater = uint64(a) < uint64(b), uint64(a) > uint64(b)
		}
		switch op {
		case "<":
			return b2i(less)
		case ">":
			return b2i(greater)
		case "<=":
			return b2i(!greater)
		}
		return b2i(!less)
	default:
		return 0, false
	}
	return canonConst(v, t), true
}

// ── conversions ───────────────────────────────────────────────────────────────

// fpConst returns the address of a floating-point literal-pool constant.
func (g *irGen) fpConst(v quad) IRAddr {
	label := fmt.Sprintf("fc%d", len(g.prog.FConsts))
	g.prog.FConsts = append(g.prog.FConsts, IRFConst{Label: label, Value: v})
	return IRAddr{Kind: AddrFConst, FVal: v, Name: label}
}

// convert converts val from type from to type to (C11 §6.3) and returns the
// address of the result, which is canonical for to. Code is emitted only when
// the representation changes.
func (g *irGen) convert(val IRAddr, from, to TypeKind) IRAddr {
	if from == to || from == TypeVoid || to == TypeVoid || from == TypeStruct || to == TypeStruct {
		return val
	}
	switch {
	case to == TypeBool:
		return g.genNonzero(val, from)
	case to == TypeQuad:
		return g.convertToQuad(val, from)
	case from == TypeQuad:
		return g.convertFromQuad(val, to)
	case is128(to):
		if isFPType(from) {
			dst := g.alloc128Slot()
			g.emit(Quad{Op: IRFPTo128, Dst: dst, Src1: val, TypeHint: to})
			return dst
		}
		return g.widen128(val, from)
	case is128(from):
		if isFPType(to) {
			op := IRI128ToFP
			if from == TypeUint128 {
				op = IRU128ToFP
			}
			dst := g.newTemp()
			g.emit(Quad{Op: op, Dst: dst, Src1: val, TypeHint: to})
			return dst
		}
		lo := g.newTemp()
		g.emit(Quad{Op: IR64From128, Dst: lo, Src1: val})
		return g.canonical(lo, to)
	case isFPType(to):
		return g.convertToFP(val, from, to)
	case isFPType(from):
		if val.Kind == AddrFConst {
			return constAddr(int(fpToIntConst(val.FVal, to)))
		}
		dst := g.newTemp()
		g.emit(Quad{Op: IRDoubleToInt, Dst: dst, Src1: val, TypeHint: to})
		return dst
	}
	fb, tb := intBits(from), intBits(to)
	fromUnsigned := isUnsignedType(from) || fb == 64 && isAddressType(from)
	switch {
	case tb == 64:
		return val // a canonical value is already right modulo 2^64
	case fb < tb && (fromUnsigned || !isUnsignedType(to)):
		return val // every value of from is a value of to
	}
	return g.canonical(val, to)
}

// convertToFP converts val to floating-point type to.
func (g *irGen) convertToFP(val IRAddr, from, to TypeKind) IRAddr {
	if isFPType(from) {
		if to != TypeFloat && !isHalf(to) || isHalf(from) && to == TypeFloat {
			return val
		}
		if val.Kind == AddrFConst {
			if r := roundFP(val.FVal, to); r.isNaN() || r.equal(val.FVal) {
				return val
			}
		}
		dst := g.newTemp()
		g.emit(Quad{Op: IRFRound, Dst: dst, Src1: val, TypeHint: to})
		return dst
	}
	unsigned := from == TypeUnsignedLong || isAddressType(from)
	if val.Kind == AddrConst && intFitsFP(int64(val.IVal), unsigned, to) {
		return g.fpConst(intToFPConst(int64(val.IVal), from, to))
	}
	op := IRIntToDouble
	if unsigned {
		op = IRUintToDouble
	}
	dst := g.newTemp()
	g.emit(Quad{Op: op, Dst: dst, Src1: val, TypeHint: to})
	return dst
}

// genExprAs evaluates n and converts the result to type to.
func (g *irGen) genExprAs(n *Node, to TypeKind) IRAddr {
	if to == TypeStruct {
		return g.genStructValue(n)
	}
	return g.convert(g.genExpr(n), n.Type, to)
}

// convertExpr converts val, the value of n, to type to.
func (g *irGen) convertExpr(val IRAddr, n *Node, to arithType) IRAddr {
	val = g.convert(val, n.Type, to.kind)
	from := promoted(n)
	switch {
	case to.bits == 0 || from == to:
		return val
	case from.width() < to.bits && (isUnsignedType(from.kind) || !isUnsignedType(to.kind)):
		return val // every value of from is a value of to
	}
	return g.toWidth(val, to)
}

// toWidth makes a value canonical for t if t has the width of a bit-field.
func (g *irGen) toWidth(val IRAddr, t arithType) IRAddr {
	if t.bits == 0 {
		return val
	}
	return g.extendBits(val, 0, t.bits, !isUnsignedType(t.kind))
}

// genCond evaluates n as a condition: the result is zero exactly when n
// compares equal to 0.
func (g *irGen) genCond(n *Node) IRAddr {
	v := g.genExpr(n)
	if isComplex(n) {
		return g.complexNonzero(v, n.StructTag)
	}
	if isFPType(n.Type) || is128(n.Type) {
		return g.genNonzero(v, n.Type)
	}
	return v
}

// genNonzero returns 1 if val, a value of type t, compares unequal to 0, else 0.
func (g *irGen) genNonzero(val IRAddr, t TypeKind) IRAddr {
	switch {
	case val.Kind == AddrFConst:
		if !val.FVal.isZero() {
			return constAddr(1)
		}
		return constAddr(0)
	case t == TypeQuad:
		return g.genArith("!=", t, val, g.fpConst(quad{}))
	case isFPType(t):
		return g.genArith("!=", TypeDouble, val, g.fpConst(quad{}))
	case is128(t):
		return g.genArith("!=", t, val, g.widen128(constAddr(0), TypeInt))
	}
	return g.genArith("!=", TypeLong, val, constAddr(0))
}

// ── arithmetic ────────────────────────────────────────────────────────────────

// genArith emits "l op r". Both operands have already been converted to type t
// (for shifts, r has its own promoted integer type). The result has type t, or
// int for a comparison.
func (g *irGen) genArith(op string, t TypeKind, l, r IRAddr) IRAddr {
	if is128(t) {
		return g.gen128Arith(op, t, l, r)
	}
	if isFPType(t) {
		if l.Kind == AddrFConst && r.Kind == AddrFConst && isComparison(op) {
			if fpCompare(op, l.FVal, r.FVal) {
				return constAddr(1)
			}
			return constAddr(0)
		}
		if t == TypeQuad {
			return g.quadArith(op, l, r)
		}
		dst := g.newTemp()
		q := Quad{Op: fpBinOpToIR(op), Dst: dst, Src1: l, Src2: r}
		if (t == TypeFloat || isHalf(t)) && !isComparison(op) {
			q.TypeHint = t // round the result to this precision
		}
		g.emit(q)
		return dst
	}
	if l.Kind == AddrConst && r.Kind == AddrConst {
		if v, ok := foldInt(op, t, int64(l.IVal), int64(r.IVal)); ok {
			return constAddr(int(v))
		}
	}
	dst := g.newTemp()
	q := Quad{Op: binOpToIRTyped(op, t), Dst: dst, Src1: l, Src2: r}
	switch op {
	case "+", "-", "*", "<<", "/":
		if isNarrowInt(t) {
			q.TypeHint = t // the result can leave the range of t
		}
	}
	g.emit(q)
	return dst
}

// convertRight converts r, the value of n, for use as the right operand of an
// operation in type t: to t, or for shifts to its own promoted type.
func (g *irGen) convertRight(op string, r IRAddr, n *Node, t arithType) IRAddr {
	if op != "<<" && op != ">>" {
		return g.convertExpr(r, n, t)
	}
	rt := promoted(n)
	r = g.convertExpr(r, n, rt)
	if is128(rt.kind) && !is128(t.kind) {
		r = g.convert(r, rt.kind, TypeLong)
	}
	return r
}

// genArithIn is genArith for a type that can have the width of a bit-field.
func (g *irGen) genArithIn(op string, t arithType, l, r IRAddr) IRAddr {
	res := g.genArith(op, t.kind, l, r)
	switch op {
	case "+", "-", "*", "<<":
		return g.toWidth(res, t) // the result can leave the range of t
	}
	return res
}

// genBinOp emits IR for an arithmetic, bitwise, shift or comparison operator.
func (g *irGen) genBinOp(n *Node) IRAddr {
	ln, rn := n.Children[0], n.Children[1]
	if vectorNode(ln) != nil {
		return g.genVectorBinOp(n)
	}
	if isComplex(ln) || isComplex(rn) {
		return g.genComplexBinOp(n)
	}
	if isAddressType(ln.Type) || isAddressType(rn.Type) {
		lct, rct := decay(typeOf(ln)), decay(typeOf(rn))
		if !isAddressType(rn.Type) && (n.Op == "+" || n.Op == "-") {
			return g.genPtrArith(ln, rn, lct.Pointee, n.Op)
		}
		if !isAddressType(ln.Type) && n.Op == "+" {
			return g.genPtrArith(rn, ln, rct.Pointee, "+")
		}
		l := g.genExpr(ln)
		r := g.genExpr(rn)
		if n.Op == "-" {
			diff := g.genArith("-", TypeLong, l, r)
			if size := g.stride(lct.Pointee); size.Kind != AddrConst || size.IVal > 1 {
				diff = g.genArith("/", TypeLong, diff, size)
			}
			return diff
		}
		return g.genArith(n.Op, TypeUnsignedLong, l, r)
	}
	t := binOpType(n.Op, ln, rn)
	l := g.convertExpr(g.genExpr(ln), ln, t)
	r := g.convertRight(n.Op, g.genExpr(rn), rn, t)
	return g.genArithIn(n.Op, t, l, r)
}

// genUnary emits IR for the unary operators + - ~ and !.
func (g *irGen) genUnary(n *Node) IRAddr {
	child := n.Children[0]
	if n.Op == "!" {
		cond := g.genCond(child)
		return g.genArith("==", TypeLong, cond, constAddr(0))
	}
	if vectorNode(child) != nil {
		return g.genVectorUnary(n)
	}
	if isComplex(child) {
		return g.genComplexUnary(n)
	}
	t := promotedType(child)
	val := g.genExprAs(child, t)
	switch n.Op {
	case "+":
		return val
	case "~":
		if is128(t) {
			return g.gen128Arith("^", t, val, g.widen128(constAddr(-1), TypeInt))
		}
		if val.Kind == AddrConst {
			return constAddr(int(canonConst(^int64(val.IVal), t)))
		}
		dst := g.newTemp()
		q := Quad{Op: IRBitNot, Dst: dst, Src1: val}
		if isNarrowInt(t) {
			q.TypeHint = t
		}
		g.emit(q)
		return g.toWidth(dst, promoted(child))
	case "-":
		if isFPType(t) {
			if val.Kind == AddrFConst {
				return g.fpConst(val.FVal.neg())
			}
			if t == TypeQuad {
				return g.quadNeg(val)
			}
			dst := g.newTemp()
			g.emit(Quad{Op: IRFNeg, Dst: dst, Src1: val})
			return dst
		}
		if is128(t) {
			dst := g.alloc128Slot()
			g.emit(Quad{Op: IR128Neg, Dst: dst, Src1: val})
			return dst
		}
		return g.toWidth(g.genArith("-", t, constAddr(0), val), promoted(child))
	}
	panic("irgen: unknown unary operator " + n.Op)
}

// ── assignment operators ──────────────────────────────────────────────────────

// genAssign emits "lhs = rhs" and returns the value of lhs after it.
func (g *irGen) genAssign(n *Node) IRAddr {
	lhs, rhs := n.Children[0], n.Children[1]
	if isRunTimeStruct(lhs, g.prog.StructDefs) {
		depth := len(g.vlas)
		val := g.holding(func() IRAddr { return g.genStructValue(rhs) })
		val = g.storeLVal(g.genLVal(lhs), val)
		g.release(depth)
		return val
	}
	val := g.genExprAs(rhs, lhs.Type)
	return g.storeLVal(g.genLVal(lhs), val)
}

// genCompoundAssign emits "lhs op= rhs": the operation is done in the common
// type of both operands and the result converted back to the type of lhs, which
// is evaluated once.
func (g *irGen) genCompoundAssign(n *Node) IRAddr {
	lhs := n.Children[0]
	rhs := n.Children[1]
	if rhs == nil {
		rhs = &Node{Kind: KindNum, Type: TypeInt, Val: n.Val}
	}
	val := g.genExpr(rhs)
	lv := g.genLVal(lhs)
	return g.genUpdate(lv, lhs, n.Op, val, rhs, false)
}

// genIncDec emits x++ / x-- / ++x / --x. post selects the old value as result.
func (g *irGen) genIncDec(lhs *Node, isIncrement bool, post bool) IRAddr {
	op := "+"
	if !isIncrement {
		op = "-"
	}
	one := &Node{Kind: KindNum, Type: TypeInt, Val: 1}
	return g.genUpdate(g.genLVal(lhs), lhs, op, constAddr(1), one, post)
}

// genUpdate emits "lv = lv op val", where lhs is the node lv came from and rhs
// the node val came from. It returns the old value of lv if post, else the new.
func (g *irGen) genUpdate(lv lval, lhs *Node, op string, val IRAddr, rhs *Node, post bool) IRAddr {
	if lv.ct.Atomic {
		return g.atomicUpdate(lv, lhs, op, val, rhs, post)
	}
	if vectorNode(lhs) != nil {
		return g.genVectorUpdate(lv, lhs, op, val, rhs, post)
	}
	if isComplex(lhs) || isComplex(rhs) {
		return g.genComplexUpdate(lv, lhs, op, val, rhs, post)
	}
	old := g.loadLVal(lv)
	if post && lv.direct.Kind != AddrNone {
		old = g.snapshot(old, lhs.Type) // the value must survive the store
	}
	var res IRAddr
	if isAddressType(lhs.Type) {
		idx := g.scaleBy(g.convert(val, rhs.Type, TypeLong), lv.ct.Pointee)
		res = g.genArith(op, TypeLong, old, idx)
	} else {
		t := binOpType(op, lhs, rhs)
		res = g.genArithIn(op, t, g.convertExpr(old, lhs, t), g.convertRight(op, val, rhs, t))
		res = g.convert(res, t.kind, lhs.Type)
	}
	res = g.storeLVal(lv, res)
	if post {
		return old
	}
	return res
}

// snapshot copies a value out of a variable's own storage.
func (g *irGen) snapshot(val IRAddr, t TypeKind) IRAddr {
	if isWide(t) {
		dst := g.alloc128Slot()
		g.emit(Quad{Op: IR128Copy, Dst: dst, Src1: val})
		return dst
	}
	dst := g.newTemp()
	g.emitMove(dst, val, t)
	return dst
}

// emitMove copies a value of type t between two slots.
func (g *irGen) emitMove(dst, src IRAddr, t TypeKind) {
	op := IRCopy
	switch {
	case isWide(t):
		op = IR128Copy
	case isFPType(t):
		op = IRFCopy
	}
	g.emit(Quad{Op: op, Dst: dst, Src1: src})
}

// genTernary emits "c ? a : b"; both arms are converted to the result type.
func (g *irGen) genTernary(n *Node) IRAddr {
	var result IRAddr
	if isWide(n.Type) {
		result = g.alloc128Slot()
	} else {
		result = g.newTemp()
	}
	arm := func(e *Node) {
		var v IRAddr
		switch n.Type {
		case TypeVoid:
			g.genDiscard(e)
			return
		case TypeStruct:
			v = g.aggregatePtr(g.genStructValue(e))
		default:
			v = g.convertExpr(g.genExpr(e), e, promoted(n))
		}
		g.emitMove(result, v, n.Type)
	}
	omitted := n.Children[1].Kind == KindCondValue // x ?: y
	switch {
	case excluded(n.Children[0], condTrue, n.Children[1]):
		g.genDecided(n.Children[0])
		arm(n.Children[2])
		return result
	case excluded(n.Children[0], condFalse, n.Children[2]):
		if omitted {
			arm(n.Children[0]) // evaluated here, as the value
		} else {
			g.genDecided(n.Children[0])
			arm(n.Children[1])
		}
		return result
	}
	var cond IRAddr
	known := g.foldTruth(n.Children[0])
	if omitted {
		// The condition is evaluated once: its value is also the result.
		v := g.genExpr(n.Children[0])
		g.condValues[n.Children[1]] = v
		cond = v
		if t := n.Children[0].Type; isFPType(t) || is128(t) {
			cond = g.genNonzero(v, t)
		}
	} else {
		cond = g.genCond(n.Children[0])
	}
	elseLbl := g.newLabel()
	endLbl := g.newLabel()
	g.decided(IRJumpF, known)
	g.emit(Quad{Op: IRJumpF, Src1: cond, Extra: elseLbl})
	arm(n.Children[1])
	g.emitJump(endLbl)
	g.emitLabel(elseLbl)
	arm(n.Children[2])
	g.emitLabel(endLbl)
	return result
}
