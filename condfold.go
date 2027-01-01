package main

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// condfold.go: what gcc's folding, which it does without optimization too,
// shows of a condition that is no constant expression: "&x" is not null,
// "a | 1" is not zero, "a == a" is true, and an unsigned char is below 256.
// gcc takes the branch that such a condition excludes out of the function
// before it warns that a noreturn function returns. The code that gaston
// generates does not depend on this file, which is for that warning only and
// is asked about functions that are declared noreturn.
//
// The value of an integer or pointer expression is a sum of atoms with
// coefficients and a constant, and perhaps the address of an object. An atom
// is anything that is not looked into: the value of a variable, a product, a
// call. Two with the same key have the same value. What gcc does not know it is
// not told here: that a variable was just assigned, or how a shift narrows the
// range of a value.

type foldAtom struct {
	key     string
	lo, hi  *big.Int
	ones    uint64   // bits that are set
	bits    uint64   // bits that may be set
	masked  bool     // the result of "& constant"
	nonzero bool     // though no single bit is known
	divisor string   // of "x % divisor", where x is not negative: the key of that
	xor     *foldXor // the operands, if it is an exclusive or
	stored  *foldSum // of an assignment: the value, which gcc sees in the plain expression only
	once    bool     // evaluated here only
}

type foldXor struct {
	parts []*foldSum
	c     int64
}

type foldTerm struct {
	a *foldAtom
	k int64
}

// foldSum is a value of type t.
type foldSum struct {
	t      TypeKind
	fits   TypeKind // the narrowest type that the value is known to have been in
	terms  []foldTerm
	c      int64
	base   *foldObject
	direct bool // the address is written as one, with & or by a name, and not computed
}

type foldObject struct {
	key     string
	size    int64 // -1 if not known
	isFunc  bool
	defined bool // in this file, or in the function
	weak    bool // and not defined
	alias   bool
	lit     string // of a string literal
	bytes   bool   // whose elements are bytes
}

// folder folds the conditions of the current function.
type folder struct {
	g     *irGen
	calls int
}

func isPureInt(t TypeKind) bool {
	_, ok := scalarSize(t)
	return ok && !isFPType(t) && !isPtrType(t)
}

func foldable(n *Node) bool {
	return (isPureInt(n.Type) || isAddressType(n.Type)) && !isComplex(n)
}

func widthMask(t TypeKind) uint64 {
	if w := intBits(t); w < 64 {
		return 1<<uint(w) - 1
	}
	return ^uint64(0)
}

// typeRange returns the values of type t, or of a bit-field of it.
func typeRange(t TypeKind, width int) (lo, hi *big.Int) {
	switch {
	case t == TypeBool:
		return new(big.Int), big.NewInt(1)
	case width <= 0:
		width = intBits(t)
		if is128(t) {
			width = 128
		}
	}
	signed := isSignedMem(t) && !isAddressType(t)
	if is128(t) {
		signed = t == TypeInt128
	}
	one := big.NewInt(1)
	if signed {
		hi = new(big.Int).Lsh(one, uint(width-1))
		return new(big.Int).Neg(hi), hi.Sub(hi, one)
	}
	return new(big.Int), new(big.Int).Sub(new(big.Int).Lsh(one, uint(width)), one)
}

func isUnsignedValue(t TypeKind) bool {
	lo, _ := typeRange(t, 0)
	return lo.Sign() == 0
}

// bigOf returns the value c of type t.
func bigOf(c int64, t TypeKind) *big.Int {
	if c < 0 && t != TypeUint128 && isUnsignedValue(t) {
		return new(big.Int).SetUint64(uint64(c))
	}
	return big.NewInt(c)
}

func constSum(c int64, t TypeKind) *foldSum {
	return &foldSum{t: t, fits: t, c: canonConst(c, t)}
}

// isConst reports whether s is a constant.
func (s *foldSum) isConst() bool { return len(s.terms) == 0 && s.base == nil }

// atom returns the atom that s is, or nil.
func (s *foldSum) atom() *foldAtom {
	if len(s.terms) == 1 && s.terms[0].k == 1 && s.c == 0 && s.base == nil {
		return s.terms[0].a
	}
	return nil
}

func (s *foldSum) key() string {
	if a := s.atom(); a != nil {
		return a.key
	}
	var b strings.Builder
	b.WriteByte('(')
	if s.base != nil {
		b.WriteString(s.base.key)
	}
	for _, t := range s.terms {
		fmt.Fprintf(&b, "%+d*%s", t.k, t.a.key)
	}
	fmt.Fprintf(&b, "%+d)", s.c)
	return b.String()
}

// once reports whether evaluating s again can give another value.
func (s *foldSum) once() bool {
	return slices.ContainsFunc(s.terms, func(t foldTerm) bool { return t.a.once })
}

func newAtom(key string, t TypeKind) *foldAtom {
	lo, hi := typeRange(t, 0)
	return &foldAtom{key: key, lo: lo, hi: hi, bits: ^uint64(0)}
}

func atomSum(a *foldAtom, t TypeKind) *foldSum {
	return &foldSum{t: t, fits: t, terms: []foldTerm{{a, 1}}}
}

// opaque is a value of type t of which nothing is known.
func (f *folder) opaque(t TypeKind) *foldSum {
	f.calls++
	a := newAtom(fmt.Sprintf("#%d", f.calls), t)
	a.once = true
	return atomSum(a, t)
}

// limits returns the range of s.
func (s *foldSum) limits() (lo, hi *big.Int) {
	if s.isConst() {
		c := bigOf(s.c, s.t)
		return c, c
	}
	lo, hi = typeRange(s.fits, 0)
	if s.base != nil {
		return lo, hi
	}
	if len(s.terms) == 1 && (s.terms[0].k == 1 || s.terms[0].k == -1) {
		a, c := s.terms[0].a, big.NewInt(s.c)
		alo, ahi := new(big.Int).Add(a.lo, c), new(big.Int).Add(a.hi, c)
		if s.terms[0].k < 0 {
			alo, ahi = new(big.Int).Sub(c, a.hi), new(big.Int).Sub(c, a.lo)
		}
		if isUnsignedValue(s.fits) && (alo.Cmp(lo) < 0 || ahi.Cmp(hi) > 0) {
			return lo, hi // it may wrap
		}
		if alo.Cmp(lo) > 0 {
			lo = alo
		}
		if ahi.Cmp(hi) < 0 {
			hi = ahi
		}
		return lo, hi
	}
	if s.notNegative() && lo.Sign() < 0 {
		lo = new(big.Int)
	}
	return lo, hi
}

