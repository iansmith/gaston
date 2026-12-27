package main

import "fmt"

// asmaggregate.go — structures, unions and arrays as operands of an asm that
// are in a register, and operands of one kind of type in the register of
// another.
//
// gcc keeps an aggregate in a register if it has the size of one and no
// member that does not: a structure of 4 characters, but not one of 3 and 1.
// The register has the bytes of the object, zeros above them.

// registerSize returns the size of an object of type ct if gcc has registers
// for it, one or a pair, else 0.
func (st *symTable) registerSize(ct *CType) int {
	size, _, err := layoutOf(ct, st.structDefs)
	if err != nil || size != 1 && size != 2 && size != 4 && size != 8 && size != 16 {
		return 0
	}
	if ct.Kind != TypeStruct || isComplexCT(ct) || vectorOf(ct.Tag) != nil {
		return size
	}
	for _, f := range st.structDefs[ct.Tag].Fields {
		if f.IsBitField {
			continue
		}
		fieldSize, _, err := layoutOf(f.CT, st.structDefs)
		if f.IsFlexArray || err != nil || fieldSize > 0 && st.registerSize(f.CT) == 0 {
			return 0
		}
	}
	return size
}

// isAsmAggregate reports whether the operand e is an aggregate: an array only
// where it is not converted to a pointer.
func isAsmAggregate(e *Node, isOutput bool) bool {
	return e.Type == TypeStruct || isOutput && e.Type == TypeIntArray
}

// registerKind is the integer type, or that of 16 bytes, that has the bits of
// an object of that size.
func registerKind(size int) TypeKind {
	switch size {
	case 1:
		return TypeUnsignedChar
	case 2:
		return TypeUnsignedShort
	case 4:
		return TypeUnsignedInt
	case 8:
		return TypeUnsignedLong
	}
	return TypeQuad
}

// asmAggregatePlace is asmPlaceOf for an aggregate that is not a vector in a
// SIMD&FP register, where a register is allowed.
func (st *symTable) asmAggregatePlace(o *Node, alt asmAlt) (asmPlace, string) {
	ct := typeOf(o.Children[0])
	size := st.registerSize(ct)
	switch {
	case size > 0 && size <= 8 && alt.reg:
		return asmPlace{kind: asmInReg, bits: registerKind(size)}, ""
	case size > 0 && alt.vec > 0 && !(size == 16 && isComplexCT(ct)):
		return asmPlace{kind: asmInVec, reg: alt.vec, bits: registerKind(size)}, ""
	case size == 16 && alt.reg:
		return asmPlace{}, "a structure in two registers of an asm is not supported"
	}
	return asmPlace{}, fmt.Sprintf("impossible constraint \"%s\" in asm: there is no register for an operand of this type", o.Name)
}

// asmTied returns how the input e is brought into the register of an output of
// limit bytes that is an integer or a pointer (plain) or not. ok is false if
// that has no room for it.
func (st *symTable) asmTied(e *Node, limit int, plain bool) (bits TypeKind, ok bool) {
	if e.Type == TypeStruct {
		size := st.registerSize(typeOf(e))
		return registerKind(size), size > 0 && size <= limit
	}
	kind := decay(typeOf(e)).Kind
	size, ok := scalarSize(kind)
	if ok = ok && size <= limit; ok && !plain && size < 8 {
		bits = registerKind(size) // zeros above it, not copies of its sign
	}
	return bits, ok
}

// asmBitsTie reports whether an output and an input that a matching constraint
// ties and whose types have nothing to do with each other are both in
// registers: the output has the bits of the input then.
func (st *symTable) asmBitsTie(out, in *Node) bool {
	inType := typeOf(in)
	if in.Type != TypeStruct {
		inType = decay(inType)
	}
	return st.registerSize(typeOf(out)) > 0 && st.registerSize(inType) > 0
}

// genBitsTie returns the value of the input in as that of the output out. The
// bytes that in does not have are zero.
func (g *irGen) genBitsTie(out, in *Node) IRAddr {
	val := g.genExpr(in)
	buf := g.aggregatePtr(g.addLocal(fmt.Sprintf("#asm%d", g.tempN), leafCType(TypeInt128), 0))
	g.tempN++
	g.storeMem(buf, 0, TypeLong, constAddr(0))
	g.storeMem(buf, 8, TypeLong, constAddr(0))
	if in.Type == TypeStruct {
		g.emit(Quad{Op: IRStructCopy, Dst: buf, Src1: val, Src2: constAddr(g.sizeof(typeOf(in)))})
	} else {
		g.storeMem(buf, 0, decay(typeOf(in)).Kind, val)
	}
	if isAsmAggregate(out, true) {
		return buf
	}
	return g.loadMem(buf, 0, out.Type)
}

// storeAsmOutput stores the output val. That of an aggregate is its address.
func (g *irGen) storeAsmOutput(lv lval, val IRAddr) {
	if lv.ct.Kind == TypeIntArray {
		g.emit(Quad{Op: IRStructCopy, Dst: g.lvalAddr(lv), Src1: val, Src2: constAddr(g.sizeof(lv.ct))})
		return
	}
	g.storeLVal(lv, val)
}
