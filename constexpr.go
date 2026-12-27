package main

import (
	"math/big"
	"slices"
	"strings"
)

// constVal is the value of a constant expression: an integer, a floating
// value, or an address constant (a symbol, literal or label plus ival bytes).
type constVal struct {
	isFP    bool
	fval    quad
	rounded bool // fval is not all of a long double: see roundsLongDouble
	// A complex value has cplx set. With floating parts it has isFP too, its
	// real part in fval and its imaginary part in imag; with integer parts the
	// real part is in ival and the imaginary part in iimag.
	cplx  bool
	imag  quad
	iimag int64

	ival int64 // integer value, or addend of an address
	// The upper halves of ival and iimag where the type has 128 bits: see
	// const128.go.
	hi, ihi int64

	sym  string // object or function, as named in the source after scoping
	lit  *Node  // KindStrLit or KindCompoundLit whose address is taken
	code string // label in the current function
	// A label in the current function whose address is subtracted from that
	// of code: the value is the distance between two labels (plus ival),
	// which the object writer knows. See labelTerms.
	minus string
	// weak is set for the address of a symbol that is declared weak and not
	// defined so far: the address is a constant, which the linker makes null
	// if nothing defines the symbol, so whether it is null is not known.
	weak bool
}

func (v constVal) isAddr() bool { return v.sym != "" || v.lit != nil || v.code != "" }

func (v constVal) sameObject(w constVal) bool {
	return v.sym == w.sym && sameLiteral(v.lit, w.lit) && v.code == w.code && v.minus == w.minus
}

// sameLiteral reports whether a and b are one literal, or two string literals
// of the same characters: gcc takes those for one object ("&"ab"[1] - "ab""
// is 1), and constSymbol makes one object of them.
func sameLiteral(a, b *Node) bool {
	return a == b || isStrLit(a) && isStrLit(b) && a.Name == b.Name && strElem(a) == strElem(b)
}

func isStrLit(n *Node) bool { return n != nil && n.Kind == KindStrLit }

// apartFromString reports whether l and r are addresses at the same offset in
// two objects of which one is a string literal and the other another string
// literal or a declared object or function. gcc takes such addresses for
// different ones; at different offsets it does not know (the linker may put
// one string into the tail of another), nor where one string, with its
// terminating zero, begins the other ("abc" and "abc\0").
func apartFromString(l, r constVal) bool {
	named := func(v constVal) bool { return isStrLit(v.lit) || v.lit == nil && v.sym != "" && !v.weak }
	if !isStrLit(l.lit) && !isStrLit(r.lit) || !named(l) || !named(r) || l.code != "" || r.code != "" || l.ival != r.ival {
		return false
	}
	if isStrLit(l.lit) && isStrLit(r.lit) {
		a, b := l.lit.Name+"\x00", r.lit.Name+"\x00"
		return !strings.HasPrefix(a, b) && !strings.HasPrefix(b, a)
	}
	return true
}

// isLabel reports whether v is the address of a label (plus ival).
func (v constVal) isLabel() bool { return v.code != "" && v.minus == "" }

// labelTerms returns l + r, or l - r if neg, where the address of a label is
// in both. As in gcc, the result is a constant if it is the address of one
// label, the distance between two, or free of them: the labels of a function
// stay at their distances wherever its code is loaded.
func labelTerms(l, r constVal, neg bool) (constVal, bool) {
	out := constVal{ival: l.ival + r.ival}
	plus, minus := []string{l.code, r.code}, []string{l.minus, r.minus}
	if neg {
		out.ival = l.ival - r.ival
		plus[1], minus[1] = r.minus, r.code
	}
	for i, p := range plus {
		if j := slices.Index(minus, p); p != "" && j >= 0 {
			plus[i], minus[j] = "", "" // &&a - &&a
		}
	}
	plus = slices.DeleteFunc(plus, func(s string) bool { return s == "" })
	minus = slices.DeleteFunc(minus, func(s string) bool { return s == "" })
	switch {
	case len(plus) > 1 || len(minus) > len(plus):
		return constVal{}, false
	case len(plus) == 1:
		out.code = plus[0]
		if len(minus) == 1 {
			out.minus = minus[0]
		}
	}
	return out, true
}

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
		return !v.fval.isZero() || !v.imag.isZero()
	}
	return v.isAddr() || v.ival != 0 || v.iimag != 0 || v.hi != 0 || v.ihi != 0
}

