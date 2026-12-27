package main

// __builtin_object_size, as gcc answers it without optimization: only for a
// pointer that is written as the address of a declared object or of a string
// literal, or of a part of one, possibly plus a constant. gcc answers when the
// translation unit is complete: the call is not a constant expression, and a
// later declaration that completes the type of the object, or initializes its
// flexible array member, counts.

// objRef is a place in a declared object: an lvalue, or where a pointer points.
//
// gcc sees an address in an object in two ways. Members and elements that
// are named from the object down (gs.b[2]) give a part of it, the innermost
// member or array around the place, whose size kinds 1 and 3 report. What is
// reached through a pointer that is not just the address of the lvalue (an
// array that has become a pointer, a pointer of another type, pointer
// arithmetic) is a number of bytes from that place, and has a part only if
// the number is zero.
type objRef struct {
	global string // the object, if it has static storage and file scope
	size   int    // of the whole object, if it has not
	off    int    // of the named place in it, in bytes
	ct     *CType // the type of the lvalue

	// The innermost part that is named around the place, and the offset of
	// the place in it. rest: the part is all of the object from where it
	// starts (the object itself, an array of unknown bound): sub is not set.
	sub, subOff int
	rest        bool

	delta int  // bytes from the named place, by way of pointers
	raw   bool // an lvalue: it is at delta, and so are its members and elements
	// An lvalue: it is what a pointer of an unrelated type points to. gcc has
	// no answer for an element of such an array.
	cast bool
	// A pointer: the lvalue is an array and this is its value, the address
	// of its first element.
	elem bool
}

// objSizeCall is a call of __builtin_object_size that waits for its value.
type objSizeCall struct {
	call  *Node
	ref   objRef
	known bool // ref is where the pointer points
	kind  int  // the second argument, 0 to 3
}

// deferObjectSize notes the checked call n of __builtin_object_size, with kind
// as its second argument, to be answered by answerObjectSizes.
func (st *symTable) deferObjectSize(n *Node, kind int) {
	r, ok := st.objPointer(n.Children[0])
	st.objSizes = append(st.objSizes, objSizeCall{call: n, ref: r, known: ok, kind: kind})
}

// answerObjectSizes replaces the calls of __builtin_object_size by their
// values, once all the declarations of the translation unit are known.
func (st *symTable) answerObjectSizes() {
	for _, c := range st.objSizes {
		*c.call = Node{Kind: KindNum, Val: st.objectSize(c), Type: TypeUnsignedLong, Pos: c.call.Pos} // size_t
	}
	st.objSizes = nil
}

// objBytes returns the size of the object of e, which its initializer makes
// larger than its type if the type ends with a flexible array member.
func (st *symTable) objBytes(e *symEntry) (int, bool) {
	if e == nil || e.ct == nil || sizeVarOf(e.ct, st.structDefs) != "" {
		return 0, false
	}
	size, _, err := layoutOf(e.ct, st.structDefs)
	return max(size, e.initSize), err == nil
}

// objectSize returns the value of the call c.
func (st *symTable) objectSize(c objSizeCall) int {
	unknown := -1 // the maximum, for kinds 0 and 1
	if c.kind >= 2 {
		unknown = 0 // the minimum
	}
	r := c.ref
	if !c.known || r.delta < 0 {
		return unknown
	}
	size := r.size
	if r.global != "" {
		var ok bool
		if size, ok = st.objBytes(st.globals[r.global]); !ok {
			return unknown
		}
	}
	off := r.off + r.delta
	if c.kind == 1 || c.kind == 3 {
		if r.delta != 0 {
			return unknown
		}
		if r.rest {
			r.sub = size - (r.off - r.subOff)
		}
		size, off = r.sub, r.subOff
	}
	if off < 0 || off > size {
		return 0
	}
	return size - off
}

// objPointer finds where the pointer or array expression n points.
func (st *symTable) objPointer(n *Node) (r objRef, ok bool) {
	ct := typeOf(n)
	switch {
	case n.Kind == KindAddrOf:
		return st.objLvalue(n.Children[0])
	case n.Kind == KindCommaExpr:
		return st.objPointer(n.Children[1])
	case n.Kind == KindCast:
		from := n.Children[0]
		if _, isInt := intBitsOK(typeOf(from)); isInt && from.Kind == KindCast {
			from = from.Children[0] // (char *)(long)p
		}
		if k := decay(typeOf(from)).Kind; !isPtrType(k) || !isPtrType(ct.Kind) {
			return r, false
		}
		return st.objPointer(from)
	case n.Kind == KindBinOp && (n.Op == "+" || n.Op == "-") && isPtrType(ct.Kind):
		p, count := n.Children[0], n.Children[1]
		if !isPtrType(decay(typeOf(p)).Kind) {
			if n.Op == "-" {
				return r, false
			}
			p, count = count, p
		}
		c, isConst := st.constIndex(count)
		if r, ok = st.objPointer(p); !ok || !isConst {
			return r, false
		}
		stride := 1 // GNU C: of void and of functions
		if to := decay(typeOf(p)).Pointee; to != nil && to.Kind != TypeVoid && !to.IsFuncType {
			var err error
			if stride, _, err = layoutOf(to, st.structDefs); err != nil || stride == 0 {
				return r, false
			}
		}
		if n.Op == "-" {
			c = -c
		}
		r.delta += c * stride
		return r, true
	case ct.Kind == TypeIntArray || n.Kind == KindStrLit:
		r, ok = st.objLvalue(n)
		r.elem = true
		return r, ok
	}
	return r, false
}