func (s *foldSum) notNegative() bool {
	if isUnsignedValue(s.t) {
		return true
	}
	for _, t := range s.terms {
		if t.k > 0 && t.a.lo.Sign() < 0 || t.k < 0 && t.a.hi.Sign() > 0 {
			return false
		}
	}
	return s.c >= 0
}

// knownBits returns the bits of s that are set and those that may be.
func (s *foldSum) knownBits() (ones, may uint64) {
	if s.isConst() {
		return uint64(s.c), uint64(s.c)
	}
	if a := s.atom(); a != nil {
		return a.ones, a.bits
	}
	low := uint64(s.c) // the lowest bit that may be set is one of these
	for _, t := range s.terms {
		low |= uint64(t.k)
	}
	return 0, -(low & -low)
}

// to returns s converted to type t.
func (f *folder) to(s *foldSum, t TypeKind) *foldSum {
	switch {
	case s == nil:
		return nil
	case s.t == t:
		return s
	case s.isConst():
		if is128(t) && s.c < 0 && (t == TypeUint128 || isUnsignedValue(s.t)) {
			return f.opaque(t)
		}
		return constSum(s.c, t)
	case s.base != nil && !isAddressType(t):
		a := newAtom(fmt.Sprintf("(%d)%s", t, s.key()), t)
		if intBits(t) == 64 && !is128(t) {
			a.nonzero = s.base.isFunc && s.base.defined || !s.base.isFunc && f.notNull(s)
		}
		a.once = s.once()
		return atomSum(a, t)
	}
	if a := s.atom(); a != nil && a.stored != nil {
		out := f.opaque(t)
		out.terms[0].a.stored = f.to(a.stored, t)
		return out
	}
	lo, hi := s.limits()
	tlo, thi := typeRange(t, 0)
	if lo.Cmp(tlo) >= 0 && hi.Cmp(thi) <= 0 {
		out := *s
		out.t = t
		return &out
	}
	a := newAtom(fmt.Sprintf("(%d)%s", t, s.key()), t)
	ones, may := s.knownBits()
	a.once = s.once()
	if intBits(t) <= intBits(s.t) && !is128(s.t) {
		a.ones, a.bits = ones&widthMask(t), may
		if isSignedMem(t) {
			a.ones = uint64(canonConst(int64(ones), t)) // the sign bit is copied
		}
	} else {
		a.ones = ones & widthMask(s.t)
	}
	return atomSum(a, t)
}

// add returns x + k*y, for operands of type t.
func (f *folder) add(x, y *foldSum, k int64, t TypeKind) *foldSum {
	if is128(t) && !(x.isConst() && y.isConst()) {
		return f.opaque(t)
	}
	out := &foldSum{t: t, fits: t, c: canonConst(x.c+k*y.c, t), base: x.base}
	switch {
	case x.base != nil && y.base != nil:
		out.base = nil // the caller has checked that they are the same
	case y.base != nil:
		out.base = y.base
	}
	terms := make(map[string]foldTerm)
	for i, s := range []*foldSum{x, y} {
		for _, term := range s.terms {
			m := terms[term.a.key]
			m.a = term.a
			if i == 0 {
				m.k += term.k
			} else {
				m.k += k * term.k
			}
			if m.k = canonConst(m.k, t); m.k != 0 {
				terms[term.a.key] = m
			} else {
				delete(terms, term.a.key)
			}
		}
	}
	for _, term := range terms {
		out.terms = append(out.terms, term)
	}
	slices.SortFunc(out.terms, func(a, b foldTerm) int { return strings.Compare(a.a.key, b.a.key) })
	return out
}

// object returns the address of the named object or function n.
func (f *folder) object(n *Node) *foldSum {
	g, ct := f.g, typeOf(n)
	o := &foldObject{key: "&" + n.Name, size: -1, defined: true}
	if ct.Kind != TypeIntArray || ct.Len >= 0 {
		if size, _, err := layoutOf(ct, g.prog.StructDefs); err == nil {
			o.size = int64(size)
		}
	}
	if _, isLocal := g.locals[n.Name]; !isLocal {
		o.isFunc = g.isFuncName(n)
		o.defined = g.defined[n.Name]
		if a := g.prog.SymAttrs[n.Name]; a != nil {
			o.weak = a.weakRef() && !o.defined
		}
		o.alias = g.aliased[n.Name]
	}
	return &foldSum{t: TypePtr, fits: TypePtr, base: o, direct: true}
}

// notNull reports whether gcc knows that the address s is not null.
func (f *folder) notNull(s *foldSum) bool {
	b := s.base
	switch {
	case b == nil || b.weak:
		return false
	case b.size < 0 && !b.isFunc && !b.defined:
		return len(s.terms) == 0 && s.c == 0
	case !b.defined && b.size > 0 && s.c >= b.size && s.direct:
		return false // in a flexible array member
	}
	return s.direct || len(s.terms) == 0
}

// scaled returns the index n as a distance in elements of type elem.
func (f *folder) scaled(n *Node, elem *CType) *foldSum {
	i := f.to(f.value(n), TypeLong)
	if i == nil || elem == nil || sizeVarOf(elem, f.g.prog.StructDefs) != "" {
		return f.opaque(TypeLong)
	}
	size, _, err := layoutOf(elem, f.g.prog.StructDefs)
	if err != nil {
		size = 1 // void, a function
	}
	return f.add(constSum(0, TypeLong), i, int64(size), TypeLong)
}

// address returns the address of the lvalue n.
func (f *folder) address(n *Node) *foldSum {
	var s *foldSum
	switch n.Kind {
	case KindVar:
		return f.object(n)
	case KindStrLit:
		ct := strLitType(n.Name, strElem(n))
		return &foldSum{t: TypePtr, fits: TypePtr, direct: true, base: &foldObject{
			key: fmt.Sprintf("%d%q", strElem(n), n.Name), size: int64(f.g.sizeof(ct)), defined: true,
			lit: n.Name + "\x00", bytes: isByteStr(n)}}
	case KindCompoundLit:
		return &foldSum{t: TypePtr, fits: TypePtr, direct: true,
			base: &foldObject{key: fmt.Sprintf("%p", n), size: int64(f.g.sizeof(typeOf(n))), defined: true}}
	case KindIndexExpr:
		base := f.value(n.Children[0])
		if base == nil {
			return f.opaque(TypePtr)
		}
		s = f.add(base, f.scaled(n.Children[1], typeOf(n.Children[0]).Pointee), 1, TypePtr)
	case KindDeref:
		s = f.value(n.Children[0])
	case KindCommaExpr:
		s = f.address(n.Children[1])
	case KindFieldAccess:
		field := f.g.lookupStructField(n)
		if n.Children[0].Type == TypeStruct {
			s = f.address(n.Children[0])
		} else {
			s = f.value(n.Children[0])
		}
		if s != nil && field != nil {
			off, err := field.constOffset()
			if err != nil {
				return f.opaque(TypePtr)
			}
			s = f.add(s, constSum(int64(off), TypeLong), 1, TypePtr)
		}
	}
	if s == nil {
		return f.opaque(TypePtr)
	}
	out := *s
	out.direct = out.base != nil
	return &out
}