// maybeNull reports whether the address of the object or function name may be
// null: the symbol is weak, and no declaration so far defines it.
func (st *symTable) maybeNull(name string) bool {
	if a := st.symAttrs[name]; a == nil || !a.Weak {
		return false
	}
	if e := st.lookup(name); e != nil {
		return e.isExtern
	}
	f := st.funcs[name]
	return f != nil && f.IsExtern
}

// convert converts v from type from to type to as if by assignment, by the same
// rules as irGen.convert. An address converts only to types that can hold it.
func (v constVal) convert(from, to TypeKind) (constVal, bool) {
	switch {
	case to == TypeStruct || to == TypeVoid:
		return v, v.cplx && to == TypeStruct // a complex value has the type it is converted to
	case v.minus != "":
		// Stored by the object writer in an integer of any size. The value
		// is not known here: once narrowed it cannot be widened again.
		fromSize, _ := scalarSize(from)
		toSize, _ := scalarSize(to)
		return v, isIntegerType(to) && to != TypeBool && toSize <= min(fromSize, 8)
	case to == TypeBool:
		if v.weak {
			return v, false
		}
		return boolConst(v.isTrue())
	case v.isAddr():
		return v, !isFPType(to) && intBits(to) == 64
	case isFPType(to):
		if !v.isFP && is128(from) {
			v = constVal{isFP: true, fval: int128ToFPConst(v.ival, v.hi, from, to)}
		} else if !v.isFP {
			v = constVal{isFP: true, fval: intToFPConst(v.ival, from, to)}
		} else {
			v.fval = roundFP(v.fval, to)
		}
		v.rounded = v.rounded && to == TypeLongDouble
		return v, true
	case v.isFP && is128(to):
		lo, hi := fpToInt128Const(v.fval, to)
		return constVal{ival: lo, hi: hi}, true
	case v.isFP:
		return constVal{ival: fpToIntConst(v.fval, to)}, true
	case is128(to):
		if !is128(from) {
			v.hi = extend128(v.ival, from)
		}
		return v, true
	}
	v.hi = 0
	v.ival = canonConst(v.ival, to)
	return v, true
}

