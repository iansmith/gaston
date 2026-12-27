// atomictype.go — _Atomic, the qualifier and the specifier _Atomic(type) of
// C11 (6.7.2.4, 6.7.3).
//
// An atomic type is CType.Atomic. It travels with the other qualifiers
// (qualAtomic in compat.go) because it is written where they are and is lost
// where they are, when an object's value is taken; unlike them it makes
// another type: a pointer to an atomic type and one to the plain type do not
// convert to each other.
//
// An object of atomic type is read, written and updated atomically, in the
// sequentially consistent order, by the operators of the language: irgen's
// loadLVal, storeLVal and genUpdate hand such an object to atomicLoad,
// atomicStore and atomicUpdate here, which use the operations of atomics.go.
// The object can be of any type of 1, 2, 4 or 8 bytes: a floating-point value
// or a structure goes through memory as the integer of its size. Other sizes
// would need a lock, which is libatomic's business: such an access is a
// compile error. Initialization is not an access in this sense, as C says, but
// uses the same store.
//
// As in gcc for AArch64, an atomic type has the size of its plain type, and
// the alignment of the integer of that size if it has 1, 2, 4, 8 or 16 bytes.
package main

import "fmt"

// atomicSpecifierAhead reports whether the _Atomic just read is followed by a
// left parenthesis, which makes it the type specifier (C11 6.7.2.4p4).
func (l *lexer) atomicSpecifierAhead() bool {
	for i := l.pos; i < len(l.src); i++ {
		switch l.src[i] {
		case ' ', '\t', '\n', '\r', '\f', '\v':
			continue
		}
		return l.src[i] == '('
	}
	return false
}

// canBeAtomic reports whether ct can be qualified with _Atomic, and says why
// if not (C11 6.7.3p3).
func (l *lexer) canBeAtomic(ct *CType) bool {
	switch {
	case ct.Kind == TypeIntArray:
		l.Error("'_Atomic'-qualified array type")
	case ct.IsFuncType:
		l.Error("'_Atomic'-qualified function type")
	default:
		return true
	}
	return false
}

// atomicType is the type that _Atomic(ct) names (C11 6.7.2.4p3).
func (l *lexer) atomicType(ct *CType) *CType {
	switch {
	case !l.canBeAtomic(ct):
		return ct
	case ct.quals() != 0:
		l.Error("'_Atomic' applied to a qualified type")
		return ct
	}
	return qualified(ct, qualAtomic)
}

// inFuncType returns the type that a parameter or a return value declared
// with type ct has in the type of its function: ct without its qualifiers,
// except that an atomic type stays one. C11 takes the unqualified version
// (6.7.6.3p15); gcc does not count _Atomic among the qualifiers there, so
// "int f(_Atomic int)" and "int f(int)" are conflicting types.
func inFuncType(ct *CType) *CType { return atomicAs(ct, unqualified(ct)) }

// atomicAs returns the unqualified type to, atomic if from is: what gcc makes
// of an atomic type where a type loses its qualifiers or is promoted (an
// argument of type _Atomic short is passed as an _Atomic int).
func atomicAs(from, to *CType) *CType {
	if !from.Atomic {
		return to
	}
	return qualified(to, qualAtomic)
}

// atomicBitField reports a bit-field of atomic type.
func (l *lexer) atomicBitField(name string, ct *CType) {
	if ct.Atomic {
		l.Error(fmt.Sprintf("bit-field '%s' has atomic type", name))
	}
}

// atomicAlign is the alignment of an atomic type whose plain type has the
// given size and alignment.
func atomicAlign(size, align int) int {
	if size <= 16 && size&(size-1) == 0 && size > align {
		return size
	}
	return align
}

// atomicAccess returns the address of the atomic object lv and the size of
// its accesses.
func (g *irGen) atomicAccess(lv lval) (ptr IRAddr, size int) {
	size = g.sizeof(lv.ct)
	if !lockFree(g.target, size) {
		what, also := "object", ""
		if isComplexCT(lv.ct) {
			// The complex types are told apart by size alone: say which this is.
			what, also = lv.ct.Tag, ", as "+complexFloatTag+" is"
		}
		panic(layoutError{err: fmt.Errorf("access to an _Atomic %s of %d bytes needs the locks of libatomic, which is not provided; %s are done inline%s", what, size, lockFreeSizes(g.target), also)})
	}
	return g.lvalAddr(lv), size
}

// atomicWord reports whether a value of kind t is itself the integer that an
// atomic access moves; a floating-point value or a structure is that integer
// only in memory.
func atomicWord(t TypeKind) bool { return isIntegerType(t) || isPtrType(t) }

