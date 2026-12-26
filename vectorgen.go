package main

import (
	"fmt"
	"strings"
)

// vectorgen.go: the operators on vectors in IR, and the back end of IRSimd.
//
// A vector is an object in memory. An operator that AArch64 has an instruction
// for is an IRSimd for each 16 bytes, or for the 8 of a short vector; what it
// has none for (integer division, products of 64 bits, __int128 and long
// double, vectors of less than 8 bytes) is done element by element with the
// scalar operations.

// ── elements ──────────────────────────────────────────────────────────────────

// loadElem loads element i of the vector at base.
func (g *irGen) loadElem(base IRAddr, v *vecType, i int) IRAddr {
	return g.loadMem(base, i*v.elemSize(), v.elem.Kind)
}

func (g *irGen) storeElem(base IRAddr, v *vecType, i int, val IRAddr) {
	g.storeMem(base, i*v.elemSize(), v.elem.Kind, val)
}

// newVector returns storage for a new vector value and its address.
func (g *irGen) newVector(tag string) (slot, base IRAddr) {
	defineVector(g.prog.StructDefs, tag)
	slot = g.allocStructSlot(tag)
	return slot, g.aggregatePtr(slot)
}

// copyVector returns a copy of the vector value val.
func (g *irGen) copyVector(tag string, val IRAddr) IRAddr {
	slot, _ := g.newVector(tag)
	g.emit(Quad{Op: IRStructCopy, Dst: slot, Src1: val, Src2: constAddr(vectorOf(tag).size())})
	return slot
}

// eachElem returns a new vector of the type tag with the elements that f gives.
func (g *irGen) eachElem(tag string, f func(i int) IRAddr) IRAddr {
	v := vectorOf(tag)
	slot, base := g.newVector(tag)
	for i := 0; i < v.n; i++ {
		g.storeElem(base, v, i, f(i))
	}
	return slot
}

// ── instructions ──────────────────────────────────────────────────────────────

// simdArg is an operand of an instruction.
type simdArg struct {
	addr IRAddr
	typ  TypeKind
	tag  string // for TypeStruct, a vector or a structure of vectors
}

// simd emits an IRSimd: the instructions text on the operands, which are in
// v0, v1, ... and x0, x1, ... as the arguments of a function would be, with a
// result as a function's. dst is where a vector result goes; it may be the
// address of a part of an object.
func (g *irGen) simd(text string, result TypeKind, tag string, dst IRAddr, args ...simdArg) {
	for _, a := range args {
		op := IRParam
		if isFPType(a.typ) {
			op = IRFParam
		}
		g.emit(Quad{Op: op, Src1: a.addr, TypeHint: a.typ, StructTag: a.tag})
	}
	q := Quad{Op: IRSimd, Extra: text, TypeHint: result, StructTag: tag}
	if result == TypeStruct {
		q.Src2 = dst
	} else {
		q.Dst = dst
	}
	g.emit(q)
}

// arrangement returns the suffix of a vector register with bytes bytes of
// elements of size bytes: "4s".
func arrangement(bytes, size int) string {
	return fmt.Sprintf("%d%c", bytes/size, "bhsd"[log2(size)])
}

func log2(n int) int {
	k := 0
	for ; n > 1; n >>= 1 {
		k++
	}
	return k
}