// evalConst evaluates a type-checked expression as an initializer for an
// object with static storage duration (C11 6.6p7-9). The second result is
// false if the expression is not constant.
func (st *symTable) evalConst(n *Node) (constVal, bool) {
	if st.constObjects {
		if v, ok := st.constObjectValue(n); ok {
			return v, true
		}
	}
	if v, ok := st.constexprValue(n); ok {
		return v, true
	}
	if v, ok, done := st.evalComplexConst(n); done {
		return v, ok
	}
	switch n.Kind {
	case KindNum, KindCharLit:
		return intConst(int64(n.Val))
	case KindFNum:
		return constVal{isFP: true, fval: n.FVal, rounded: n.Rounded}, true
	case KindStrLit:
		return constVal{lit: n}, !st.noAddrs

	case KindLabelAddr:
		return constVal{code: n.Name}, !st.noAddrs && st.currentFunc != nil

	case KindCompoundLit:
		if n.Type == TypeIntArray {
			return st.constAddr(n)
		}

	case KindVar:
		if n.Type == TypeIntArray {
			return st.constAddr(n)
		}
		if st.lookup(n.Name) == nil && st.funcs[n.Name] != nil && !st.isNested(n.Name) {
			return constVal{sym: n.Name, weak: st.maybeNull(n.Name)}, !st.noAddrs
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

	case KindIndexExpr:
		if n.Type == TypeIntArray {
			return st.constAddr(n)
		}

	case KindDeref:
		if n.Type == TypeFuncPtr {
			return st.evalConst(n.Children[0])
		}
		if n.Type == TypeIntArray {
			return st.constAddr(n)
		}

	case KindCast:
		if v, ok := st.evalConst(n.Children[0]); ok {
			return v.convert(n.Children[0].Type, n.Type)
		}

	case KindUnary:
		v, ok := st.evalConst(n.Children[0])
		if !ok {
			return v, false
		}
		if n.Op == "!" {
			if v.weak {
				return v, false
			}
			return boolConst(!v.isTrue())
		}
		if v.isAddr() && n.Op == "+" {
			return v.convert(n.Children[0].Type, n.Type) // an address held in an integer
		}
		if v.isAddr() && (v.minus == "" || n.Op == "~") {
			return v, false
		}
		if v, ok = v.convert(n.Children[0].Type, n.Type); !ok {
			return v, false
		}
		if is128(n.Type) && !v.isFP {
			return foldUnary128(n.Op, n.Type, v)
		}
		switch n.Op {
		case "+":
			return v, true
		case "-":
			v.fval, v.ival = v.fval.neg(), canonConst(-v.ival, n.Type)
			v.code, v.minus = v.minus, v.code
			return v, true
		case "~":
			v.ival = canonConst(^v.ival, n.Type)
			return v, !v.isFP
		}

	case KindTernary:
		if c, ok := st.evalConst(n.Children[0]); ok && !c.weak {
			arm := n.Children[2]
			if c.isTrue() {
				arm = n.Children[1]
				if arm.Kind == KindCondValue {
					return c.convert(arm.Type, n.Type)
				}
			}
			if v, ok := st.evalConst(arm); ok {
				return v.convert(arm.Type, n.Type)
			}
		}

	case KindLogAnd, KindLogOr:
		l, ok := st.evalConst(n.Children[0])
		if !ok {
			return l, false
		}
		if !l.weak && l.isTrue() == (n.Kind == KindLogOr) {
			return boolConst(l.isTrue())
		}
		r, ok := st.evalConst(n.Children[1])
		if !ok || r.weak {
			return r, false
		}
		// What a weak address on the left is does not matter in "x || 1" and
		// "x && 0", which gcc folds too.
		v, _ := boolConst(r.isTrue())
		return v, !l.weak || r.isTrue() == (n.Kind == KindLogOr)

	case KindCall:
		if b, ok := classifyBuiltins()[n.Name]; ok {
			return st.evalClassify(b, n)
		}
		if v, ok := st.evalBuiltin(n); ok {
			return v, true
		}
		if v, ok := st.evalStringBuiltin(n); ok {
			return v, true
		}
		if v, ok := st.evalMathBuiltin(n); ok {
			return v, true
		}
		if _, ok := quietCompares[n.Name]; ok && len(n.Children) == 2 {
			x, xok := st.evalConst(n.Children[0])
			y, yok := st.evalConst(n.Children[1])
			if xok && yok {
				t := quietCompareType(n)
				x, xok = x.convert(n.Children[0].Type, t)
				y, yok = y.convert(n.Children[1].Type, t)
			}
			if xok && yok {
				return boolConst(quietCompare(n.Name, x.fval, y.fval))
			}
		}

	case KindBinOp:
		l, lok := st.evalConst(n.Children[0])
		r, rok := st.evalConst(n.Children[1])
		if lok && rok {
			return st.constBinOp(n, l, r)
		}
		if (n.Op == "==" || n.Op == "!=") && (lok && st.partVersusNull(n.Children[1], l) || rok && st.partVersusNull(n.Children[0], r)) {
			return boolConst(n.Op == "!=")
		}
	}
	return constVal{}, false
}

// partVersusNull reports whether n is the address of a part of a complex
// object with static storage and null a null pointer constant. Such an
// address is no address constant for gcc, and so none here (see constAddr),
// but it is not null: gcc folds "&__imag__ z == 0".
func (st *symTable) partVersusNull(n *Node, null constVal) bool {
	if null.isAddr() || null.isFP || null.cplx || null.ival != 0 || n.Kind != KindAddrOf {
		return false
	}
	z := complexPartOf(n.Children[0])
	if z == nil {
		return false
	}
	v, ok := st.constAddr(z)
	return ok && !v.weak && v.minus == ""
}

// extent returns the size of the object whose address v has, 0 if it is not
// known.
func (st *symTable) extent(v constVal) int64 {
	var ct *CType
	switch {
	case v.lit != nil:
		ct = typeOf(v.lit)
	case v.sym != "":
		if e := st.lookup(v.sym); e != nil {
			ct = e.ct
		}
	}
	if ct == nil {
		return 0
	}
	size, _, err := layoutOf(ct, st.structDefs)
	if err != nil {
		return 0
	}
	return int64(size)
}

// apart reports whether the address a and the integer c are known to differ:
// a, less c, points into its object or just past it, where no null pointer
// is. So "&h[1] != 0", "&s.b == 0" and "(long)&g + 4 == 4" are constants, as
// in gcc; an address that may be null, or one outside its object, is not
// known to differ from anything. The distance between two labels is not 0,
// since gcc takes distinct labels for distinct addresses.
func (st *symTable) apart(a, c constVal) bool {
	if a.weak {
		return false
	}
	off := a.ival - c.ival
	if a.minus != "" {
		return off == 0
	}
	return off == 0 || off > 0 && off <= st.extent(a)
}

// addrWithInt returns what gcc folds "x op c" to (or "c op x" if !addrLeft),
// where x is an address held in an integer and c an integer: x where the
// operation leaves its operand as it is, a number where c alone decides.
func addrWithInt(op string, x constVal, c int64, addrLeft bool) (constVal, bool) {
	switch {
	case op == "*" && c == 1, op == "|" && c == 0, op == "^" && c == 0, op == "&" && c == -1:
		return x, true
	case addrLeft && (op == "/" && c == 1 || op == "<<" && c == 0 || op == ">>" && c == 0):
		return x, true
	case op == "*" && c == 0, op == "&" && c == 0:
		return intConst(0)
	case op == "|" && c == -1:
		return intConst(-1)
	case addrLeft && op == "%" && c == 1:
		return intConst(0)
	case !addrLeft && c == 0 && (op == "/" || op == "%" || op == "<<" || op == ">>"):
		return intConst(0)
	}
	return constVal{}, false
}

// variablePointee reports whether n points to a variable length array.
func variablePointee(n *Node) bool {
	ct := decay(typeOf(n))
	return ct.Kind == TypePtr && ct.Pointee != nil && ct.Pointee.SizeVar != ""
}

// constStride returns the scale of integer arithmetic on the pointer or array
// n, or 0 if n is neither. ok is false if only the running program knows it.
func (st *symTable) constStride(n *Node) (stride int64, ok bool) {
	if ct := decay(typeOf(n)); isPtrType(ct.Kind) {
		var errs []string // reported when the expression was checked
		size, _, err := layoutOf(st.pointee(n, &errs), st.structDefs)
		return int64(size), !isRunTime(err)
	}
	return 0, true
}

func (st *symTable) constBinOp(n *Node, l, r constVal) (constVal, bool) {
	none := constVal{}
	ln, rn := n.Children[0], n.Children[1]
	if l.isFP || r.isFP {
		t := binOpType(n.Op, ln, rn).kind
		l, lok := l.convert(ln.Type, t)
		r, rok := r.convert(rn.Type, t)
		if !lok || !rok {
			return none, false
		}
		a, b := l.fval, r.fval
		if isComparison(n.Op) {
			return boolConst(fpCompare(n.Op, a, b))
		}
		switch n.Op {
		case "+", "-", "*", "/":
			v := foldFP(n.Op, t, a, b)
			return constVal{isFP: true, fval: v, rounded: t == TypeLongDouble && roundedOp(n.Op, l, r, v)}, true
		}
		return none, false
	}

	if variablePointee(ln) || variablePointee(rn) {
		return none, false
	}
	ls, lok := st.constStride(ln)
	rs, rok := st.constStride(rn)
	if !lok || !rok {
		return none, false
	}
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
	case n.Op == "-" && ls == 1 && rs == 1 && l.isLabel() && r.isLabel() && l.code != r.code:
		return labelTerms(l, r, true)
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
		case (n.Op == "+" || n.Op == "-") && ls <= 1 && rs <= 1 && l.code != "" && r.code != "" && !l.sameObject(r):
			return labelTerms(l, r, n.Op == "-")
		case l.isLabel() && r.isLabel() && l.code != r.code && l.ival == r.ival && (n.Op == "==" || n.Op == "!="):
			return boolConst(n.Op == "!=") // distinct labels, which gcc takes for distinct addresses
		case l.sym != "" && r.sym != "" && l.sym != r.sym && (n.Op == "==" || n.Op == "!="):
			return boolConst(n.Op == "!=") // distinct objects
		case apartFromString(l, r) && (n.Op == "==" || n.Op == "!="):
			return boolConst(n.Op == "!=")
		case l.isAddr() && !r.isAddr() && (n.Op == "==" || n.Op == "!=") && st.apart(l, r),
			r.isAddr() && !l.isAddr() && (n.Op == "==" || n.Op == "!=") && st.apart(r, l):
			return boolConst(n.Op == "!=") // an object and a null pointer
		case l.isAddr() && !r.isAddr() && ls == 0 && rs == 0:
			return addrWithInt(n.Op, l, r.ival, true)
		case r.isAddr() && !l.isAddr() && ls == 0 && rs == 0:
			return addrWithInt(n.Op, r, l.ival, false)
		case !l.sameObject(r):
			return none, false
		case n.Op == "-" || isComparison(n.Op):
			// Two addresses in one object: as their offsets are.
		case l.ival == r.ival && (n.Op == "&" || n.Op == "|"):
			return l, true // x & x and x | x are x
		case l.ival == r.ival && n.Op == "^":
			// x ^ x is 0
		default:
			return none, false // the sum of two addresses, their product...
		}
	}

	if isAddressType(ln.Type) || isAddressType(rn.Type) {
		v, ok := foldInt(n.Op, TypeUnsignedLong, l.ival, r.ival)
		return constVal{ival: v}, ok
	}
	t := binOpType(n.Op, ln, rn).kind
	countType := rn.Type
	if isWideShift(n.Op, t, r, rn.Type) {
		st.wideShifts++
		r, countType = constVal{ival: wideCount(t, r, rn.Type).Int64()}, TypeLong
	}
	if is128(t) || is128(rn.Type) && (n.Op == "<<" || n.Op == ">>") {
		if l.isAddr() || r.isAddr() {
			return none, false
		}
		return foldBinOp128(n.Op, t, l, r, ln.Type, countType)
	}
	a, b := canonConst(l.ival, t), r.ival
	if n.Op != "<<" && n.Op != ">>" {
		b = canonConst(b, t)
	}
	v, ok := foldInt(n.Op, t, a, b)
	return constVal{ival: v}, ok
}

