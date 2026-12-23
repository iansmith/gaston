package main

import "fmt"

// lval designates an object: either a named scalar that the back end reads and
// writes directly, or a memory location base+off.
type lval struct {
	ct     *CType
	direct IRAddr       // named scalar or 128-bit variable; Kind == AddrNone otherwise
	base   IRAddr       // address value
	off    int          // byte offset from base
	bf     *StructField // non-nil for a bit-field
}

func is128(t TypeKind) bool { return t == TypeInt128 || t == TypeUint128 }

func constAddr(v int) IRAddr { return IRAddr{Kind: AddrConst, IVal: v} }

func (g *irGen) sizeof(ct *CType) int { return sizeofCT(ct, g.prog.StructDefs) }

// stride returns the distance between consecutive elements that a pointer to
// pointee steps over.
func (g *irGen) stride(pointee *CType) int {
	if pointee == nil {
		return 4 // pointee not recorded: treated as int, as in semcheck
	}
	return g.sizeof(pointee)
}

// addLocal gives the local variable name storage for an object of type ct.
func (g *irGen) addLocal(name string, ct *CType, align int) IRAddr {
	size, natural, err := layoutOf(ct, g.prog.StructDefs)
	if err != nil {
		panic(layoutError{fmt.Errorf("local '%s': %v", name, err)})
	}
	if natural > align {
		align = natural
	}
	inline := ct.Kind == TypeIntArray || ct.Kind == TypeStruct || is128(ct.Kind)
	g.fn.Locals = append(g.fn.Locals, IRLocal{
		Name: name, Type: ct.Kind, StructTag: ct.Tag, Size: size, Align: align, Inline: inline,
	})
	g.locals[name] = localInfo{isArray: inline}
	return IRAddr{Kind: AddrLocal, Name: name}
}

// addVLA allocates bytes bytes of stack at run time; the local name holds the
// address of the allocation.
func (g *irGen) addVLA(name string, bytes IRAddr) IRAddr {
	g.fn.HasVLA = true
	g.fn.Locals = append(g.fn.Locals, IRLocal{Name: name, Type: TypePtr, Size: 8, Align: 8, IsVLA: true})
	g.locals[name] = localInfo{isArray: true}
	slot := IRAddr{Kind: AddrLocal, Name: name}
	g.emit(Quad{Op: IRAllocaAlloc, Dst: slot, Src1: bytes})
	return slot
}

// isFuncName reports whether the KindVar node n names a function.
func (g *irGen) isFuncName(n *Node) bool {
	if _, ok := g.locals[n.Name]; ok {
		return false
	}
	if g.funcNames[n.Name] {
		return true
	}
	_, isVar := g.globals[n.Name]
	return n.Type == TypeFuncPtr && !isVar
}

// addOffset returns the address value base+off.
func (g *irGen) addOffset(base IRAddr, off int) IRAddr {
	if off == 0 {
		return base
	}
	if base.Kind == AddrConst {
		return constAddr(base.IVal + off)
	}
	dst := g.newTemp()
	g.emit(Quad{Op: IRAdd, Dst: dst, Src1: base, Src2: constAddr(off)})
	return dst
}

// scale returns idx*size.
func (g *irGen) scale(idx IRAddr, size int) IRAddr {
	if idx.Kind == AddrConst {
		return constAddr(idx.IVal * size)
	}
	if size == 1 {
		return idx
	}
	dst := g.newTemp()
	for shift := 1; shift < 31; shift++ {
		if size == 1<<shift {
			g.emit(Quad{Op: IRShl, Dst: dst, Src1: idx, Src2: constAddr(shift)})
			return dst
		}
	}
	g.emit(Quad{Op: IRMul, Dst: dst, Src1: idx, Src2: constAddr(size)})
	return dst
}

