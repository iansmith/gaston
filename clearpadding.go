package main

import "fmt"

// clearpadding.go — __builtin_clear_padding(p) clears the bits of *p that
// hold no value: the bytes between the members of a structure and after the
// last, the bits of a bit-field container that no named bit-field has, and in
// a union the bits that hold no value whichever member is in use (a bit-field
// member of a union counts as whole bytes, as in gcc). No scalar type has such
// bits on AArch64.

// A union that may have padding is described bit by bit while it is
// compiled, so its size is limited.
const maxPaddedUnion = 1 << 24

// bitRange is the bits [from, to) of an object.
type bitRange struct{ from, to int }

// ownPadding returns the bits of a structure that are in none of its members.
func ownPadding(sd *StructDef) []bitRange {
	var out []bitRange
	end := 0
	for i := range sd.Fields {
		f := &sd.Fields[i]
		from, to := f.mustOffset()*8, (f.mustOffset()+f.mustBytes())*8
		if f.IsBitField {
			from += f.BitOffset
			to = from + f.BitWidth
		}
		if from > end {
			out = append(out, bitRange{end, from})
		}
		end = max(end, to)
	}
	if sd.mustSize()*8 > end {
		out = append(out, bitRange{end, sd.mustSize() * 8})
	}
	return out
}

// hasPadding reports whether an object of type ct may have padding bits. Of a
// union it may say so when there are none.
func hasPadding(ct *CType, defs map[string]*StructDef) bool {
	if ct == nil || ct.IsFuncType {
		return false
	}
	switch ct.Kind {
	case TypeIntArray:
		return ct.Len != 0 && hasPadding(ct.Pointee, defs)
	case TypeStruct:
		sd := defs[ct.Tag]
		if sd == nil || sd.mustSize() == 0 {
			return false
		}
		if !sd.IsUnion {
			if len(ownPadding(sd)) > 0 {
				return true
			}
			for i := range sd.Fields {
				if f := &sd.Fields[i]; !f.IsBitField && !f.IsFlexArray && hasPadding(fieldCType(f), defs) {
					return true
				}
			}
			return false
		}
		for i := range sd.Fields {
			f := &sd.Fields[i]
			if f.IsBitField && (f.BitWidth+7)/8 == sd.mustSize() {
				return false
			}
			if !f.IsBitField && f.mustBytes() == sd.mustSize() && !hasPadding(fieldCType(f), defs) {
				return false
			}
		}
		return true
	}
	return false
}

// paddingMask sets mask, which has the size of ct, to the padding bits of an
// object of type ct.
func paddingMask(ct *CType, defs map[string]*StructDef, mask []byte) {
	clear(mask)
	if len(mask) == 0 || ct.IsFuncType {
		return
	}
	switch ct.Kind {
	case TypeIntArray:
		size := sizeofCT(ct.Pointee, defs)
		if size == 0 {
			return
		}
		paddingMask(ct.Pointee, defs, mask[:size])
		for off := size; off < len(mask); off += size {
			copy(mask[off:off+size], mask[:size])
		}
	case TypeStruct:
		sd := defs[ct.Tag]
		for i := range mask {
			mask[i] = 0xff
		}
		if !sd.IsUnion {
			for i := range sd.Fields {
				memberMask(&sd.Fields[i], defs, mask)
			}
			return
		}
		// What is padding in every member: past the end of a member is. A
		// bit-field that is itself a member counts with the whole of its
		// last byte, as gcc counts it.
		member := make([]byte, len(mask))
		for i := range sd.Fields {
			for j := range member {
				member[j] = 0xff
			}
			if f := &sd.Fields[i]; f.IsBitField {
				first := f.mustOffset() + f.BitOffset/8
				clear(member[first : first+(f.BitOffset%8+f.BitWidth+7)/8])
			} else {
				memberMask(f, defs, member)
			}
			for j := range mask {
				mask[j] &= member[j]
			}
		}
	}
}

// memberMask sets the part of mask, the padding bits of a structure, that
// the member f occupies.
func memberMask(f *StructField, defs map[string]*StructDef, mask []byte) {
	switch {
	case f.IsBitField:
		for bit := f.mustOffset()*8 + f.BitOffset; bit < f.mustOffset()*8+f.BitOffset+f.BitWidth; bit++ {
			mask[bit/8] &^= 1 << (bit % 8)
		}
	case !f.IsFlexArray:
		paddingMask(fieldCType(f), defs, mask[f.mustOffset():f.mustOffset()+f.mustBytes()])
	}
}