// atomicBits returns the object representation of val, a value of type ct, as
// an integer of size bytes.
func (g *irGen) atomicBits(val IRAddr, ct *CType, size int) IRAddr {
	if atomicWord(ct.Kind) {
		return val
	}
	if ct.Kind == TypeStruct {
		// The value of a structure is its address, or its name.
		return g.loadMem(g.aggregatePtr(val), 0, atomicUnsigned(size))
	}
	at := g.aggregatePtr(g.alloc128Slot())
	g.storeMem(at, 0, ct.Kind, val)
	return g.loadMem(at, 0, atomicUnsigned(size))
}

// atomicValue is the inverse of atomicBits.
func (g *irGen) atomicValue(bits IRAddr, ct *CType, size int) IRAddr {
	if atomicWord(ct.Kind) {
		return bits
	}
	at := g.aggregatePtr(g.alloc128Slot())
	g.storeMem(at, 0, atomicUnsigned(size), bits)
	if ct.Kind == TypeStruct {
		return at
	}
	return g.loadMem(at, 0, ct.Kind)
}

// atomicKind is the type as which the object is loaded and stored.
func atomicKind(ct *CType, size int) TypeKind {
	if atomicWord(ct.Kind) {
		return ct.Kind
	}
	return atomicUnsigned(size)
}

// atomicLoad returns the value of the atomic object lv.
func (g *irGen) atomicLoad(lv lval) IRAddr {
	ptr, size := g.atomicAccess(lv)
	bits := g.newTemp()
	g.emit(Quad{Op: IRAtomicLoad, Dst: bits, Src1: ptr, TypeHint: atomicKind(lv.ct, size)})
	return g.atomicValue(bits, lv.ct, size)
}

// atomicStore stores val, already converted to the type of the atomic object
// lv, and returns the value stored.
func (g *irGen) atomicStore(lv lval, val IRAddr) IRAddr {
	ptr, size := g.atomicAccess(lv)
	g.emit(Quad{Op: IRAtomicStore, Dst: ptr, Src1: g.atomicBits(val, lv.ct, size), TypeHint: atomicKind(lv.ct, size)})
	return val
}

// atomicUpdate emits "lv = lv op val" for the atomic object lv as one atomic
// step, where lhs is the node lv came from and rhs the node val came from. It
// returns the old value of lv if post, else the new.
//
// An integer or pointer and +, -, &, | or ^ with an integer is one
// read-modify-write operation. Everything else computes the new value from
// the old one and stores it only if the object still holds the old one,
// repeating with what it holds otherwise.
func (g *irGen) atomicUpdate(lv lval, lhs *Node, op string, val IRAddr, rhs *Node, post bool) IRAddr {
	ptr, size := g.atomicAccess(lv)
	ct := lv.ct
	kind := atomicKind(ct, size)
	address := isAddressType(lhs.Type)

	rmw := map[string]string{"+": "add", "-": "sub", "&": "and", "|": "or", "^": "xor"}[op]
	if rmw != "" && atomicWord(ct.Kind) && ct.Kind != TypeBool && isIntegerType(rhs.Type) && !is128(rhs.Type) {
		var by IRAddr
		if address {
			by = g.scaleBy(g.convert(val, rhs.Type, TypeLong), ct.Pointee)
		} else {
			by = g.convert(val, rhs.Type, ct.Kind)
		}
		old := g.newTemp()
		g.emit(Quad{Op: IRAtomicRMW, Dst: old, Src1: ptr, Src2: by, Extra: rmw, TypeHint: kind})
		if post {
			return old
		}
		return g.canonical(g.genArith(op, TypeLong, old, by), ct.Kind)
	}

	// seen holds the object as last read; old is its value.
	seen := g.newTemp()
	g.emit(Quad{Op: IRAtomicLoad, Dst: seen, Src1: ptr, TypeHint: kind})
	retry, done := g.newLabel(), g.newLabel()
	g.emitLabel(retry)
	old := g.atomicValue(seen, ct, size)
	var res IRAddr
	if isComplex(lhs) || isComplex(rhs) {
		res = g.complexUpdated(old, lhs, op, val, rhs)
	} else if address {
		res = g.genArith(op, TypeLong, old, g.scaleBy(g.convert(val, rhs.Type, TypeLong), ct.Pointee))
	} else {
		t := binOpType(op, lhs, rhs)
		res = g.genArithIn(op, t, g.convertExpr(old, lhs, t), g.convertRight(op, val, rhs, t))
		res = g.convert(res, t.kind, lhs.Type)
	}
	was := g.newTemp()
	g.emit(Quad{Op: IRCopy, Dst: was, Src1: seen})
	g.emit(Quad{Op: IRAtomicCAS, Dst: seen, Src1: ptr, Src2: g.atomicBits(res, ct, size), TypeHint: kind})
	g.emit(Quad{Op: IRJumpT, Src1: g.binTemp(IREq, seen, was), Extra: done})
	g.emitJump(retry)
	g.emitLabel(done)
	if post {
		return old
	}
	return res
}