// intBitsOK reports whether ct is an integer type wide enough for a pointer.
func intBitsOK(ct *CType) (int, bool) {
	size, scalar := scalarSize(ct.Kind)
	return size, scalar && size == 8 && isIntegerType(ct.Kind) && ct.Kind != TypeBool
}

// constIndex evaluates an integer constant index or offset.
func (st *symTable) constIndex(n *Node) (int, bool) {
	v, ok := st.evalConst(n)
	if !ok || v.isAddr() || v.isFP || v.cplx {
		return 0, false
	}
	return int(v.ival), true
}

// objLvalue finds the place that the lvalue n designates.
func (st *symTable) objLvalue(n *Node) (r objRef, ok bool) {
	switch n.Kind {
	case KindVar:
		e := st.lookup(n.Name)
		if e == nil || e.isConst || st.designatesFunction(n) || sizeVarOf(typeOf(n), st.structDefs) != "" {
			return r, false // a function, an array of variable length
		}
		r = objRef{ct: typeOf(n), rest: true}
		if st.locals[n.Name] != e {
			r.global = n.Name // its size is that of its last declaration
			return r, true
		}
		if e.isGlobal { // static in a block: declared before it is used
			r.size, ok = st.objBytes(e)
			return r, ok
		}
		size, _, err := layoutOf(r.ct, st.structDefs)
		r.size = size
		return r, err == nil

	case KindStrLit:
		ct := strLitType(n.Name, strElem(n))
		return objRef{size: sizeofCT(ct, st.structDefs), ct: ct, rest: true}, true

	case KindDeref:
		p, ok := st.objPointer(n.Children[0])
		if !ok {
			return r, false
		}
		return st.objTarget(p, typeOf(n)), true

	case KindIndexExpr:
		i, isConst := st.constIndex(n.Children[1])
		p, ok := st.objPointer(n.Children[0])
		// The array that is indexed, if it is one and not a pointer.
		array := typeOf(n.Children[0]).Kind == TypeIntArray || n.Children[0].Kind == KindStrLit
		if !ok || !isConst || array && p.cast {
			return r, false
		}
		elem := typeOf(n)
		size, _, err := layoutOf(elem, st.structDefs)
		if err != nil {
			return r, false
		}
		switch {
		case array && p.raw:
			r = p
			r.delta, r.ct, r.elem = p.delta+i*size, elem, false
		case array:
			// An element of a named array: the array is the part around it.
			if r, ok = st.inArray(p); !ok {
				return r, false
			}
			r.off, r.subOff, r.ct, r.elem = p.off+i*size, i*size, elem, false
		default:
			p.delta += i * size // *(p + i)
			r = st.objTarget(p, elem)
		}
		return r, true

	case KindFieldAccess:
		base := n.Children[0]
		if n.Op == "->" {
			p, ok := st.objPointer(base)
			if !ok || decay(typeOf(base)).Pointee == nil {
				return r, false
			}
			r = st.objTarget(p, decay(typeOf(base)).Pointee)
		} else if r, ok = st.objLvalue(base); !ok {
			return r, false
		}
		sd := st.structDefs[ctypeStructTag(r.ct)]
		if sd == nil {
			return r, false
		}
		f := sd.FindFieldDeep(n.Name, st.structDefs)
		if f == nil || f.IsBitField {
			return r, false
		}
		off, err := f.constOffset()
		if err != nil {
			return r, false
		}
		r.ct, r.cast = typeOf(n), false
		if r.raw {
			r.delta += off
			return r, true
		}
		r.off += off
		if r.sub, _, err = layoutOf(r.ct, st.structDefs); err != nil && !f.IsFlexArray {
			return r, false
		}
		// A flexible array member has what the object has after it.
		r.subOff, r.rest = 0, f.IsFlexArray
		return r, true
	}
	return r, false
}

// objTarget is the lvalue *p of type ct for the pointer p.
func (st *symTable) objTarget(p objRef, ct *CType) objRef {
	at := p.ct // what the pointer is known to point to
	if !p.raw && p.delta == 0 && compatible(unqualified(at), unqualified(ct)) {
		// The lvalue whose address p is. If p is the value of an array, ct
		// is the type of the array, from a cast.
		p.ct, p.elem = ct, false
		return p
	}
	if p.elem && at.Kind == TypeIntArray {
		at = at.Pointee
	}
	p.cast = !compatible(unqualified(at), unqualified(ct))
	p.raw, p.ct, p.elem = true, ct, false
	return p
}

// inArray makes the array at p the part around the place p, for an element
// of it. An array without a bound is an object, or a flexible array member. ok
// is false for an array whose size only the running program knows.
func (st *symTable) inArray(p objRef) (_ objRef, ok bool) {
	var err error
	if p.rest = p.rest && p.ct.Len <= 0; !p.rest {
		p.sub, _, err = layoutOf(p.ct, st.structDefs)
	}
	p.subOff = 0
	return p, !isVLA(p.ct) && !isRunTime(err)
}
