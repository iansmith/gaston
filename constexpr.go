package main

// constVal is the value of a constant expression: an integer, a floating
// value, or an address constant (a symbol or literal plus ival bytes).
type constVal struct {
	isFP bool
	fval float64
	ival int64  // integer value, or addend of an address
	sym  string // object or function, as named in the source after scoping
	lit  *Node  // KindStrLit or KindCompoundLit whose address is taken
}

func (v constVal) isAddr() bool { return v.sym != "" || v.lit != nil }

func (v constVal) sameObject(w constVal) bool { return v.sym == w.sym && v.lit == w.lit }

func intConst(i int64) (constVal, bool) { return constVal{ival: i}, true }

func boolConst(b bool) (constVal, bool) {
	if b {
		return constVal{ival: 1}, true
	}
	return constVal{}, true
}

// isTrue reports the truth value; the address of an object is never null.
func (v constVal) isTrue() bool {
	if v.isFP {
		return v.fval != 0
	}
	return v.isAddr() || v.ival != 0
}

// convert converts v to type t as if by assignment. An address converts only
// to types that can hold it.
func (v constVal) convert(t TypeKind) (constVal, bool) {
	if isFPType(t) {
		if v.isAddr() {
			return v, false
		}
		f := v.fval
		if !v.isFP {
			f = float64(v.ival)
		}
		if t == TypeFloat {
			f = float64(float32(f))
		}
		return constVal{isFP: true, fval: f}, true
	}
	if v.isFP {
		if t == TypeUnsignedLong && v.fval >= 1<<63 {
			v = constVal{ival: int64(uint64(v.fval))}
		} else {
			v = constVal{ival: int64(v.fval)}
		}
	}
	if v.isAddr() {
		size, _ := fieldSizeAlign(t, "", nil)
		return v, size == 8 && t != TypeStruct
	}
	switch t {
	case TypeChar:
		v.ival = int64(int8(v.ival))
	case TypeUnsignedChar:
		v.ival = int64(uint8(v.ival))
	case TypeShort:
		v.ival = int64(int16(v.ival))
	case TypeUnsignedShort:
		v.ival = int64(uint16(v.ival))
	case TypeInt:
		v.ival = int64(int32(v.ival))
	case TypeUnsignedInt:
		v.ival = int64(uint32(v.ival))
	}
	return v, t != TypeStruct && t != TypeVoid
}

// evalConst evaluates a type-checked expression as an initializer for an
// object with static storage duration (C11 6.6p7-9). The second result is
// false if the expression is not constant.
func (st *symTable) evalConst(n *Node) (constVal, bool) {
	switch n.Kind {
	case KindNum, KindCharLit:
		return intConst(int64(n.Val))
	case KindFNum:
		return constVal{isFP: true, fval: n.FVal}, true
	case KindStrLit:
		return constVal{lit: n}, true

	case KindCompoundLit:
		if n.Type == TypeIntArray {
			return st.constAddr(n)
		}
		if n.Type != TypeStruct && n.Init != nil && len(n.Init.Leaves) == 1 {
			v, ok := st.evalConst(n.Init.Leaves[0].Expr)
			if ok {
				return v.convert(n.Type)
			}
		}

	case KindVar:
		if n.Type == TypeIntArray {
			return st.constAddr(n)
		}
		if st.lookup(n.Name) == nil && st.funcs[n.Name] != nil {
			return constVal{sym: n.Name}, true
		}

	case KindFieldAccess:
		if n.Type == TypeIntArray {
			return st.constAddr(n)
		}
		if f := st.constField(n); f != nil && f.IsFlexArray {
			return st.constAddr(n)
		}

	case KindAddrOf:
		return st.constAddr(n.Children[0])

	case KindDeref:
		if n.Type == TypeFuncPtr {
			return st.evalConst(n.Children[0])
		}

	case KindCast:
		if v, ok := st.evalConst(n.Children[0]); ok {
			return v.convert(n.Type)
		}

	case KindUnary:
		v, ok := st.evalConst(n.Children[0])
		if !ok {
			return v, false
		}
		if n.Op == "!" {
			return boolConst(!v.isTrue())
		}
		if v.isAddr() {
			return v, false
		}
		switch n.Op {
		case "+":
			return v, true
		case "-":
			v.fval, v.ival = -v.fval, -v.ival
			return v, true
		case "~":
			v.ival = ^v.ival
			return v, !v.isFP
		}

	case KindTernary:
		if c, ok := st.evalConst(n.Children[0]); ok {
			if c.isTrue() {
				return st.evalConst(n.Children[1])
			}
			return st.evalConst(n.Children[2])
		}

	case KindLogAnd, KindLogOr:
		l, ok := st.evalConst(n.Children[0])
		if !ok {
			return l, false
		}
		if l.isTrue() == (n.Kind == KindLogOr) {
			return boolConst(l.isTrue())
		}
		r, ok := st.evalConst(n.Children[1])
		if !ok {
			return r, false
		}
		return boolConst(r.isTrue())

	case KindBinOp:
		l, lok := st.evalConst(n.Children[0])
		r, rok := st.evalConst(n.Children[1])
		if lok && rok {
			return st.constBinOp(n, l, r)
		}
	}
	return constVal{}, false
}