// flexMember returns the name of a flexible array member in an object of
// type ct, and whether there is one.
func flexMember(ct *CType, defs map[string]*StructDef) (string, bool) {
	for ct != nil && ct.Kind == TypeIntArray {
		ct = ct.Pointee
	}
	if ct == nil || ct.Kind != TypeStruct || ct.IsFuncType || defs[ct.Tag] == nil {
		return "", false
	}
	sd := defs[ct.Tag]
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.IsFlexArray {
			return f.Name, true
		}
		if f.IsBitField {
			continue
		}
		if name, ok := flexMember(fieldCType(f), defs); ok {
			return name, true
		}
	}
	return "", false
}

// largePaddedUnion reports whether an object of type ct has a union in it
// that may have padding and is too large to describe.
func largePaddedUnion(ct *CType, defs map[string]*StructDef) bool {
	for ct != nil && ct.Kind == TypeIntArray {
		ct = ct.Pointee
	}
	if ct == nil || ct.Kind != TypeStruct || ct.IsFuncType || defs[ct.Tag] == nil {
		return false
	}
	sd := defs[ct.Tag]
	if sd.IsUnion {
		return sd.mustSize() > maxPaddedUnion && hasPadding(ct, defs)
	}
	for i := range sd.Fields {
		if f := &sd.Fields[i]; !f.IsBitField && !f.IsFlexArray && largePaddedUnion(fieldCType(f), defs) {
			return true
		}
	}
	return false
}

// checkClearPadding checks a call of __builtin_clear_padding. The argument is
// a pointer to an object of complete type that may be written; the errors are
// gcc's.
func (st *symTable) checkClearPadding(n *Node, errs *[]string) (TypeKind, bool) {
	fail := func(format string, args ...any) (TypeKind, bool) {
		*errs = append(*errs, fmt.Sprintf(format, args...))
		n.Type = TypeInt
		return TypeInt, true
	}
	if len(n.Children) != 1 {
		return fail("'%s' expects 1 args, got %d", n.Name, len(n.Children))
	}
	checkExpr(n.Children[0], st, errs)
	arg := "argument 1 in call to function '" + n.Name + "'"
	ct := decay(typeOf(n.Children[0]))
	if ct == nil || !ct.IsFuncType && (!isPtrType(ct.Kind) || ct.Pointee == nil) {
		return fail("%s does not have pointer type", arg)
	}
	if to := ct.valuePointee(); !to.IsFuncType {
		object := to
		for object.Kind == TypeIntArray && object.SizeVar != "" {
			object = object.Pointee // a variable length array of these
		}
		if _, _, err := layoutOf(object, st.structDefs); err != nil || object.Kind == TypeVoid {
			return fail("%s points to incomplete type", arg)
		}
		if to.Const {
			return fail("%s has pointer to 'const' type", arg)
		}
		if to.Atomic {
			return fail("%s has pointer to '_Atomic' type", arg)
		}
		if name, ok := flexMember(object, st.structDefs); ok {
			return fail("flexible array member '%s' does not have well defined padding bits for '%s'", name, n.Name)
		}
		if largePaddedUnion(object, st.structDefs) {
			return fail("'%s': a union of more than %d bytes that may have padding bits is not supported", n.Name, maxPaddedUnion)
		}
	}
	n.Type = TypeVoid
	return TypeVoid, true
}

// genClearPadding generates a call of __builtin_clear_padding.
func (g *irGen) genClearPadding(n *Node) {
	ptr := g.genExprAs(n.Children[0], TypePtr)
	ct := decay(typeOf(n.Children[0])).valuePointee()
	if ct == nil || ct.IsFuncType {
		return
	}
	if ct.SizeVar == "" {
		g.clearPadding(ptr, 0, ct)
		return
	}
	// A variable length array: its size in bytes is in a variable, and so
	// the number of objects of known size in it.
	bytes := g.addrOf(ct.SizeVar)
	for ct.Kind == TypeIntArray && ct.SizeVar != "" {
		ct = ct.Pointee
	}
	if size := g.sizeof(ct); size > 0 && hasPadding(ct, g.prog.StructDefs) {
		g.eachObject(ptr, g.binTemp(IRAdd, ptr, bytes), size, func(p IRAddr) { g.clearPadding(p, 0, ct) })
	}
}

