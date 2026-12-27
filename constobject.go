package main

import "slices"

// GNU C: the value of a const object in the initializer of a static one.
//
//	const char a = 0x42;
//	double d = 1 + a;
//
// The value of an object is no constant expression (C11 6.6), but gcc reads
// it where it initializes an object with static storage, if the object is
// declared const and not volatile and has an initializer that gcc has folded
// itself. It reads a member or an element too, if the initializer gives that
// part a value: "v.a", "a[1]", "v.in.b[2]", also written "(&v)->a" and
// "*&v". What a pointer leads to is not read ("*p", "p->a", "*a" for an
// array), nor a part that the initializer leaves to be zero, nor a member of
// a union other than the one initialized.
//
// Only initPlan.fold asks for these values (symTable.constObjects): in an
// array bound, a case label, an enumerator or a static assertion the name of
// an object is no constant for gcc either.

// constObjectValue returns the value of the lvalue n, if gcc reads it in the
// initializer of a static object.
func (st *symTable) constObjectValue(n *Node) (constVal, bool) {
	if v, ok := st.stringElement(n); ok {
		return v, true
	}
	switch n.Kind {
	case KindVar, KindFieldAccess, KindIndexExpr, KindDeref:
	default:
		return constVal{}, false
	}
	if n.Type == TypeIntArray || n.Type == TypeVoid || n.Type == TypeStruct && !isComplex(n) {
		return constVal{}, false
	}
	plan, off, f, ok := st.constPart(n)
	if !ok {
		return constVal{}, false
	}
	return plan.valueAt(off, typeOf(n), f, st)
}

// stringElement returns the value of n if it is a character of a string
// literal, "abc"[1]: gcc reads it in the initializer of a static object, with
// the terminating zero, as it reads an element of a const array. It does not
// read "*"abc"", nor a wide string.
func (st *symTable) stringElement(n *Node) (constVal, bool) {
	if n.Kind != KindIndexExpr {
		return constVal{}, false
	}
	s := namedObject(n.Children[0])
	if !isByteStr(s) {
		return constVal{}, false
	}
	i, isConst := st.evalConst(n.Children[1])
	if !isConst || i.isFP || i.cplx || i.isAddr() || i.ival < 0 || i.ival > int64(len(s.Name)) {
		return constVal{}, false
	}
	c := byte(0)
	if i.ival < int64(len(s.Name)) {
		c = s.Name[i.ival]
	}
	return constVal{ival: canonConst(int64(c), n.Type)}, true
}

// constPart finds the object that the lvalue n is a part of, if the object is
// one whose value gcc reads: its folded initializer, the offset of the part
// and, for a bit-field, the member.
func (st *symTable) constPart(n *Node) (plan *initPlan, off int, f *StructField, ok bool) {
	switch n = namedObject(n); n.Kind {
	case KindVar:
		e := st.lookup(n.Name)
		if e == nil {
			return nil, 0, nil, false
		}
		if q := elemQuals(e.ct); q&qualConst == 0 || q&qualVolatile != 0 {
			return nil, 0, nil, false
		}
		plan = st.constPlan(e)
		return plan, 0, nil, plan != nil

	case KindCompoundLit:
		return n.Init, 0, nil, n.Constexpr && n.Init != nil

	case KindFieldAccess:
		base := n.Children[0]
		if n.Op == "->" {
			if base.Kind != KindAddrOf {
				return nil, 0, nil, false
			}
			base = base.Children[0] // (&v)->a is v.a
		}
		member := st.constField(n)
		if member == nil || complexPartOf(n) != nil {
			return nil, 0, nil, false
		}
		plan, off, f, ok = st.constPart(base)
		if !ok || f != nil {
			return nil, 0, nil, false
		}
		if member.IsBitField {
			f = member
		}
		at, err := member.constOffset()
		return plan, off + at, f, err == nil

	case KindIndexExpr:
		array := n.Children[0]
		at := typeOf(array)
		if at.Kind != TypeIntArray {
			return nil, 0, nil, false // through a pointer
		}
		i, isConst := st.evalConst(n.Children[1])
		if !isConst || i.isFP || i.cplx || i.isAddr() || i.ival < 0 {
			return nil, 0, nil, false
		}
		flexible := false
		if array.Kind == KindFieldAccess {
			member := st.constField(array)
			flexible = member != nil && member.IsFlexArray
		}
		if !flexible && i.ival >= int64(at.Len) {
			return nil, 0, nil, false
		}
		plan, off, f, ok = st.constPart(array)
		if !ok || f != nil {
			return nil, 0, nil, false
		}
		stride, ok := st.constStride(array)
		return plan, off + int(i.ival*stride), nil, ok
	}
	return nil, 0, nil, false
}

