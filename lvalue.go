package main

import "fmt"

// lval designates an object: either a named scalar that the back end reads and
// writes directly, or a memory location base+off.
type lval struct {
	ct     *CType
	direct IRAddr       // named scalar or 16-byte variable; Kind == AddrNone otherwise
	base   IRAddr       // address value
	off    int          // byte offset from base
	bf     *StructField // non-nil for a bit-field
}

func is128(t TypeKind) bool { return t == TypeInt128 || t == TypeUint128 }

func constAddr(v int) IRAddr { return IRAddr{Kind: AddrConst, IVal: v} }

func (g *irGen) sizeof(ct *CType) int { return sizeofCT(ct, g.prog.StructDefs) }

// stride returns the distance between consecutive elements that a pointer to
// pointee steps over: a constant, or the variable that holds it.
func (g *irGen) stride(pointee *CType) IRAddr {
	if pointee == nil {
		return constAddr(4) // pointee not recorded: treated as int, as in semcheck
	}
	if size := sizeVarOf(pointee, g.prog.StructDefs); size != "" {
		return g.addrOf(size)
	}
	return constAddr(g.sizeof(pointee))
}

// scaleBy returns the distance of idx elements of type pointee.
func (g *irGen) scaleBy(idx IRAddr, pointee *CType) IRAddr {
	stride := g.stride(pointee)
	if stride.Kind == AddrConst {
		return g.scale(idx, stride.IVal)
	}
	return g.genArith("*", TypeLong, idx, stride)
}

// addLocal gives the local variable name storage for an object of type ct.
func (g *irGen) addLocal(name string, ct *CType, align int) IRAddr {
	size, natural, err := layoutOf(ct, g.prog.StructDefs)
	if err != nil {
		panic(layoutError{err: fmt.Errorf("local '%s': %v", name, err)})
	}
	if natural > align {
		align = natural
	}
	inline := ct.Kind == TypeIntArray || ct.Kind == TypeStruct || isWide(ct.Kind)
	g.fn.Locals = append(g.fn.Locals, IRLocal{
		Name: name, Type: ct.Kind, StructTag: ct.Tag, Size: size, Align: align, Inline: inline,
	})
	g.locals[name] = localInfo{isArray: inline}
	return IRAddr{Kind: AddrLocal, Name: name}
}

// addVLA allocates bytes bytes of stack at run time, aligned to align and at
// least 16; the local name holds the address of the allocation.
func (g *irGen) addVLA(name string, bytes IRAddr, align int) IRAddr {
	g.fn.HasVLA = true
	g.fn.Locals = append(g.fn.Locals, IRLocal{Name: name, Type: TypePtr, Size: 8, Align: 8, IsVLA: true})
	g.locals[name] = localInfo{isArray: true}
	slot := IRAddr{Kind: AddrLocal, Name: name}
	g.emit(Quad{Op: IRAllocaAlloc, Dst: slot, Src1: bytes, Src2: constAddr(align)})
	g.noteStack()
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
		off := g.scaleBy(g.genExprAs(n.Children[1], TypeLong), typeOf(n.Children[0]).Pointee)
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
		for _, v := range f.OffsetVars {
			lv.base = g.binTemp(IRAdd, lv.base, g.addrOf(v))
		}
		lv.off += f.fixedOffset
		if f.IsBitField {
			lv.bf = f
		}
		return lv

	case KindCommaExpr:
		g.genDiscard(n.Children[0])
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
	case lv.ct.Atomic:
		return g.atomicLoad(lv)
	case lv.direct.Kind != AddrNone:
		return lv.direct
	case lv.bf != nil:
		return g.loadBits(lv)
	case kind == TypeStruct || kind == TypeIntArray || kind == TypeVoid || lv.ct.IsFuncType:
		return g.addOffset(lv.base, lv.off)
	}
	return g.loadMem(lv.base, lv.off, kind)
}

func (g *irGen) loadMem(base IRAddr, off int, kind TypeKind) IRAddr {
	if isWide(kind) {
		slot := g.alloc128Slot()
		g.emit(Quad{Op: IRStructCopy, Dst: slot, Src1: g.addOffset(base, off), Src2: constAddr(16)})
		return slot
	}
	dst := g.newTemp()
	op := IRFieldLoad
	if isFPType(kind) {
		op = IRFFieldLoad
	}
	g.emit(Quad{Op: op, Dst: dst, Src1: base, Src2: constAddr(off), TypeHint: kind})
	return dst
}

func (g *irGen) storeMem(base IRAddr, off int, kind TypeKind, val IRAddr) {
	if isWide(kind) {
		g.emit(Quad{Op: IRStructCopy, Dst: g.addOffset(base, off), Src1: val, Src2: constAddr(16)})
		return
	}
	op := IRFieldStore
	if isFPType(kind) {
		op = IRFFieldStore
	}
	g.emit(Quad{Op: op, Dst: base, Src1: val, Src2: constAddr(off), TypeHint: kind})
}

// storeLVal stores val, already converted to the type of the object, and
// returns the value the object then has.
func (g *irGen) storeLVal(lv lval, val IRAddr) IRAddr {
	kind := lv.ct.Kind
	switch {
	case lv.ct.Atomic:
		return g.atomicStore(lv, val)
	case kind == TypeStruct:
		dst := g.lvalAddr(lv)
		if size := sizeVarOf(lv.ct, g.prog.StructDefs); size != "" {
			g.copyRunTime(dst, g.aggregatePtr(val), g.addrOf(size))
			return dst
		}
		g.emit(Quad{Op: IRStructCopy, Dst: dst, Src1: val, Src2: constAddr(g.sizeof(lv.ct))})
		return dst
	case lv.direct.Kind != AddrNone:
		g.emitMove(lv.direct, val, kind)
	case lv.bf != nil:
		return g.storeBits(lv, val)
	default:
		g.storeMem(lv.base, lv.off, kind, val)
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

// accessBitOffset is where a load or a store finds the bit-field. Constant
// initializers use BitOffset, which is the record layout. Apple clang's
// packed ms_struct access after a zero-width field can sit at a later bit.
func (f *StructField) accessBitOffset() int { return f.BitOffset + f.BitSkew }

// bitPieces splits a bit-field into memory units: its container, or single
// bytes in a packed struct, where the container may extend past the object.
func bitPieces(f *StructField) []bitPiece {
	if !f.IsPackedBits {
		return []bitPiece{{kind: unsignedKind(f.Type), lo: f.accessBitOffset(), n: f.BitWidth}}
	}
	return bytePieces(f)
}

// storePieces are the memory units to write for a store into a bit-field: its
// container if no other member has a part of it, and otherwise the smallest
// unit that holds the bit-field, or its bytes.
func storePieces(f *StructField) []bitPiece {
	if f.StoreTo == 0 {
		return bitPieces(f)
	}
	for _, kind := range []TypeKind{TypeUnsignedChar, TypeUnsignedShort, TypeUnsignedInt} {
		size, _ := scalarSize(kind)
		bit := f.accessBitOffset()
		off := bit / 8 / size * size
		if lo := bit - off*8; lo+f.BitWidth <= size*8 && off >= f.StoreFrom && off+size <= f.StoreTo {
			return []bitPiece{{kind: kind, off: off, lo: lo, n: f.BitWidth}}
		}
	}
	return bytePieces(f)
}

func bytePieces(f *StructField) []bitPiece {
	var out []bitPiece
	for done, bit := 0, f.accessBitOffset(); done < f.BitWidth; {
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
func (f *StructField) signedBits() bool { return isSignedMem(f.Type) }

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
	for _, p := range storePieces(lv.bf) {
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