// load returns the value of the lvalue n.
func (f *folder) load(n *Node) *foldSum {
	ct := typeOf(n)
	if ct.Kind == TypeIntArray || ct.IsFuncType || n.Kind == KindVar && f.g.isFuncName(n) || n.Kind == KindDeref && n.Type == TypeFuncPtr && f.isFunction(n) {
		return f.address(n)
	}
	key := f.lvalueKey(n)
	if key == "" {
		return f.opaque(n.Type)
	}
	a := newAtom(key, n.Type)
	if n.BitWidth > 0 {
		a.lo, a.hi = typeRange(n.Type, n.BitWidth)
	}
	return atomSum(a, n.Type)
}

// isFunction reports whether the expression n designates a function: *f.
func (f *folder) isFunction(n *Node) bool {
	for n.Kind == KindDeref || n.Kind == KindAddrOf {
		n = n.Children[0]
	}
	return n.Kind == KindVar && f.g.isFuncName(n)
}

// lvalueKey returns a key for the value of the object n, "" if each access
// counts or may have another result.
func (f *folder) lvalueKey(n *Node) string {
	if ct := typeOf(n); ct.Volatile || ct.Atomic {
		return ""
	}
	at := f.address(n)
	if at.once() {
		return ""
	}
	key := fmt.Sprintf("*%d", n.Type) + at.key()
	if n.BitWidth > 0 {
		key += "." + n.Name
	}
	return key
}

// key returns a key for the value of the expression n of any type, "" if there
// is none.
func (f *folder) key(n *Node) string {
	if foldable(n) {
		s := f.value(n)
		if s == nil || s.once() {
			return ""
		}
		return s.key()
	}
	switch n.Kind {
	case KindFNum:
		return fmt.Sprint(n.FVal, "f")
	case KindVar, KindIndexExpr, KindDeref, KindFieldAccess:
		return f.lvalueKey(n)
	case KindCast, KindUnary, KindBinOp:
		key := fmt.Sprintf("%d%s(", n.Type, n.Op)
		for _, c := range n.Children {
			k := f.key(c)
			if k == "" {
				return ""
			}
			key += k + ","
		}
		return key + ")"
	}
	return ""
}

// value returns what is known of the value of n, nil if n is not of integer or
// pointer type.
func (f *folder) value(n *Node) *foldSum {
	if !foldable(n) {
		return nil
	}
	if n.Folded != nil {
		n = n.Folded
	}
	t := n.Type
	if isAddressType(t) {
		t = TypePtr
	}
	if isNullptrT(typeOf(n)) {
		return constSum(0, t)
	}
	switch n.Kind {
	case KindNum, KindCharLit:
		return constSum(int64(n.Val), t)
	case KindVar, KindIndexExpr, KindDeref, KindFieldAccess:
		return f.load(n)
	case KindStrLit:
		return f.address(n)
	case KindCompoundLit:
		if n.Type == TypeIntArray {
			return f.address(n)
		}
		if n.Init != nil && len(n.Init.Leaves) == 1 && typeOf(n).quals()&qualVolatile == 0 {
			from := &Node{Pos: n.Pos, Kind: KindCast, Children: []*Node{n.Init.Leaves[0].Expr}}
			setDeclType(from, typeOf(n))
			return f.castValue(from, t)
		}
	case KindAddrOf:
		return f.address(n.Children[0])
	case KindLabelAddr:
		return &foldSum{t: t, fits: t, direct: true, base: &foldObject{key: "&&" + n.Name, size: 1, defined: true}}
	case KindCast:
		return f.castValue(n, t)
	case KindCommaExpr:
		return f.value(n.Children[1])
	case KindStmtExpr:
		if e := onlyExpr(n); e != nil {
			return f.value(e)
		}
	case KindLogAnd, KindLogOr:
		return f.logical(n, 0)
	case KindUnary:
		if n.Op == "!" {
			return f.logical(n, 1)
		}
		x := f.to(f.value(n.Children[0]), t)
		switch {
		case x == nil || is128(t):
		case n.Op == "+":
			return x
		case n.Op == "-":
			return f.add(constSum(0, t), x, -1, t)
		case n.Op == "~":
			return f.add(constSum(-1, t), x, -1, t)
		}
	case KindTernary:
		return f.ternaryValue(n, t)
	case KindAssign:
		out := f.opaque(t)
		if v := f.value(n.Children[1]); v != nil {
			out.terms[0].a.stored = f.to(v, t)
		} else if e := n.Children[1]; e.Kind == KindFNum {
			out.terms[0].a.stored = constSum(fpToIntConst(e.FVal, t), t)
		}
		return out
	case KindCompoundAssign:
		out := f.opaque(t)
		if n.Op == "|" && n.Children[1] != nil && isPureInt(t) {
			if r := f.to(f.value(n.Children[1]), t); r != nil {
				out.terms[0].a.stored = f.bitwise("|", f.opaque(t), r, t)
			}
		}
		return out
	case KindCall:
		return f.call(n, t)
	case KindBinOp:
		return f.binary(n, t)
	}
	return f.opaque(t)
}

// onlyExpr returns the expression e of "({ e; })".
func onlyExpr(n *Node) *Node {
	if len(n.Children) == 1 && n.Children[0].Kind == KindExprStmt && len(n.Children[0].Children) == 1 {
		return n.Children[0].Children[0]
	}
	return nil
}

func (f *folder) castValue(n *Node, t TypeKind) *foldSum {
	from := n.Children[0]
	switch {
	case t == TypeBool:
		return f.logical(n, 1)
	case foldable(from):
		return f.to(f.value(from), t)
	case from.Kind == KindFNum && !is128(t):
		return constSum(fpToIntConst(from.FVal, t), t)
	}
	if key := f.key(from); key != "" {
		return atomSum(newAtom(fmt.Sprintf("(%d)%s", t, key), t), t)
	}
	return f.opaque(t)
}