// simdOperators are the instructions of the operators on two vectors, for
// signed integers, unsigned integers and floating-point elements: "%" stands
// for the arrangement, and "@" for that of the same register as bytes. The
// operands are v0 and v1.
var simdOperators = map[string][3]string{
	"+":  {"add v0.%, v0.%, v1.%", "add v0.%, v0.%, v1.%", "fadd v0.%, v0.%, v1.%"},
	"-":  {"sub v0.%, v0.%, v1.%", "sub v0.%, v0.%, v1.%", "fsub v0.%, v0.%, v1.%"},
	"*":  {"mul v0.%, v0.%, v1.%", "mul v0.%, v0.%, v1.%", "fmul v0.%, v0.%, v1.%"},
	"/":  {"", "", "fdiv v0.%, v0.%, v1.%"},
	"&":  {"and v0.@, v0.@, v1.@", "and v0.@, v0.@, v1.@", ""},
	"|":  {"orr v0.@, v0.@, v1.@", "orr v0.@, v0.@, v1.@", ""},
	"^":  {"eor v0.@, v0.@, v1.@", "eor v0.@, v0.@, v1.@", ""},
	"<<": {"sshl v0.%, v0.%, v1.%", "ushl v0.%, v0.%, v1.%", ""},
	">>": {"neg v1.%, v1.%; sshl v0.%, v0.%, v1.%", "neg v1.%, v1.%; ushl v0.%, v0.%, v1.%", ""},
	"==": {"cmeq v0.%, v0.%, v1.%", "cmeq v0.%, v0.%, v1.%", "fcmeq v0.%, v0.%, v1.%"},
	"!=": {"cmeq v0.%, v0.%, v1.%; not v0.@, v0.@", "cmeq v0.%, v0.%, v1.%; not v0.@, v0.@", "fcmeq v0.%, v0.%, v1.%; not v0.@, v0.@"},
	">":  {"cmgt v0.%, v0.%, v1.%", "cmhi v0.%, v0.%, v1.%", "fcmgt v0.%, v0.%, v1.%"},
	">=": {"cmge v0.%, v0.%, v1.%", "cmhs v0.%, v0.%, v1.%", "fcmge v0.%, v0.%, v1.%"},
	"<":  {"cmgt v0.%, v1.%, v0.%", "cmhi v0.%, v1.%, v0.%", "fcmgt v0.%, v1.%, v0.%"},
	"<=": {"cmge v0.%, v1.%, v0.%", "cmhs v0.%, v1.%, v0.%", "fcmge v0.%, v1.%, v0.%"},

	"unary -": {"neg v0.%, v0.%", "neg v0.%, v0.%", "fneg v0.%, v0.%"},
	"unary ~": {"not v0.@, v0.@", "not v0.@, v0.@", ""},
}

// simdOperator returns the instructions of the operator op for bytes bytes of
// elements of the type kind, "" if there are none.
func simdOperator(op string, kind TypeKind, bytes int) string {
	size, _ := scalarSize(kind)
	if size > 8 || bytes < 8 || isHalf(kind) || op == "*" && size == 8 && !isFPType(kind) {
		return ""
	}
	class := 0
	switch {
	case isFPType(kind):
		class = 2
	case partUnsigned(kind):
		class = 1
	}
	text := simdOperators[op][class]
	text = strings.ReplaceAll(text, "@", arrangement(bytes, 1))
	if bytes == size { // one element: the register as a scalar, "d0"
		for _, r := range []string{"0", "1"} {
			text = strings.ReplaceAll(text, "v"+r+".%", "d"+r)
		}
	}
	return strings.ReplaceAll(text, "%", arrangement(bytes, size))
}

// vectorChunks applies the instructions text, which are for bytes bytes, to
// all of the vectors args, and returns the result, of the type tag.
func (g *irGen) vectorChunks(text, tag string, bytes int, args []IRAddr, elems []*CType) IRAddr {
	res := vectorOf(tag)
	slot, base := g.newVector(tag)
	size := res.size()
	if bytes == size {
		base = slot
	}
	part := func(elem *CType) string {
		s, _ := scalarSize(elem.Kind)
		t := vectorTag(elem, bytes/s)
		defineVector(g.prog.StructDefs, t)
		return t
	}
	for off := 0; off < size; off += bytes {
		at := func(p IRAddr) IRAddr {
			if off == 0 {
				return p
			}
			return g.addOffset(g.aggregatePtr(p), off)
		}
		var operands []simdArg
		for i, a := range args {
			operands = append(operands, simdArg{addr: at(a), typ: TypeStruct, tag: part(elems[i])})
		}
		g.simd(text, TypeStruct, part(res.elem), at(base), operands...)
	}
	return slot
}