// aggregatePtr turns the result of evaluating a struct or array expression into
// a temporary holding its address. The result is the name of an aggregate, or a
// value (possibly a named pointer variable) that is the address.
func (g *irGen) aggregatePtr(addr IRAddr) IRAddr {
	if addr.Kind != AddrLocal && addr.Kind != AddrGlobal {
		return addr
	}
	dst := g.newTemp()
	g.emit(Quad{Op: IRGetAddr, Dst: dst, Src1: addr})
	return dst
}

// genLVal evaluates the designator n without accessing the object.
func (g *irGen) genLVal(n *Node) lval {
	ct := typeOf(n)
	aggregate := ct.Kind == TypeStruct || ct.Kind == TypeIntArray
	switch n.Kind {
	case KindVar:
		addr := g.addrOf(n.Name)
		if !aggregate {
			return lval{ct: ct, direct: addr}
		}
		ptr := g.newTemp()
		g.emit(Quad{Op: IRGetAddr, Dst: ptr, Src1: addr}) // loads the pointer of a VLA
		return lval{ct: ct, base: ptr}

	case KindIndexExpr:
		ptr := g.genExpr(n.Children[0])
		off := g.scale(g.genExpr(n.Children[1]), g.stride(typeOf(n.Children[0]).Pointee))
		if off.Kind == AddrConst {
			return lval{ct: ct, base: ptr, off: off.IVal}
		}
		addr := g.newTemp()
		g.emit(Quad{Op: IRAdd, Dst: addr, Src1: ptr, Src2: off})
		return lval{ct: ct, base: addr}

	case KindDeref:
		return lval{ct: ct, base: g.genExpr(n.Children[0])}

	case KindFieldAccess:
		f := g.lookupStructField(n)
		if f == nil {
			panic("irgen: struct has no field '" + n.Name + "'")
		}
		var lv lval
		if n.Children[0].Type == TypeStruct {
			lv = g.genLVal(n.Children[0])
		} else {
			lv = lval{base: g.genExpr(n.Children[0])}
		}
		lv.ct = ct
		lv.off += f.ByteOffset
		if f.IsBitField {
			lv.bf = f
		}
		return lv

	case KindCommaExpr:
		g.genExpr(n.Children[0])
		return g.genLVal(n.Children[1])

	case KindCompoundLit:
		addr := g.genExpr(n)
		if !aggregate {
			return lval{ct: ct, direct: addr}
		}
		return lval{ct: ct, base: addr}
	}
	if !aggregate {
		panic(fmt.Sprintf("irgen: expression kind %v is not an lvalue", n.Kind))
	}
	return lval{ct: ct, base: g.aggregatePtr(g.genExpr(n))}
}

// lvalAddr returns the address of the object as a value.
func (g *irGen) lvalAddr(lv lval) IRAddr {
	if lv.direct.Kind != AddrNone {
		dst := g.newTemp()
		g.emit(Quad{Op: IRAddrOf, Dst: dst, Src1: lv.direct})
		return dst
	}
	return g.addOffset(lv.base, lv.off)
}

// loadLVal returns the value of the object. The value of an array, struct or
// union is its address.
func (g *irGen) loadLVal(lv lval) IRAddr {
	kind := lv.ct.Kind
	switch {
	case lv.direct.Kind != AddrNone:
		return lv.direct
	case lv.bf != nil:
		return g.loadBits(lv)
	case kind == TypeStruct || kind == TypeIntArray || kind == TypeVoid || lv.ct.IsFuncType:
		return g.addOffset(lv.base, lv.off)
	case is128(kind):
		slot := g.alloc128Slot()
		g.emit(Quad{Op: IRStructCopy, Dst: slot, Src1: g.addOffset(lv.base, lv.off), Src2: constAddr(16)})
		return slot
	}
	return g.loadMem(lv.base, lv.off, kind)
}

func (g *irGen) loadMem(base IRAddr, off int, kind TypeKind) IRAddr {
	dst := g.newTemp()
	op := IRFieldLoad
	if isFPType(kind) {
		op = IRFFieldLoad
	}
	g.emit(Quad{Op: op, Dst: dst, Src1: base, Src2: constAddr(off), TypeHint: kind})
	return dst
}