// logical returns the value of n, which is 0 or 1. gcc knows the range of all
// but that of && and ||, for which most is 0.
func (f *folder) logical(n *Node, most int64) *foldSum {
	t := n.Type
	switch f.truth(n, false) {
	case condTrue:
		return constSum(1, t)
	case condFalse:
		return constSum(0, t)
	}
	not := false
	for n.Kind == KindUnary && givesTruth(n.Children[0]) { // !!x is x != 0
		n, not = n.Children[0], !not
	}
	key := fmt.Sprintf("%d%s", n.Kind, n.Op)
	if n.Kind == KindUnary {
		key = fmt.Sprintf("%d==", KindBinOp) // !x is x == 0
		if not {
			key, not = fmt.Sprintf("%d!=", KindBinOp), false
		}
		if k := f.key(n.Children[0]); k != "" {
			l, r := k, constSum(0, TypeInt).key()
			if l > r {
				l, r = r, l
			}
			key += l + "," + r
		} else {
			key = ""
		}
	} else if n.Kind == KindBinOp { // a < b is b > a
		l, r := f.key(n.Children[0]), f.key(n.Children[1])
		if l > r {
			key, l, r = fmt.Sprintf("%d%s", n.Kind, mirrored(n.Op)), r, l
		}
		key += l + "," + r
		if l == "" || r == "" {
			key = ""
		}
	} else {
		for _, c := range n.Children {
			k := f.key(c)
			if k == "" {
				key = ""
				break
			}
			key += "," + k
		}
	}
	s := f.opaque(t)
	a := s.terms[0].a
	if not && key != "" {
		key = "!" + key
	}
	if key != "" {
		a.key, a.once = key, false
	}
	a.lo = new(big.Int)
	if most > 0 {
		a.hi = big.NewInt(most)
	}
	return s
}

func (f *folder) ternaryValue(n *Node, t TypeKind) *foldSum {
	if n.Children[1].Kind == KindCondValue {
		if v := f.value(n.Children[0]); v != nil && f.notNull(v) {
			return v
		}
		return f.opaque(t)
	}
	then, els := f.to(f.value(n.Children[1]), t), f.to(f.value(n.Children[2]), t)
	switch f.truth(n.Children[0], true) {
	case condTrue:
		els = then
	case condFalse:
		then = els
	}
	if then == nil || els == nil {
		return f.opaque(t)
	}
	if then.key() == els.key() {
		return then
	}
	out := f.opaque(t)
	a := out.terms[0].a
	lo, hi := then.limits()
	elo, ehi := els.limits()
	if elo.Cmp(lo) < 0 {
		lo = elo
	}
	if ehi.Cmp(hi) > 0 {
		hi = ehi
	}
	a.lo, a.hi = lo, hi
	a.nonzero = f.notZero(then, false) && f.notZero(els, false)
	return out
}

func (f *folder) call(n *Node, t TypeKind) *foldSum {
	out := f.opaque(t)
	a := out.terms[0].a
	name := strings.TrimPrefix(n.Name, builtinPrefix)
	switch name {
	case "alloca":
		a.nonzero = true
	case "abs", "labs", "llabs", "ffs", "ffsl", "ffsll", "popcount", "popcountl", "popcountll":
		a.lo = new(big.Int)
	case "expect", "expect_with_probability":
		if v := f.to(f.value(n.Children[0]), t); v != nil && v.isConst() {
			return v
		}
	case "add_overflow", "sub_overflow", "mul_overflow":
		if len(n.Children) == 3 && typeOf(n.Children[2]).Pointee != nil {
			x, y := f.value(n.Children[0]), f.value(n.Children[1])
			if to := typeOf(n.Children[2]).Pointee.Kind; x != nil && y != nil && x.isConst() && y.isConst() && isPureInt(to) {
				v, by := bigOf(x.c, x.t), bigOf(y.c, y.t)
				switch name[0] {
				case 'a':
					v = v.Add(v, by)
				case 's':
					v = v.Sub(v, by)
				case 'm':
					v = v.Mul(v, by)
				}
				if lo, hi := typeRange(to, 0); v.Cmp(lo) >= 0 && v.Cmp(hi) <= 0 {
					return constSum(0, t)
				}
				return constSum(1, t)
			}
		}
	default:
		if s := f.stringCall(n, name, t); s != nil {
			return s
		}
	}
	return out
}

// stringCall returns the value of a call of a string builtin for literals
// (strfold.go), nil if it is not known.
func (f *folder) stringCall(n *Node, name string, t TypeKind) *foldSum {
	args := stringArgs[name]
	if args == "" || len(n.Children) != len(args) {
		return nil
	}
	var texts [2][]byte
	var ints [2]int64
	var first *foldSum
	for i, c := range n.Children {
		v := f.value(c)
		switch {
		case v == nil || len(v.terms) > 0:
			return nil
		case args[i] == 'n':
			if v.base != nil {
				return nil
			}
			ints[strings.Count(args[:i], "n")] = v.c
			continue
		case v.base == nil || !v.base.bytes || v.c < 0 || v.c >= int64(len(v.base.lit)):
			return nil
		}
		text := v.base.lit[v.c:]
		if args[i] == 's' {
			text, _, _ = strings.Cut(text, "\x00")
		}
		if texts[i] = []byte(text); i == 0 {
			first = v
		}
	}
	value, pointer, ok := foldString(name, texts, ints)
	switch {
	case !ok:
		return nil
	case !pointer:
		return constSum(int64(value), t)
	case value < 0:
		return constSum(0, t)
	}
	return f.add(first, constSum(int64(value), TypeLong), 1, t)
}

func (f *folder) binary(n *Node, t TypeKind) *foldSum {
	ln, rn := n.Children[0], n.Children[1]
	if isComparison(n.Op) {
		return f.logical(n, 1)
	}
	if isAddressType(ln.Type) || isAddressType(rn.Type) {
		return f.pointerSum(n, t)
	}
	l, r := f.to(f.value(ln), t), f.value(rn)
	if n.Op == "<<" || n.Op == ">>" {
		if l != nil && r != nil {
			return f.shift(n.Op, l, r, t)
		}
		return f.opaque(t)
	}
	if r = f.to(r, t); l == nil || r == nil {
		return f.opaque(t)
	}
	switch n.Op {
	case "+":
		return f.add(l, r, 1, t)
	case "-":
		return f.add(l, r, -1, t)
	case "*":
		return f.product(l, r, t)
	case "/", "%":
		return f.quotient(n.Op, l, r, t)
	case "&", "|", "^":
		return f.bitwise(n.Op, l, r, t)
	}
	return f.opaque(t)
}