// eachObject generates body for each of the objects of size bytes from the
// address start up to the address end.
func (g *irGen) eachObject(start, end IRAddr, size int, body func(p IRAddr)) {
	p := g.newTemp()
	g.emit(Quad{Op: IRCopy, Dst: p, Src1: start})
	top, done := g.newLabel(), g.newLabel()
	g.emitLabel(top)
	g.emit(Quad{Op: IRJumpF, Src1: g.binTemp(IRULt, p, end), Extra: done})
	body(p)
	g.emit(Quad{Op: IRAdd, Dst: p, Src1: p, Src2: constAddr(size)})
	g.emitJump(top)
	g.emitLabel(done)
}

// clearPadding clears the padding bits of the object of type ct at base+off.
func (g *irGen) clearPadding(base IRAddr, off int, ct *CType) {
	defs := g.prog.StructDefs
	if !hasPadding(ct, defs) {
		return
	}
	if ct.Kind == TypeIntArray {
		// A few elements one after the other, more of them in a loop.
		elem := ct.Pointee
		size := g.sizeof(elem)
		if ct.Len <= 4 {
			for i := 0; i < ct.Len; i++ {
				g.clearPadding(base, off+i*size, elem)
			}
			return
		}
		start := g.addOffset(base, off)
		g.eachObject(start, g.addOffset(start, ct.Len*size), size, func(p IRAddr) { g.clearPadding(p, 0, elem) })
		return
	}
	sd := defs[ct.Tag]
	pc := &padClear{g: g, base: base, off: off}
	if sd.IsUnion {
		mask := make([]byte, sd.mustSize())
		paddingMask(ct, defs, mask)
		for i := 0; i < len(mask); i++ {
			run := i
			for run < len(mask) && mask[run] == 0xff {
				run++
			}
			if run > i {
				pc.clear(i*8, run*8)
				i = run - 1
				continue
			}
			for bit := 0; bit < 8; bit++ {
				if mask[i]>>bit&1 != 0 {
					pc.clear(i*8+bit, i*8+bit+1)
				}
			}
		}
		pc.flush()
		return
	}
	for _, r := range ownPadding(sd) {
		pc.clear(r.from, r.to)
	}
	pc.flush()
	for i := range sd.Fields {
		if f := &sd.Fields[i]; !f.IsBitField && !f.IsFlexArray {
			g.clearPadding(base, off+f.mustOffset(), fieldCType(f))
		}
	}
}

// padClear clears bits of the object at base+off. The bits of one byte are
// collected, to be cleared together.
type padClear struct {
	g    *irGen
	base IRAddr
	off  int
	at   int  // the byte that bits are collected for
	bits byte // and those bits
}

// clear clears the bits [from, to) of the object.
func (p *padClear) clear(from, to int) {
	for from < to {
		if from%8 == 0 && to-from >= 8 {
			p.flush()
			n := (to - from) / 8
			p.g.zeroBytes(p.base, p.off+from/8, n)
			from += n * 8
			continue
		}
		at := from / 8
		if at != p.at {
			p.flush()
		}
		lo, hi := from-at*8, min(to-at*8, 8)
		p.at = at
		p.bits |= byte(1<<hi - 1<<lo)
		from = at*8 + hi
	}
}

func (p *padClear) flush() {
	if p.bits == 0 {
		return
	}
	at := p.off + p.at
	old := p.g.loadMem(p.base, at, TypeUnsignedChar)
	p.g.storeMem(p.base, at, TypeUnsignedChar, p.g.binTemp(IRBitAnd, old, constAddr(int(^p.bits))))
	p.bits = 0
}

// zeroBytes clears n bytes at base+off: a long run in a loop over words.
func (g *irGen) zeroBytes(base IRAddr, off, n int) {
	if n >= 256 {
		start := g.addOffset(base, off)
		words := n / 8 * 8
		g.eachObject(start, g.addOffset(start, words), 8, func(p IRAddr) { g.storeMem(p, 0, TypeLong, constAddr(0)) })
		off, n = off+words, n-words
	}
	for _, kind := range []TypeKind{TypeLong, TypeInt, TypeShort, TypeUnsignedChar} {
		unit, _ := scalarSize(kind)
		for ; n >= unit; off, n = off+unit, n-unit {
			g.storeMem(base, off, kind, constAddr(0))
		}
	}
}