func (g *irGen) storeMem(base IRAddr, off int, kind TypeKind, val IRAddr) {
	op := IRFieldStore
	if isFPType(kind) {
		op = IRFFieldStore
	}
	g.emit(Quad{Op: op, Dst: base, Src1: val, Src2: constAddr(off), TypeHint: kind})
}

// storeLVal converts val, an expression of kind from, to the type of the
// object, stores it, and returns the stored value.
func (g *irGen) storeLVal(lv lval, val IRAddr, from TypeKind) IRAddr {
	kind := lv.ct.Kind
	if kind == TypeStruct {
		dst := g.lvalAddr(lv)
		g.emit(Quad{Op: IRStructCopy, Dst: dst, Src1: val, Src2: constAddr(g.sizeof(lv.ct))})
		return dst
	}
	val = g.coerce(val, from, kind)
	if lv.direct.Kind != AddrNone {
		switch {
		case is128(kind):
			g.emit(Quad{Op: IR128Copy, Dst: lv.direct, Src1: val})
		case isFPType(kind):
			g.emit(Quad{Op: IRFCopy, Dst: lv.direct, Src1: val, TypeHint: kind})
		default:
			g.emit(Quad{Op: IRCopy, Dst: lv.direct, Src1: val})
		}
		return lv.direct
	}
	if lv.bf != nil {
		return g.storeBits(lv, val)
	}
	if is128(kind) {
		g.emit(Quad{Op: IRStructCopy, Dst: g.addOffset(lv.base, lv.off), Src1: val, Src2: constAddr(16)})
		return val
	}
	g.storeMem(lv.base, lv.off, kind, val)
	if kind == TypeFloat {
		return g.loadMem(lv.base, lv.off, kind) // the value rounded to float
	}
	return g.canonical(val, kind)
}

// coerce converts between the register representations of integers (64-bit),
// floating point (double) and 128-bit integers (address of a slot). It does not
// narrow integers. Conversion to _Bool tests for a nonzero value.
func (g *irGen) coerce(val IRAddr, from, to TypeKind) IRAddr {
	if to == TypeBool {
		if from == TypeBool {
			return val
		}
		return g.isNonzero(val, from)
	}
	unary := func(op IROpCode) {
		dst := g.newTemp()
		g.emit(Quad{Op: op, Dst: dst, Src1: val})
		val = dst
	}
	if is128(from) && !is128(to) {
		unary(IR64From128)
		from = TypeLong
	}
	if isFPType(to) {
		return g.coerceToFP(val, from)
	}
	if isFPType(from) {
		unary(IRDoubleToInt)
		from = TypeLong
	}
	if is128(to) {
		return g.widen128(val, from, to == TypeUint128)
	}
	return val
}

// canonical narrows val to the integer type kind: sign- or zero-extended to 64
// bits, exactly as a load of an object of that type produces it.
func (g *irGen) canonical(val IRAddr, kind TypeKind) IRAddr {
	size, ok := scalarSize(kind)
	if !ok || size >= 8 || isFPType(kind) {
		return val
	}
	return g.extendBits(val, 0, size*8, isSignedMem(kind))
}

// extendConst returns bits [off, off+width) of v as a 64-bit value.
func extendConst(v uint64, off, width int, signed bool) int64 {
	v <<= uint(64 - off - width)
	if signed {
		return int64(v) >> uint(64-width)
	}
	return int64(v >> uint(64-width))
}

// extendBits returns bits [off, off+width) of val as a 64-bit value.
func (g *irGen) extendBits(val IRAddr, off, width int, signed bool) IRAddr {
	if val.Kind == AddrConst {
		return constAddr(int(extendConst(uint64(val.IVal), off, width, signed)))
	}
	dst := g.newTemp()
	if off == 0 && (width == 8 || width == 16 || width == 32) {
		op := IRZeroExtend
		if signed {
			op = IRSignExtend
		}
		g.emit(Quad{Op: op, Dst: dst, Src1: val, Src2: constAddr(width)})
		return dst
	}
	op := IRUShr
	if signed {
		op = IRShr
	}
	top := val
	if off+width < 64 {
		top = g.newTemp()
		g.emit(Quad{Op: IRShl, Dst: top, Src1: val, Src2: constAddr(64 - off - width)})
	}
	g.emit(Quad{Op: op, Dst: dst, Src1: top, Src2: constAddr(64 - width)})
	return dst
}