// constStride returns the scale of integer arithmetic on the pointer or array
// n, or 0 if n is neither.
func (st *symTable) constStride(n *Node) int64 {
	switch {
	case n.Type == TypeIntArray:
		elem, tag := n.ElemType, n.StructTag
		if tag == "" && n.ElemPointee != nil {
			tag = n.ElemPointee.Tag
		}
		stride, _ := initElemLayout(elem, tag, st.structDefs)
		return int64(stride)
	case n.Type == TypeCharPtr:
		return 1
	case isPtrType(n.Type):
		if n.Pointee != nil && n.Pointee.Kind == TypeStruct {
			if sd, ok := st.structDefs[n.Pointee.Tag]; ok {
				return int64(sd.SizeBytes(st.structDefs))
			}
		}
		return int64(elemSize(n.Pointee))
	}
	return 0
}

func (st *symTable) constBinOp(n *Node, l, r constVal) (constVal, bool) {
	none := constVal{}
	if l.isFP || r.isFP {
		l, lok := l.convert(TypeDouble)
		r, rok := r.convert(TypeDouble)
		if !lok || !rok {
			return none, false
		}
		a, b := l.fval, r.fval
		switch n.Op {
		case "+":
			return constVal{isFP: true, fval: a + b}, true
		case "-":
			return constVal{isFP: true, fval: a - b}, true
		case "*":
			return constVal{isFP: true, fval: a * b}, true
		case "/":
			return constVal{isFP: true, fval: a / b}, true
		case "<":
			return boolConst(a < b)
		case "<=":
			return boolConst(a <= b)
		case ">":
			return boolConst(a > b)
		case ">=":
			return boolConst(a >= b)
		case "==":
			return boolConst(a == b)
		case "!=":
			return boolConst(a != b)
		}
		return none, false
	}

	ls, rs := st.constStride(n.Children[0]), st.constStride(n.Children[1])
	switch {
	case n.Op == "+" && ls != 0 && rs == 0 && !r.isAddr():
		l.ival += r.ival * ls
		return l, true
	case n.Op == "+" && rs != 0 && ls == 0 && !l.isAddr():
		r.ival += l.ival * rs
		return r, true
	case n.Op == "-" && ls != 0 && rs == 0 && !r.isAddr():
		l.ival -= r.ival * ls
		return l, true
	case n.Op == "-" && ls != 0 && rs != 0:
		return constVal{ival: (l.ival - r.ival) / ls}, l.sameObject(r)
	}
	if l.isAddr() || r.isAddr() {
		// Addresses held in integers.
		switch {
		case n.Op == "+" && !r.isAddr():
			l.ival += r.ival
			return l, true
		case n.Op == "+" && !l.isAddr():
			r.ival += l.ival
			return r, true
		case n.Op == "-" && !r.isAddr():
			l.ival -= r.ival
			return l, true
		case l.sym != "" && r.sym != "" && l.sym != r.sym && (n.Op == "==" || n.Op == "!="):
			return boolConst(n.Op == "!=") // distinct objects
		case l.isAddr() != r.isAddr() && l.ival == 0 && r.ival == 0 && (n.Op == "==" || n.Op == "!="):
			return boolConst(n.Op == "!=") // an object and a null pointer
		case !l.sameObject(r):
			return none, false
		}
	}

	a, b := l.ival, r.ival
	unsigned := false
	for _, c := range n.Children {
		unsigned = unsigned || c.Type == TypeUnsignedLong || isPtrType(c.Type)
	}
	var v int64
	switch n.Op {
	case "+":
		v = a + b
	case "-":
		v = a - b
	case "*":
		v = a * b
	case "/", "%":
		if b == 0 {
			return none, false
		}
		switch {
		case unsigned && n.Op == "/":
			v = int64(uint64(a) / uint64(b))
		case unsigned:
			v = int64(uint64(a) % uint64(b))
		case n.Op == "/":
			v = a / b
		default:
			v = a % b
		}
	case "<<", ">>":
		if b < 0 || b > 63 {
			return none, false
		}
		switch {
		case n.Op == "<<":
			v = a << uint(b)
		case n.Children[0].Type == TypeUnsignedLong:
			v = int64(uint64(a) >> uint(b))
		default:
			v = a >> uint(b)
		}
	case "&":
		v = a & b
	case "|":
		v = a | b
	case "^":
		v = a ^ b
	case "==":
		return boolConst(a == b)
	case "!=":
		return boolConst(a != b)
	case "<", "<=", ">", ">=":
		less, greater := a < b, a > b
		if unsigned {
			less, greater = uint64(a) < uint64(b), uint64(a) > uint64(b)
		}
		switch n.Op {
		case "<":
			return boolConst(less)
		case "<=":
			return boolConst(!greater)
		case ">":
			return boolConst(greater)
		}
		return boolConst(!less)
	default:
		return none, false
	}
	if n.Type == TypeUnsignedInt {
		v = int64(uint32(v))
	}
	return constVal{ival: v}, true
}