// constAddr returns the address of the lvalue n.
func (st *symTable) constAddr(n *Node) (constVal, bool) {
	none := constVal{}
	if st.noAddrs {
		return none, false
	}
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
		v := constVal{sym: n.Name, weak: st.maybeNull(n.Name)}
		if e == nil {
			return v, st.funcs[n.Name] != nil
		}
		return v, e.isGlobal && !e.isConst

	case KindIndexExpr:
		base, ok := st.evalConst(n.Children[0])
		if !ok || base.isFP || variablePointee(n.Children[0]) {
			return none, false
		}
		stride, ok := st.constStride(n.Children[0])
		if !ok {
			return none, false
		}
		return index(base, n.Children[1], stride)

	case KindDeref:
		v, ok := st.evalConst(n.Children[0])
		return v, ok && !v.isFP

	case KindFieldAccess:
		f := st.constField(n)
		if f == nil || complexPartOf(n) != nil {
			// gcc has no address constant for a part of a complex object:
			// "static double *p = &__imag__ z;" is not constant.
			return none, false
		}
		var base constVal
		var ok bool
		if n.Op == "->" {
			base, ok = st.evalConst(n.Children[0])
		} else {
			base, ok = st.constAddr(n.Children[0])
		}
		off, err := f.constOffset()
		base.ival += int64(off)
		return base, ok && err == nil && !base.isFP

	case KindStrLit:
		return constVal{lit: n}, true

	case KindCompoundLit:
		// At file scope a compound literal has static storage duration; in a
		// function it is an automatic object, also in the initializer of a
		// static one (C11 6.5.2.5p5).
		if n.Init == nil || st.locals != nil && !n.IsStatic || n.IsThread {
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
	base := typeOf(n.Children[0])
	if base.Kind != TypeStruct {
		base = base.Pointee
	}
	sd := st.structDefs[ctypeStructTag(base)]
	if sd == nil {
		return nil
	}
	return sd.FindFieldDeep(n.Name, st.structDefs)
}

// wideShift returns the value that GCC 13 gives the shift of a constant by a
// constant count that is the width of the type or more, which C leaves
// undefined: all the bits are shifted out, and those of the sign come in
// from the left of a negative value shifted right. The result is no
// constant expression for GCC, which takes it where it takes any expression
// that it can fold (an enumerator, a bit-field width, a case label,
// _Static_assert, a static initializer; with -pedantic it says so) and not
// as the bound of an array. symTable.wideShifts counts them as evalConst
// meets them, for those places to tell.
//
// GCC first cuts a count off to the width of the type (wideCount). One that is
// 2^31 or more then is left alone, as a negative one is: what GCC makes of it
// depends on the types of both operands (wideShiftLimit).
func wideShift(op string, negative bool) int64 {
	if op == ">>" && negative {
		return -1
	}
	return 0
}

const wideShiftLimit = 1 << 31

// evalStrict is evalConst, and tells whether the value has a shift in it
// that wideShift folded.
func (st *symTable) evalStrict(n *Node) (v constVal, ok, wide bool) {
	before := st.wideShifts
	v, ok = st.evalConst(n)
	return v, ok, ok && st.wideShifts != before
}

// isWideShift reports whether "l op count", computed in the type t, is a
// shift that wideShift folds.
func isWideShift(op string, t TypeKind, count constVal, countType TypeKind) bool {
	if op != "<<" && op != ">>" || count.isAddr() || count.isFP {
		return false
	}
	return intValue(count, countType).Cmp(big.NewInt(int64(intBits(t)))) >= 0 && wideCount(t, count, countType).Cmp(big.NewInt(wideShiftLimit)) < 0
}

// wideCount returns the count that GCC shifts a constant of the type t by:
// "1 << 0x100000001" is 2.
func wideCount(t TypeKind, count constVal, countType TypeKind) *big.Int {
	c := intValue(count, countType)
	return c.And(c, new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(intBits(t))), big.NewInt(1)))
}