func (f *folder) pointerSum(n *Node, t TypeKind) *foldSum {
	ln, rn := n.Children[0], n.Children[1]
	l, r := f.value(ln), f.value(rn)
	if l == nil || r == nil {
		return f.opaque(t)
	}
	elem := decay(typeOf(ln)).Pointee
	switch {
	case isAddressType(ln.Type) && isAddressType(rn.Type): // the distance
		if l.base != r.base && (l.base == nil || r.base == nil || l.base.key != r.base.key) {
			return f.opaque(t)
		}
		d, size := f.add(l, r, -1, TypeLong), 1
		if elem != nil && sizeVarOf(elem, f.g.prog.StructDefs) != "" {
			return f.opaque(t)
		}
		if elem != nil {
			if s, _, err := layoutOf(elem, f.g.prog.StructDefs); err == nil && s > 0 {
				size = s
			}
		}
		if d.isConst() {
			return constSum(d.c/int64(size), t)
		}
		return f.opaque(t)
	case isAddressType(rn.Type):
		l, ln, rn = r, rn, ln
		elem = decay(typeOf(ln)).Pointee
	}
	k := int64(1)
	if n.Op == "-" {
		k = -1
	}
	out := f.add(l, f.scaled(rn, elem), k, TypePtr)
	out.direct = false
	if l.base != nil && l.base.size < 0 && !l.base.isFunc && !out.sameAs(l) {
		weak := *l.base
		weak.weak = true // gcc does not know that it stays in the object
		out.base = &weak
	}
	return out
}

func (s *foldSum) sameAs(r *foldSum) bool { return s.key() == r.key() }

// derived returns an atom for x op y.
func (f *folder) derived(op string, t TypeKind, x, y *foldSum) *foldAtom {
	a := newAtom(op+"("+x.key()+","+y.key()+")", t)
	a.once = x.once() || y.once()
	return a
}

func (f *folder) product(x, y *foldSum, t TypeKind) *foldSum {
	if x.isConst() {
		x, y = y, x
	}
	switch {
	case x.base != nil || is128(t) && !y.isConst():
		return f.opaque(t)
	case y.isConst() && y.c == 1:
		return x
	case y.isConst() && !(is128(t) && y.c != 0):
		return f.add(constSum(0, t), x, y.c, t)
	}
	if x.key() > y.key() {
		x, y = y, x
	}
	a := f.derived("*", t, x, y)
	if x.notNegative() && y.notNegative() || x.sameAs(y) {
		a.lo = new(big.Int)
	}
	a.nonzero = !isUnsignedValue(t) && f.notZero(x, false) && f.notZero(y, false)
	return atomSum(a, t)
}

func (f *folder) quotient(op string, x, y *foldSum, t TypeKind) *foldSum {
	zero := y.isConst() && y.c == 0
	switch {
	case x.base != nil || y.base != nil || is128(t) || zero:
		return f.opaque(t)
	case x.isConst() && x.c == 0:
		return x
	case y.isConst() && y.c == 1 || x.sameAs(y) && !x.once():
		if op == "%" {
			return constSum(0, t)
		} else if y.isConst() {
			return x
		}
		return constSum(1, t)
	case x.isConst() && y.isConst():
		if v, ok := foldInt(op, t, x.c, y.c); ok {
			return constSum(v, t)
		}
		return f.opaque(t)
	case op == "%" && y.isConst() && isUnsignedValue(t) && y.c > 0 && y.c&(y.c-1) == 0:
		return f.bitwise("&", x, constSum(y.c-1, t), t)
	}
	a := f.derived(op, t, x, y)
	lo, hi := x.limits()
	switch {
	case op == "%" && x.notNegative():
		a.lo, a.divisor = new(big.Int), y.key()
	case op == "/" && y.isConst():
		by := bigOf(y.c, t)
		a.lo, a.hi = new(big.Int).Quo(lo, by), new(big.Int).Quo(hi, by)
		if by.Sign() < 0 {
			a.lo, a.hi = a.hi, a.lo
		}
	case op == "/" && x.notNegative() && y.notNegative():
		a.lo = new(big.Int)
	}
	return atomSum(a, t)
}

func (f *folder) shift(op string, x, y *foldSum, t TypeKind) *foldSum {
	switch {
	case x.base != nil || is128(t):
		return f.opaque(t)
	case y.isConst() && y.c == 0 || x.isConst() && x.c == 0:
		return x
	case y.isConst() && (y.c < 0 || y.c >= int64(intBits(t))):
		return f.opaque(t)
	case x.isConst() && y.isConst():
		if v, ok := foldInt(op, t, x.c, y.c); ok {
			return constSum(v, t)
		}
	}
	a := f.derived(op, t, x, y)
	if op == ">>" && x.notNegative() {
		a.lo = new(big.Int)
	}
	if !y.isConst() {
		return atomSum(a, t)
	}
	ones, may := x.knownBits()
	if op == "<<" {
		a.ones, a.bits = ones<<uint(y.c)&widthMask(t), may<<uint(y.c)
	} else if in := x.atom(); in != nil && in.masked && in.lo.Sign() >= 0 {
		a.ones, a.bits, a.masked = ones>>uint(y.c), may>>uint(y.c), true
		a.hi = new(big.Int).Rsh(in.hi, uint(y.c))
	}
	return atomSum(a, t)
}

// isNot reports whether x is ~y.
func (f *folder) isNot(x, y *foldSum, t TypeKind) bool {
	if x.base != nil || y.base != nil || x.once() || y.once() || is128(t) {
		return false
	}
	s := f.add(x, y, 1, t)
	return s.isConst() && s.c == canonConst(-1, t)
}