// ── operators ─────────────────────────────────────────────────────────────────

// vectorArith computes "l op r", of vectors with elements of the type elem,
// with a result of the type tag.
func (g *irGen) vectorArith(op, tag string, elem *CType, l, r IRAddr) IRAddr {
	res := vectorOf(tag)
	bytes := min(res.size(), 16)
	if text := simdOperator(op, elem.Kind, bytes); text != "" {
		return g.vectorChunks(text, tag, bytes, []IRAddr{l, r}, []*CType{elem, elem})
	}
	v := &vecType{elem: elem, n: res.n}
	lp, rp := g.aggregatePtr(l), g.aggregatePtr(r)
	kind := elem.Kind
	return g.eachElem(tag, func(i int) IRAddr {
		x, y := g.loadElem(lp, v, i), g.loadElem(rp, v, i)
		switch {
		case isComparison(op):
			if !isFPType(kind) {
				return g.maskOf(g.genArith(op, promoteKind(kind), x, y), res.elem.Kind)
			}
			return g.maskOf(g.genArith(op, kind, x, y), res.elem.Kind)
		case op == "<<" || op == ">>":
			y = g.convert(y, kind, TypeLong)
		}
		return g.partArith(op, kind, x, y)
	})
}

// maskOf returns the element of the type kind that a comparison gives for the
// truth value c: 0 or -1.
func (g *irGen) maskOf(c IRAddr, kind TypeKind) IRAddr {
	return g.convert(g.genArith("-", TypeLong, constAddr(0), c), TypeLong, kind)
}

// splat returns a vector of the type tag whose elements are all val, a value
// of their type.
func (g *irGen) splat(tag string, val IRAddr) IRAddr {
	v := vectorOf(tag)
	size, bytes := v.elemSize(), min(v.size(), 16)
	if size > 8 || bytes < 8 || bytes == size {
		return g.eachElem(tag, func(int) IRAddr { return val })
	}
	text := fmt.Sprintf("dup v0.%s, %c0", arrangement(bytes, size), "wwwx"[log2(size)])
	if v.isFP() {
		text = fmt.Sprintf("dup v0.%s, v0.%c[0]", arrangement(bytes, size), "bhsd"[log2(size)])
	}
	slot, base := g.newVector(tag)
	part := vectorTag(v.elem, bytes/size)
	defineVector(g.prog.StructDefs, part)
	for off := 0; off < v.size(); off += bytes {
		g.simd(text, TypeStruct, part, g.addOffset(base, off), simdArg{addr: val, typ: v.elem.Kind})
	}
	return slot
}

// vectorOperand evaluates an operand of an operator; later is evaluated after
// it and must not change the value.
func (g *irGen) vectorOperand(n, later *Node) IRAddr {
	val := g.genExpr(n)
	if later != nil && hasEffect(later) && vectorNode(n) != nil && !isFreshVector(n) {
		return g.copyVector(n.StructTag, val)
	}
	return val
}

// isFreshVector reports whether the value of n is storage that nothing else
// refers to.
func isFreshVector(n *Node) bool {
	switch n.Kind {
	case KindBinOp, KindCall, KindIndirectCall, KindFuncPtrCall:
		return true
	case KindCast:
		return n.Op == splatOp
	case KindUnary:
		return n.Op != "+"
	}
	return false
}

// genVectorBinOp generates the binary operator n on vectors.
func (g *irGen) genVectorBinOp(n *Node) IRAddr {
	ln, rn := n.Children[0], n.Children[1]
	l := g.vectorOperand(ln, rn)
	r := g.genExpr(rn)
	return g.vectorOp(n.Op, n.StructTag, l, ln, r, rn)
}

// splatFirst reports whether gcc makes n the first operand of an addition or
// a multiplication, whose result is the first one if both are NaNs: copies of
// a scalar that is not a constant.
func splatFirst(n *Node) bool {
	return n.Kind == KindCast && n.Op == splatOp && n.Children[0].Kind != KindNum && n.Children[0].Kind != KindFNum
}