// shownWideShift reports whether GCC, with -pedantic, says of the constant
// n in a static initializer that it is no constant expression because of a
// shift that wideShift folds. It does when the shift comes to the
// initializer through binary operators on arithmetic operands, "!", the
// evaluated operands of "&&", "||" and "?:", and casts to integer types,
// and not through unary minus, "~" and "+" or a cast to another type.
func (st *symTable) shownWideShift(n *Node) bool {
	switch n.Kind {
	case KindBinOp:
		l, r := n.Children[0], n.Children[1]
		if isAddressType(decay(typeOf(l)).Kind) || isAddressType(decay(typeOf(r)).Kind) {
			return false
		}
		if count, ok := st.evalConst(r); ok && isWideShift(n.Op, binOpType(n.Op, l, r).kind, count, r.Type) {
			_, ok = st.evalConst(l)
			return ok
		}
		return st.shownWideShift(l) || st.shownWideShift(r)
	case KindLogAnd, KindLogOr:
		if st.shownWideShift(n.Children[0]) {
			return true
		}
		v, ok := st.evalConst(n.Children[0])
		return ok && !v.weak && v.isTrue() != (n.Kind == KindLogOr) && st.shownWideShift(n.Children[1])
	case KindTernary:
		if st.shownWideShift(n.Children[0]) {
			return true
		}
		v, ok := st.evalConst(n.Children[0])
		if !ok || v.weak || len(n.Children) != 3 {
			return false
		}
		if v.isTrue() {
			return st.shownWideShift(n.Children[1])
		}
		return st.shownWideShift(n.Children[2])
	case KindCast:
		return isIntegerType(n.Type) && st.shownWideShift(n.Children[0])
	case KindUnary:
		return n.Op == "!" && st.shownWideShift(n.Children[0])
	}
	return false
}