// constPlan returns the folded initializer of the object e, nil if it has
// none. A static object has it from its declaration. For an automatic one
// (gcc reads "const int k = 1;" of a block too) the initializer is folded
// here, on a copy, if it can be: the object itself is initialized by code.
func (st *symTable) constPlan(e *symEntry) *initPlan {
	if e.init == nil && e.autoInit == nil {
		st.planAhead(e) // while parsing
	}
	if e.init != nil || e.autoInit == nil {
		return e.init
	}
	decl := e.autoInit
	e.autoInit = nil // folded once; and no initializer reads its own object
	var plan *initPlan
	if decl.Init != nil {
		plan = &initPlan{Size: decl.Init.Size, Leaves: slices.Clone(decl.Init.Leaves)}
	} else {
		plan = &initPlan{Leaves: []initLeaf{{Type: decl.Type, Tag: decl.StructTag, Expr: decl.Children[0]}}}
	}
	var errs []string
	if plan.fold(decl.Name, st, &errs) && len(errs) == 0 {
		e.init = plan
	}
	return e.init
}

// bits returns the bits that l initializes, counted from the start of its
// object, for the first object if l is a run.
func (l *initLeaf) bits(st *symTable) (lo, hi int) {
	lo = l.Off * 8
	switch {
	case l.IsStr:
		return lo, lo + l.Len*8
	case l.Bits != nil:
		return lo + l.Bits.BitOffset, lo + l.Bits.BitOffset + l.Bits.BitWidth
	case l.Type == TypeStruct:
		size, _, err := layoutOf(structCType(l.Tag), st.structDefs)
		if err != nil {
			return lo, lo
		}
		return lo, lo + size*8
	}
	size, _ := scalarSize(l.Type)
	return lo, lo + size*8
}

// covering returns the last leaf of the plan that initializes any of the bits
// from lo to hi, and the offset of the object it initializes there (a run has
// several). Later leaves write over earlier ones.
func (plan *initPlan) covering(lo, hi int, st *symTable) (hit *initLeaf, at int) {
	for i := range plan.Leaves {
		l := &plan.Leaves[i]
		llo, lhi := l.bits(st)
		first, last := 0, 0
		if l.Count > 0 && l.Stride > 0 {
			first = min(max((lo-llo)/(l.Stride*8)-1, 0), l.Count-1)
			last = min(first+2, l.Count-1)
		}
		for k := first; k <= last; k++ {
			shift := k * l.Stride * 8
			if llo+shift < hi && lo < lhi+shift {
				hit, at = l, l.Off+k*l.Stride
			}
		}
	}
	return hit, at
}