func (f *folder) bitwise(op string, x, y *foldSum, t TypeKind) *foldSum {
	if x.isConst() {
		x, y = y, x
	}
	ones := canonConst(-1, t)
	switch {
	case x.base != nil || y.base != nil:
		return f.opaque(t)
	case x.isConst() && !is128(t): // and so is y
		v := x.c & y.c
		if op == "|" {
			v = x.c | y.c
		} else if op == "^" {
			v = x.c ^ y.c
		}
		return constSum(v, t)
	case y.isConst() && y.c == 0:
		if op == "&" {
			return y
		}
		return x
	case y.isConst() && y.c == ones && !is128(t):
		switch op {
		case "&":
			return x
		case "|":
			return y
		}
		return f.add(y, x, -1, t)
	case f.isNot(x, y, t):
		if op == "&" {
			return constSum(0, t)
		}
		return constSum(-1, t)
	case x.sameAs(y) && !x.once():
		if op == "^" {
			return constSum(0, t)
		}
		return x
	}
	if !y.isConst() && x.key() > y.key() {
		x, y = y, x
	}
	xones, xmay := x.knownBits()
	yones, ymay := y.knownBits()
	xlo, xhi := x.limits()
	both := x.notNegative() && y.notNegative()
	a := f.derived(op, t, x, y)
	switch op {
	case "&":
		if xmay&ymay&widthMask(t) == 0 {
			return constSum(0, t)
		}
		if y.isConst() && uint64(y.c)&^xones == 0 {
			return y
		}
		a.ones, a.bits = xones&yones, xmay&ymay
		if x.notNegative() || y.notNegative() {
			a.lo = new(big.Int)
		}
		if y.isConst() {
			a.masked = true
			if y.c > 0 {
				a.hi = big.NewInt(y.c)
				if in := x.atom(); in != nil && in.masked && xhi.Cmp(a.hi) < 0 {
					a.hi = xhi
				}
			}
		}
	case "|":
		a.ones, a.bits = xones|yones, xmay|ymay
		for _, s := range []*foldSum{x, y} {
			if in := s.atom(); in != nil && in.stored != nil {
				set, _ := in.stored.knownBits()
				a.ones |= set
			}
		}
		if both {
			a.lo = new(big.Int)
		}
	case "^":
		a.bits = xmay | ymay
		sum := xorOf(x, y)
		switch {
		case len(sum.parts) == 0:
			return constSum(sum.c, t)
		case len(sum.parts) == 1 && sum.c == 0:
			return sum.parts[0]
		}
		a.xor = sum
		if both {
			a.lo = new(big.Int)
		}
	}
	// "c | 1" for an unsigned char is one too.
	if op != "&" && y.isConst() && xlo.Sign() == 0 && xhi.IsUint64() && xhi.Uint64()&(xhi.Uint64()+1) == 0 && y.c > 0 && big.NewInt(y.c).Cmp(xhi) <= 0 {
		a.hi = xhi
	}
	return atomSum(a, t)
}

func xorOf(sums ...*foldSum) *foldXor {
	out := &foldXor{}
	for _, s := range sums {
		x := &foldXor{parts: []*foldSum{s}}
		if a := s.atom(); a != nil && a.xor != nil {
			x = a.xor
		} else if s.isConst() {
			x = &foldXor{c: s.c}
		}
		out.c ^= x.c
		for _, p := range x.parts {
			same := func(q *foldSum) bool { return q.sameAs(p) && !p.once() }
			if i := slices.IndexFunc(out.parts, same); i >= 0 {
				out.parts = slices.Delete(slices.Clone(out.parts), i, i+1)
			} else {
				out.parts = append(slices.Clone(out.parts), p)
			}
		}
	}
	return out
}

// notZero reports whether s is known not to be 0; plain says that the value of
// an assignment counts, which gcc does not look at in an operand.
func (f *folder) notZero(s *foldSum, plain bool) bool { return f.isTrue(s, plain) == condTrue }

func (f *folder) isTrue(s *foldSum, plain bool) condValue {
	switch {
	case s == nil:
		return condUnknown
	case f.notNull(s):
		return condTrue
	}
	if a := s.atom(); a != nil {
		switch {
		case a.stored != nil && plain:
			return f.isTrue(a.stored, true)
		case a.nonzero || a.ones != 0:
			return condTrue
		}
	}
	return f.compare("!=", s, constSum(0, s.t))
}

func (c condValue) unless(not bool) condValue {
	if not {
		return c.not()
	}
	return c
}

func condOf(b bool) condValue {
	if b {
		return condTrue
	}
	return condFalse
}

// givesTruth reports whether n has the value of a condition, 0 or 1.
func givesTruth(n *Node) bool {
	switch n.Kind {
	case KindLogAnd, KindLogOr:
		return true
	case KindUnary:
		return n.Op == "!"
	case KindBinOp:
		return isComparison(n.Op)
	case KindCast:
		return n.Type == TypeBool
	}
	return false
}

// truth returns what is known of the condition n.
func (f *folder) truth(n *Node, plain bool) condValue {
	if v := n.Cond.value(); v != condUnknown {
		return v
	}
	switch n.Kind {
	case KindUnary:
		switch n.Op {
		case "!":
			return f.truth(n.Children[0], false).not()
		case "-", "+":
			if foldable(n.Children[0]) {
				return f.truth(n.Children[0], plain)
			}
		}
	case KindLogAnd, KindLogOr:
		l, r := f.truth(n.Children[0], true), f.truth(n.Children[1], true)
		ends := condOf(n.Kind == KindLogOr) // either operand decides so
		switch {
		case l == ends || r == ends:
			return ends
		case l != condUnknown && r != condUnknown:
			return ends.not()
		}
		return condUnknown
	case KindCommaExpr:
		return f.truth(n.Children[1], plain)
	case KindStmtExpr:
		if e := onlyExpr(n); e != nil {
			return f.truth(e, plain)
		}
	case KindCast:
		if n.Type == TypeBool {
			return f.truth(n.Children[0], true)
		}
	case KindTernary:
		if n.Children[1].Kind == KindCondValue {
			break
		}
		then, els := f.truth(n.Children[1], false), f.truth(n.Children[2], false)
		switch c := f.truth(n.Children[0], true); {
		case c == condTrue || then == els:
			return then
		case c == condFalse:
			return els
		}
		return condUnknown
	case KindBinOp:
		if isComparison(n.Op) {
			return f.comparison(n)
		}
	case KindCall:
		if name, ok := strings.CutPrefix(n.Name, builtinPrefix); ok {
			switch {
			case strings.HasPrefix(name, "expect") && len(n.Children) > 0:
				if e := n.Children[0]; givesTruth(e) {
					return f.truth(e, false)
				}
			case (name == "isgreater" || name == "isless" || name == "islessgreater") && len(n.Children) == 2:
				if k := f.key(n.Children[0]); k != "" && k == f.key(n.Children[1]) {
					return condFalse
				}
			}
		}
	}
	return f.isTrue(f.value(n), plain)
}

// mirrored returns the operator op' for which "a op b" is "b op' a".
func mirrored(op string) string {
	switch op {
	case "<":
		return ">"
	case "<=":
		return ">="
	case ">":
		return "<"
	case ">=":
		return "<="
	}
	return op
}