// vectorOp computes "l op r", the values of ln and rn, of which ln is a
// vector and rn is one or a shift count, with a result of the type tag.
func (g *irGen) vectorOp(op, tag string, l IRAddr, ln *Node, r IRAddr, rn *Node) IRAddr {
	lv, rv := vectorNode(ln), vectorNode(rn)
	elem := lv.elem
	switch {
	case lv.isFP() && (op == "+" || op == "*") && splatFirst(rn):
		l, r = r, l
	case rv == nil:
		r = g.splat(ln.StructTag, g.convert(r, rn.Type, elem.Kind))
	case isComparison(op) && !lv.isFP() && partUnsigned(rv.elem.Kind):
		elem = rv.elem // unsigned if one of the two is
	}
	return g.vectorArith(op, tag, elem, l, r)
}

// genVectorUnary generates + - ~ of a vector.
func (g *irGen) genVectorUnary(n *Node) IRAddr {
	val := g.genExpr(n.Children[0])
	if n.Op == "+" {
		return val
	}
	v := vectorNode(n)
	bytes := min(v.size(), 16)
	if text := simdOperator("unary "+n.Op, v.elem.Kind, bytes); text != "" {
		return g.vectorChunks(text, n.StructTag, bytes, []IRAddr{val}, []*CType{v.elem})
	}
	base, kind := g.aggregatePtr(val), v.elem.Kind
	return g.eachElem(n.StructTag, func(i int) IRAddr {
		x := g.loadElem(base, v, i)
		if n.Op == "-" {
			return g.partNeg(kind, x)
		}
		ones := constAddr(-1)
		if is128(kind) {
			ones = g.widen128(ones, TypeInt)
		}
		return g.partArith("^", kind, x, ones)
	})
}

// genVectorUpdate is genUpdate for a vector object.
func (g *irGen) genVectorUpdate(lv lval, lhs *Node, op string, val IRAddr, rhs *Node, post bool) IRAddr {
	old := g.loadLVal(lv)
	if post {
		old = g.copyVector(lhs.StructTag, old)
	}
	if vectorNode(rhs) == nil && op != "<<" && op != ">>" { // the 1 of ++ and --
		val = g.splat(lhs.StructTag, g.convert(val, rhs.Type, vectorNode(lhs).elem.Kind))
		rhs = lhs
	}
	res := g.storeLVal(lv, g.vectorOp(op, lhs.StructTag, old, lhs, val, rhs))
	if post {
		return old
	}
	return res
}

// genVectorCast generates the cast n to or from a vector type.
func (g *irGen) genVectorCast(n *Node) IRAddr {
	e := n.Children[0]
	val := g.genExpr(e)
	to, from := vectorNode(n), vectorNode(e)
	switch {
	case n.Op == splatOp:
		return g.splat(n.StructTag, g.convert(val, e.Type, to.elem.Kind))
	case to != nil && from != nil:
		return val // the same bits
	case to != nil:
		slot, base := g.newVector(n.StructTag)
		g.storeMem(base, 0, e.Type, val)
		return slot
	}
	return g.loadMem(g.aggregatePtr(val), 0, n.Type)
}

// ── back end ──────────────────────────────────────────────────────────────────

// emitSimd emits IRSimd.
func (g *elfGen) emitSimd(q Quad) {
	if stack, _ := g.emitArgs(); stack != 0 {
		panic("elfgen: too many operands of " + q.Extra)
	}
	for _, line := range strings.Split(q.Extra, ";") {
		if line = strings.TrimSpace(line); line != "" {
			g.cb.emit(simdWord(line))
		}
	}
	g.takeResult(q)
}

// asmVectorKind is a scalar type of the size of the vector e, by which an asm
// statement moves it to and from a register, and 0 if e is not a vector that
// has a register.
func asmVectorKind(e *Node) TypeKind {
	if v := vectorNode(e); v != nil {
		switch v.size() {
		case 8:
			return TypeDouble
		case 16:
			return TypeQuad
		}
	}
	return 0
}