// constAddr returns the address of the lvalue n.
func (st *symTable) constAddr(n *Node) (constVal, bool) {
	none := constVal{}
	index := func(base constVal, idx *Node, stride int64) (constVal, bool) {
		i, ok := st.evalConst(idx)
		if !ok || i.isFP || i.isAddr() {
			return none, false
		}
		base.ival += i.ival * stride
		return base, true
	}
	switch n.Kind {
	case KindVar:
		e := st.lookup(n.Name)
		if e == nil {
			return constVal{sym: n.Name}, st.funcs[n.Name] != nil
		}
		return constVal{sym: n.Name}, e.isGlobal && !e.isConst

	case KindArrayVar, KindArray2D:
		e := st.lookup(n.Name)
		if e == nil || !e.isGlobal || e.typ != TypeIntArray {
			return none, false
		}
		stride, _ := initElemLayout(e.elemType, e.structTag, st.structDefs)
		base, inner := constVal{sym: n.Name}, int64(stride)
		if e.innerDim > 0 {
			inner *= int64(e.innerDim)
		}
		base, ok := index(base, n.Children[0], inner)
		if ok && n.Kind == KindArray2D {
			base, ok = index(base, n.Children[1], int64(stride))
		}
		return base, ok

	case KindIndexExpr:
		base, ok := st.evalConst(n.Children[0])
		if !ok || base.isFP {
			return none, false
		}
		stride := st.constStride(n.Children[0])
		return index(base, n.Children[1], stride)

	case KindDeref:
		v, ok := st.evalConst(n.Children[0])
		return v, ok && !v.isFP

	case KindFieldAccess:
		f := st.constField(n)
		if f == nil {
			return none, false
		}
		var base constVal
		var ok bool
		if n.Op == "->" {
			base, ok = st.evalConst(n.Children[0])
		} else {
			base, ok = st.constAddr(n.Children[0])
		}
		base.ival += int64(f.ByteOffset)
		return base, ok && !base.isFP

	case KindStrLit:
		return constVal{lit: n}, true

	case KindCompoundLit:
		// At file scope a compound literal has static storage duration.
		if n.Init == nil {
			return none, false
		}
		var errs []string
		if !n.Init.fold("", st, &errs) {
			return none, false
		}
		return constVal{lit: n}, true
	}
	return none, false
}

// constField returns the field selected by a KindFieldAccess node.
func (st *symTable) constField(n *Node) *StructField {
	base := n.Children[0]
	tag := base.StructTag
	if tag == "" && base.Pointee != nil {
		tag = base.Pointee.Tag
	}
	sd := st.structDefs[tag]
	if sd == nil {
		return nil
	}
	return sd.FindFieldDeep(n.Name, st.structDefs)
}