func (f *folder) comparison(n *Node) condValue {
	op, ln, rn := n.Op, n.Children[0], n.Children[1]
	isZero := func(n *Node) bool { return n.Kind == KindNum && n.Val == 0 }
	if op == "==" || op == "!=" {
		if ln.Kind == KindUnary && ln.Op == "!" && isZero(rn) { // !x == 0 is x
			return f.truth(ln.Children[0], true).unless(op == "!=")
		}
		switch {
		case givesTruth(ln) && isZero(rn):
			return f.truth(ln, true).unless(op == "==")
		case givesTruth(rn) && isZero(ln):
			return f.truth(rn, true).unless(op == "==")
		}
		for i, not := range n.Children { // x == !x
			if not.Kind == KindUnary && not.Op == "!" && foldable(not.Children[0]) {
				if k := f.key(not.Children[0]); k != "" && k == f.key(n.Children[1-i]) {
					return condOf(op == "!=")
				}
			}
		}
	}
	if !foldable(ln) || !foldable(rn) {
		return f.compareFP(op, ln, rn)
	}
	t := TypeKind(TypePtr)
	if !isAddressType(ln.Type) && !isAddressType(rn.Type) {
		t = commonType(promoted(ln), promoted(rn)).kind
	}
	return f.compare(op, f.to(f.value(ln), t), f.to(f.value(rn), t))
}

// compareFP compares numbers that may not be numbers: x < x is false all the
// same, and so is a square or an absolute value below zero.
func (f *folder) compareFP(op string, l, r *Node) condValue {
	if isComplex(l) || isComplex(r) || !isFPType(l.Type) && !isFPType(r.Type) || op != "<" && op != ">" {
		return condUnknown
	}
	if k := f.key(l); k != "" && k == f.key(r) {
		return condFalse
	}
	if op == ">" {
		l, r = r, l
	}
	for r.Kind == KindCast {
		r = r.Children[0]
	}
	if !(r.Kind == KindNum && r.Val == 0 || r.Kind == KindFNum && r.FVal.isZero()) {
		return condUnknown
	}
	switch {
	case l.Kind == KindCall && strings.HasPrefix(l.Name, builtinPrefix+"fabs"):
		return condFalse
	case l.Kind == KindBinOp && l.Op == "*":
		if k := f.key(l.Children[0]); k != "" && k == f.key(l.Children[1]) {
			return condFalse
		}
	}
	return condUnknown
}

// ordered evaluates "op" for operands that compare as cmp says.
func ordered(op string, cmp int) condValue {
	switch op {
	case "==":
		return condOf(cmp == 0)
	case "!=":
		return condOf(cmp != 0)
	case "<":
		return condOf(cmp < 0)
	case "<=":
		return condOf(cmp <= 0)
	case ">":
		return condOf(cmp > 0)
	}
	return condOf(cmp >= 0)
}

// compare compares l and r, of the same type.
func (f *folder) compare(op string, l, r *foldSum) condValue {
	if l == nil || r == nil {
		return condUnknown
	}
	t, equality := l.t, op == "==" || op == "!="
	if l.isConst() && r.isConst() {
		return ordered(op, bigOf(l.c, t).Cmp(bigOf(r.c, t)))
	}
	if l.isConst() {
		l, r, op = r, l, mirrored(op)
	}
	if l.base != nil || r.base != nil {
		return f.compareAddresses(op, l, r)
	}
	if a := l.atom(); a != nil && a.divisor != "" && a.divisor == r.key() && (op == "<" || op == ">=") {
		return condOf(op == "<") // x % y < y
	}
	if is128(t) {
		if l.sameAs(r) {
			return ordered(op, 0)
		}
	} else {
		d := f.add(l, r, -1, t)
		switch {
		case len(d.terms) == 0 && (d.c == 0 || equality || !isUnsignedValue(t) || isAddressType(t)):
			return ordered(op, big.NewInt(d.c).Sign())
		case equality:
			if x := xorOf(l, r); len(x.parts) == 0 {
				return ordered(op, big.NewInt(x.c).Sign())
			}
			if f.apart(d) || f.isNot(l, r, t) {
				return condOf(op == "!=")
			}
		}
	}
	if !r.isConst() {
		return condUnknown
	}
	c := bigOf(r.c, t)
	if len(l.terms) == 1 && l.terms[0].k*l.terms[0].k == 1 && (equality || !isUnsignedValue(t) || l.c == 0) {
		c.Sub(c, big.NewInt(l.c))
		if l.terms[0].k < 0 {
			c.Neg(c)
			op = mirrored(op)
		}
		if equality && isUnsignedValue(t) && !is128(t) {
			c.And(c, new(big.Int).SetUint64(widthMask(t)))
		}
		if v := f.atomAgainst(op, l.terms[0].a, c, t); v != condUnknown {
			return v
		}
		if l.atom() != nil {
			return condUnknown // what the range says is in there
		}
		c = bigOf(r.c, t)
	}
	if len(l.terms) == 1 && equality && !isUnsignedValue(t) { // k*x == c
		if k := l.terms[0].k; (r.c-l.c)%k == 0 {
			return f.atomAgainst(op, l.terms[0].a, big.NewInt((r.c-l.c)/k), t)
		}
	}
	return outside(op, l, c)
}

// outside compares a value with c by its range.
func outside(op string, s *foldSum, c *big.Int) condValue {
	lo, hi := s.limits()
	switch {
	case hi.Cmp(c) < 0:
		return ordered(op, -1)
	case lo.Cmp(c) > 0:
		return ordered(op, 1)
	case lo.Cmp(c) == 0 && (op == "<" || op == ">="):
		return condOf(op == ">=")
	case hi.Cmp(c) == 0 && (op == ">" || op == "<="):
		return condOf(op == "<=")
	}
	return condUnknown
}

// apart reports whether d, the difference of two values of signed type, cannot
// be 0: the coefficients have a common divisor that the constant does not have.
func (f *folder) apart(d *foldSum) bool {
	if isUnsignedValue(d.t) && !isAddressType(d.t) {
		return false
	}
	var k int64
	for _, t := range d.terms {
		a, b := k, t.k
		for b != 0 {
			a, b = b, a%b
		}
		k = a
	}
	return k != 0 && d.c%k != 0
}