func unsignedKind(t TypeKind) TypeKind {
	switch t {
	case TypeChar, TypeSignedChar, TypeUnsignedChar, TypeBool:
		return TypeUnsignedChar
	case TypeShort, TypeUnsignedShort:
		return TypeUnsignedShort
	case TypeInt, TypeUnsignedInt:
		return TypeUnsignedInt
	}
	return TypeUnsignedLong
}

// bitPiece is the part of a bit-field held by one memory unit.
type bitPiece struct {
	kind     TypeKind // unit to access
	off      int      // byte offset of the unit from the struct member's offset
	lo, n    int      // bits [lo, lo+n) of the unit ...
	valueBit int      // ... hold the field's bits starting here
}

// bitPieces splits a bit-field into memory units: its container, or single
// bytes in a packed struct, where the container may extend past the object.
func bitPieces(f *StructField) []bitPiece {
	if !f.IsPackedBits {
		return []bitPiece{{kind: unsignedKind(f.Type), lo: f.BitOffset, n: f.BitWidth}}
	}
	var out []bitPiece
	for done, bit := 0, f.BitOffset; done < f.BitWidth; {
		p := bitPiece{kind: TypeUnsignedChar, off: bit / 8, lo: bit % 8, valueBit: done}
		p.n = 8 - p.lo
		if p.n > f.BitWidth-done {
			p.n = f.BitWidth - done
		}
		out = append(out, p)
		done += p.n
		bit += p.n
	}
	return out
}

func (g *irGen) binTemp(op IROpCode, a, b IRAddr) IRAddr {
	dst := g.newTemp()
	g.emit(Quad{Op: op, Dst: dst, Src1: a, Src2: b})
	return dst
}

// signedBits reports whether a bit-field is sign-extended when read.
func (f *StructField) signedBits() bool { return !f.UnsignedBits && isSignedMem(f.Type) }

func (g *irGen) loadBits(lv lval) IRAddr {
	pieces := bitPieces(lv.bf)
	if len(pieces) == 1 {
		p := pieces[0]
		return g.extendBits(g.loadMem(lv.base, lv.off+p.off, p.kind), p.lo, p.n, lv.bf.signedBits())
	}
	acc := constAddr(0)
	for _, p := range pieces {
		part := g.extendBits(g.loadMem(lv.base, lv.off+p.off, p.kind), p.lo, p.n, false)
		if p.valueBit > 0 {
			part = g.binTemp(IRShl, part, constAddr(p.valueBit))
		}
		acc = g.binTemp(IRBitOr, acc, part)
	}
	return g.extendBits(acc, 0, lv.bf.BitWidth, lv.bf.signedBits())
}

func (g *irGen) storeBits(lv lval, val IRAddr) IRAddr {
	for _, p := range bitPieces(lv.bf) {
		bits := g.extendBits(val, p.valueBit, p.n, false)
		if p.lo > 0 {
			bits = g.binTemp(IRShl, bits, constAddr(p.lo))
		}
		if size, _ := scalarSize(p.kind); p.n < size*8 {
			mask := int(^uint64(0) >> uint(64-p.n) << uint(p.lo))
			old := g.loadMem(lv.base, lv.off+p.off, p.kind)
			bits = g.binTemp(IRBitOr, g.binTemp(IRBitAnd, old, constAddr(^mask)), bits)
		}
		g.storeMem(lv.base, lv.off+p.off, p.kind, bits)
	}
	return g.extendBits(val, 0, lv.bf.BitWidth, lv.bf.signedBits())
}