// valueAt returns the value that the folded plan gives the scalar or
// bit-field (f) of type ct at off. The plan has to name that very part: what
// it leaves to be zero has no value here, as in gcc.
func (plan *initPlan) valueAt(off int, ct *CType, f *StructField, st *symTable) (constVal, bool) {
	none := constVal{}
	size, _, err := layoutOf(ct, st.structDefs)
	if err != nil {
		return none, false
	}
	lo, hi := off*8, (off+size)*8
	if f != nil {
		lo, hi = off*8+f.BitOffset, off*8+f.BitOffset+f.BitWidth
	}
	l, at := plan.covering(lo, hi, st)
	switch {
	case l == nil:
		return none, false
	case l.IsStr:
		// A character of the string that initializes a char array. gcc reads
		// the characters of the literal with its terminating zero, not the
		// zeros after them.
		if i := off - at; f == nil && size == 1 && i <= len(l.Expr.Name) && isByteStr(l.Expr) {
			return constVal{ival: canonConst(int64((l.Expr.Name + "\x00")[i]), ct.Kind)}, true
		}
		return none, false
	case l.Const == nil || at != off:
		return none, false
	}
	v := *l.Const
	if f != nil {
		if l.Bits == nil || l.Bits.BitOffset != f.BitOffset || l.Bits.BitWidth != f.BitWidth || v.isAddr() || v.isFP || v.cplx {
			return none, false
		}
		// The leaf has the value as it was written; the field keeps its bits.
		width := uint(f.BitWidth)
		bits := uint64(v.ival)
		if width < 64 {
			bits &= 1<<width - 1
			if !isUnsignedType(f.Type) && f.Type != TypeBool && bits>>(width-1) != 0 {
				bits |= ^uint64(0) << width
			}
		}
		return constVal{ival: int64(bits)}, true
	}
	if l.Bits != nil || l.Type != ct.Kind || l.Type == TypeStruct && (!v.cplx || l.Tag != ct.Tag) {
		return none, false // another member of a union
	}
	return v, true
}

// maxCopiedLeaves bounds what copying const structs may make of one
// initializer.
const maxCopiedLeaves = 1 << 20

// part returns the leaves of the plan that initialize the size bytes at off,
// with their offsets counted from off. The second result is false if a leaf
// is not folded or reaches over an end of the part.
func (plan *initPlan) part(off, size int, st *symTable) ([]initLeaf, bool) {
	var out []initLeaf
	lo, hi := off*8, (off+size)*8
	for _, l := range plan.Leaves {
		llo, lhi := l.bits(st)
		run := l
		run.Count, run.Stride = 0, 0
		n := 0
		for k := 0; k < max(l.Count, 1); k++ {
			shift := k * l.Stride * 8
			if lhi+shift <= lo || hi <= llo+shift {
				continue
			}
			if llo+shift < lo || hi < lhi+shift || !l.IsStr && l.Const == nil {
				return nil, false
			}
			if n == 0 {
				run.Off = l.Off + k*l.Stride - off
			}
			n++
		}
		switch {
		case n == 0:
			continue
		case n > 1:
			run.Count, run.Stride = n, l.Stride
		}
		out = append(out, run)
	}
	return out, true
}

// copyConstStructs replaces each leaf of the plan that copies a struct from a
// const object gcc reads ("struct s w = v;", "{v, v}", "[0 ... 2] = v") by
// the leaves of that object's initializer. The other struct leaves stay, for
// fold to refuse.
func (plan *initPlan) copyConstStructs(st *symTable) {
	if !slices.ContainsFunc(plan.Leaves, func(l initLeaf) bool { return l.Type == TypeStruct && l.Const == nil && !l.IsStr }) {
		return
	}
	var out []initLeaf
	for _, l := range plan.Leaves {
		out = append(out, l)
		if l.Type != TypeStruct || l.Const != nil || l.IsStr || isComplex(l.Expr) || l.Expr.StructTag != l.Tag {
			continue
		}
		src, off, f, ok := st.constPart(l.Expr)
		if !ok || f != nil {
			continue
		}
		size, _, err := layoutOf(structCType(l.Tag), st.structDefs)
		leaves, ok := src.part(off, size, st)
		if !ok || err != nil || len(out)+max(l.Count, 1)*len(leaves) > maxCopiedLeaves {
			continue
		}
		out = out[:len(out)-1]
		for k := 0; k < max(l.Count, 1); k++ {
			for _, c := range leaves {
				c.Off += l.Off + k*l.Stride
				c.seq = l.seq
				out = append(out, c)
			}
		}
	}
	plan.Leaves = out
}