// atomAgainst compares the atom a, of type t, with the constant c.
func (f *folder) atomAgainst(op string, a *foldAtom, c *big.Int, t TypeKind) condValue {
	if op == "==" || op == "!=" {
		differ := c.Cmp(a.lo) < 0 || c.Cmp(a.hi) > 0
		if !differ && !is128(t) {
			v := c.Uint64()
			if c.Sign() < 0 {
				v = uint64(c.Int64())
			}
			differ = a.masked && !a.once && v&^a.bits&widthMask(t) != 0 || a.ones&^v&widthMask(t) != 0 || a.nonzero && v == 0
		}
		switch {
		case differ:
			return condOf(op == "!=")
		case a.xor != nil && len(a.xor.parts) == 1 && !is128(t) && c.IsInt64():
			return f.compare(op, a.xor.parts[0], constSum(a.xor.c^c.Int64(), t))
		}
		return condUnknown
	}
	// a <= most, or not that
	most, not := new(big.Int).Set(c), op == ">" || op == ">="
	if op == "<" || op == ">=" {
		most.Sub(most, big.NewInt(1))
	}
	_, top := typeRange(t, 0)
	switch {
	case most.Cmp(a.lo) < 0:
		return condOf(not)
	case most.Sign() == 0 && a.lo.Sign() == 0 && (a.ones != 0 || a.nonzero):
		return condOf(not)
	case a.masked && most.Cmp(a.hi) > 0 && most.Cmp(top) < 0:
		// "(x & 3) < 5" is more than gcc knows
	case most.Cmp(a.hi) >= 0:
		return condOf(!not)
	}
	return condUnknown
}

func (f *folder) compareAddresses(op string, l, r *foldSum) condValue {
	equality := op == "==" || op == "!="
	if l.base == nil {
		l, r, op = r, l, mirrored(op)
	}
	switch {
	case r.base == nil:
		if r.isConst() && r.c == 0 && f.notNull(l) && (!l.base.isFunc || l.base.defined) {
			return ordered(op, 1)
		}
	case l.base.key == r.base.key:
		if d := f.add(l, r, -1, TypeLong); d.isConst() {
			return ordered(op, big.NewInt(d.c).Sign())
		}
	case equality && l.direct && r.direct && (l.base.defined || r.base.defined) && !l.base.alias && !r.base.alias:
		inside := func(s *foldSum) bool {
			return len(s.terms) == 0 && (s.c == 0 || s.c > 0 && s.c < s.base.size)
		}
		a, b := l.base.lit, r.base.lit
		if a != "" && b != "" && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a)) || !inside(l) || !inside(r) {
			break
		}
		return condOf(op == "!=")
	}
	return condUnknown
}

// declaredObjects returns the names of the objects and functions that the file
// defines, and of those that it declares to be aliases.
func declaredObjects(decls []*Node) (defined, aliased map[string]bool) {
	defined, aliased = make(map[string]bool), make(map[string]bool)
	for _, n := range decls {
		switch {
		case n.Kind != KindFunDecl && n.Kind != KindVarDecl:
		case n.AliasTarget != "":
			aliased[n.Name] = true
		case !n.IsExtern:
			defined[n.Name] = true
		}
	}
	return defined, aliased
}

// ── the use of it ─────────────────────────────────────────────────────────────

// branch generates a jump to label that is taken if cond is true (IRJumpT) or
// false (IRJumpF), and notes for warnReturns if gcc knows which.
func (g *irGen) branch(op IROpCode, cond *Node, label string) {
	// The code is of the line of the condition, which is not where a do or a
	// for begins.
	outer := g.pos
	if cond.Pos.line > 0 {
		g.pos = cond.Pos
	}
	v := g.foldTruth(cond)
	val := g.genCond(cond)
	g.decided(op, v)
	g.emit(Quad{Op: op, Src1: val, Extra: label})
	g.pos = outer
}

// foldTruth returns what gcc knows of cond in a function that is declared
// noreturn.
func (g *irGen) foldTruth(cond *Node) condValue {
	if !g.flow.noReturn {
		return condUnknown
	}
	return (&folder{g: g}).truth(cond, true)
}

// decided notes that the condition of the jump op, the next quad, has value v.
func (g *irGen) decided(op IROpCode, v condValue) {
	if v == condUnknown {
		return
	}
	if g.flow.jumps == nil {
		g.flow.jumps = make(map[int]bool)
	}
	g.flow.jumps[len(g.fn.Quads)] = (v == condTrue) == (op == IRJumpT)
}

// switchFold is what gcc knows of the operand of a switch: its value, or the
// range of its type, as it is before the promotion.
type switchFold struct {
	lo, hi *big.Int
	left   []valueSpan // what no case label has had yet
}

type valueSpan struct{ lo, hi *big.Int }

func (g *irGen) foldSwitch(n *Node) *switchFold {
	if !g.flow.noReturn || !isPureInt(n.Type) {
		return nil
	}
	lo, hi := typeRange(n.Type, n.BitWidth)
	if v := (&folder{g: g}).value(n); v != nil && v.isConst() {
		lo = bigOf(v.c, v.t)
		hi = lo
	}
	return &switchFold{lo, hi, []valueSpan{{lo, hi}}}
}

// covers takes the values low to high from those left and reports whether the
// operand can have one of them.
func (s *switchFold) covers(low, high *big.Int) condValue {
	if s == nil {
		return condUnknown
	}
	one := big.NewInt(1)
	var left []valueSpan
	for _, p := range s.left {
		if high.Cmp(p.lo) < 0 || low.Cmp(p.hi) > 0 {
			left = append(left, p)
			continue
		}
		if low.Cmp(p.lo) > 0 {
			left = append(left, valueSpan{p.lo, new(big.Int).Sub(low, one)})
		}
		if high.Cmp(p.hi) < 0 {
			left = append(left, valueSpan{new(big.Int).Add(high, one), p.hi})
		}
	}
	s.left = left
	switch {
	case high.Cmp(s.lo) < 0 || low.Cmp(s.hi) > 0:
		return condFalse
	case low.Cmp(s.lo) <= 0 && high.Cmp(s.hi) >= 0:
		return condTrue
	}
	return condUnknown
}

// has is covers for a case label with the constant, or the two of a range, in
// bounds, which are converted to the type t.
func (s *switchFold) has(bounds []*Node, t TypeKind) condValue {
	if s == nil {
		return condUnknown
	}
	at := func(n *Node) *big.Int { return bigOf(canonConst(int64(n.Val), t), t) }
	return s.covers(at(bounds[0]), at(bounds[len(bounds)-1]))
}

// noDefault notes that the jump to the default label, the next quad, is not
// reached if the case labels have all values.
func (g *irGen) noDefault(s *switchFold) {
	if s != nil && len(s.left) == 0 {
		g.flow.stops = append(g.flow.stops, len(g.fn.Quads))
	}
}