// zeroMem clears size bytes at base.
func (g *irGen) zeroMem(base IRAddr, size int) {
	off := 0
	for _, kind := range []TypeKind{TypeLong, TypeInt, TypeShort, TypeUnsignedChar} {
		unit, _ := scalarSize(kind)
		for ; off+unit <= size; off += unit {
			g.storeMem(base, off, kind, constAddr(0))
		}
	}
}

// genCond evaluates n as a truth value for a conditional jump.
func (g *irGen) genCond(n *Node) IRAddr {
	val := g.genExpr(n)
	if isFPType(n.Type) || is128(n.Type) {
		return g.isNonzero(val, n.Type)
	}
	return val
}

// isNonzero returns 1 if val, a value of type t, compares unequal to 0, else 0.
func (g *irGen) isNonzero(val IRAddr, t TypeKind) IRAddr {
	if isFPType(t) {
		return g.binTemp(IRFNe, val, g.fpZero())
	}
	if is128(t) {
		return g.binTemp(IR128Ne, val, g.widen128(constAddr(0), TypeInt, false))
	}
	return g.binTemp(IRNe, val, constAddr(0))
}

// arith emits a op b for the operands of a compound assignment or an increment
// of an object of type ct; from is the type of b. It returns the result and
// its type.
func (g *irGen) arith(op string, ct *CType, a, b IRAddr, from TypeKind) (IRAddr, TypeKind) {
	switch {
	case isPtrType(ct.Kind):
		irOp := IRAdd
		if op == "-" {
			irOp = IRSub
		}
		return g.binTemp(irOp, a, g.scale(b, g.stride(ct.Pointee))), ct.Kind
	case isFPType(ct.Kind) || isFPType(from):
		return g.binTemp(fpBinOpToIR(op), g.coerce(a, ct.Kind, TypeDouble), g.coerce(b, from, TypeDouble)), TypeDouble
	case is128(ct.Kind) || is128(from):
		kind := TypeInt128
		if ct.Kind == TypeUint128 || from == TypeUint128 {
			kind = TypeUint128
		}
		return g.gen128Op(op, a, ct.Kind, b, from, kind), kind
	}
	kind := ct.Kind
	if kind == TypeBool {
		kind = TypeInt // the promoted type: the result need not be 0 or 1
	}
	return g.binTemp(binOpToIRTyped(op, kind), a, b), kind
}

// genCompoundAssign generates lhs op= rhs.
func (g *irGen) genCompoundAssign(n *Node) IRAddr {
	rhs, rhsType := constAddr(n.Val), TypeInt
	if n.Children[1] != nil {
		rhs, rhsType = g.genExpr(n.Children[1]), n.Children[1].Type
	}
	lv := g.genLVal(n.Children[0])
	val, kind := g.arith(n.Op, lv.ct, g.loadLVal(lv), rhs, rhsType)
	return g.storeLVal(lv, val, kind)
}

// genIncDec generates ++/-- on lval; post selects the old value as the result.
func (g *irGen) genIncDec(target *Node, isIncrement bool, post bool) IRAddr {
	op := "-"
	if isIncrement {
		op = "+"
	}
	lv := g.genLVal(target)
	old := g.loadLVal(lv)
	if post && lv.direct.Kind != AddrNone {
		// The value of a named variable is read when it is used; keep a copy.
		snap := g.newTemp()
		switch {
		case is128(lv.ct.Kind):
			snap = g.alloc128Slot()
			g.emit(Quad{Op: IR128Copy, Dst: snap, Src1: old})
		case isFPType(lv.ct.Kind):
			g.emit(Quad{Op: IRFCopy, Dst: snap, Src1: old})
		default:
			g.emit(Quad{Op: IRCopy, Dst: snap, Src1: old})
		}
		old = snap
	}
	val, kind := g.arith(op, lv.ct, old, constAddr(1), TypeInt)
	stored := g.storeLVal(lv, val, kind)
	if post {
		return old
	}
	return stored
}
