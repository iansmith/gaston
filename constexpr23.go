package main

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

// constexpr23.go: the storage-class specifier constexpr of C2X, on objects and
// on compound literals, after GCC 13, and the other storage classes that a
// compound literal may have ("(static int[]){1, 2}", in every mode of GCC).
//
// A constexpr object is const, and static at file scope. Its initializer is
// constant and has in every scalar a value that the type of the scalar has
// exactly: for an integer an integer constant expression, for a pointer null.
// In return the object, or a member of it, is a constant where its value is
// read; an element of an array is one only where that of a const array is (see
// constobject.go).
//
// The initializer is folded while parsing, for the constant expressions that
// follow (noteVar), and again by semcheck, which reports what is wrong in it.
//
// Not as in GCC 13: a comma expression is not taken for an integer constant
// expression (GCC has a pedantic warning), and neither is the address of a
// thread-local compound literal for a constant, which GCC gets wrong.

// ── declarations ──────────────────────────────────────────────────────────

func constexprSpecifier(ds *DeclSpec) { ds.constexprs++ }

// threadInParens is the specifier _Thread_local inside parentheses, where only
// a compound literal has it.
func threadInParens(word string) specifier {
	return func(ds *DeclSpec) { ds.thread = word }
}

// noThread reports _Thread_local in the parentheses of anything else.
func (l *lexer) noThread(ds *DeclSpec) {
	if ds.thread != "" {
		l.Error("'" + ds.thread + "' on a parameter or inside parentheses")
	}
}

// hasStorage reports whether ds has a storage class, for what may have none.
func (ds *DeclSpec) hasStorage() bool { return ds.nStorage > 0 || ds.constexprs > 0 }

// checkConstexprSpecifiers checks what stands beside constexpr.
func (l *lexer) checkConstexprSpecifiers(ds *DeclSpec) {
	switch {
	case ds.constexprs == 0:
	case ds.constexprs > 1:
		l.Error("duplicate 'constexpr'")
	case ds.IsTypedef:
		l.Error("'constexpr' used with 'typedef'")
	case ds.IsExtern:
		l.Error("'constexpr' used with 'extern'")
	case ds.automatic == "auto":
		l.Error("'auto' used with 'constexpr'")
	case ds.thread != "":
		l.Error("'" + ds.thread + "' used with 'constexpr'")
	}
}

// constexprType checks the declaration of d with constexpr and returns the
// type of the object, given the declared type ct.
func (l *lexer) constexprType(g *declGroup, d *Declarator, ct *CType) *CType {
	ds := g.spec
	switch {
	case ds.constexprs == 0 || ds.IsTypedef || ds.IsExtern:
		return ct
	case ct.IsFuncType || d.Init == nil:
		l.Error("'constexpr' requires an initialized data declaration")
		return ct
	case len(g.nodes) > 0:
		l.Error("'constexpr' may only be used with a single declarator")
	case variablyModified(ct, l.sym.structDefs):
		l.Error("'constexpr' object has variably modified type")
	}
	if ds.newTag != "" {
		l.Error(ds.newTag + " in underspecified object declaration")
	}
	if !ds.isAuto { // else autoType has done it
		l.checkUnderspecified(ds, d)
	}
	return qualified(ct, qualConst)
}

// noConstexprFunction reports a function definition with constexpr.
func (l *lexer) noConstexprFunction(ds *DeclSpec) {
	if ds.constexprs > 0 {
		l.Error("'constexpr' requires an initialized data declaration")
	}
	l.noThread(ds)
}

// tagSpecifier is the specifier s, a struct, union or enum.
func (l *lexer) tagSpecifier(s *structSpec) specifier {
	set := s.specifier()
	return func(ds *DeclSpec) {
		set(ds)
		ds.newTag = s.newTag
		if ds.tagDef {
			word, name := "struct", writtenTag(s.typ.Tag)
			if s.enum != nil {
				word, name = "enum", writtenTag(s.typ.Enum)
			} else if sd := l.sym.structDefs[s.typ.Tag]; sd != nil && sd.IsUnion {
				word = "union"
			}
			if name == "" {
				name = "<anonymous>"
			}
			ds.newTag = fmt.Sprintf("'%s %s' defined", word, name)
		}
	}
}

// declaredTag notes in s, "struct s" without a body, whether the tag is
// declared by it.
func (l *lexer) declaredTag(s *structSpec) *structSpec {
	if l.under.tagSeq == l.under.seq && strings.HasSuffix(l.under.tag, " declared") {
		s.newTag = l.under.tag
	}
	l.under.seq++ // the next mention of the tag is no declaration
	return s
}

// ── compound literals ─────────────────────────────────────────────────────

// literalClass is the storage class of a compound literal.
type literalClass struct {
	static, register, constexpr bool
	thread                      string
}

// storageOfLiteral returns the storage class in the type name of a compound
// literal, nil if there is none.
func (l *lexer) storageOfLiteral(ds *DeclSpec) *literalClass {
	if !ds.hasStorage() && ds.thread == "" {
		return nil
	}
	if ds.IsTypedef || ds.IsExtern || ds.automatic == "auto" {
		l.Error("storage class specified in a type name")
	}
	if ds.constexprs > 0 && ds.newTag != "" {
		l.Error(ds.newTag + " in 'constexpr' compound literal")
	}
	return &literalClass{ds.IsStatic, ds.automatic == "register", ds.constexprs > 0, ds.thread}
}

// plainType returns tn, the type name of what is no compound literal.
func (l *lexer) plainType(tn *TypeName, where string) *TypeName {
	l.strictHere(tn.unproto)
	if tn.storage != nil {
		l.Error("storage class specifier in " + where)
	}
	return tn
}

// storeLiteral gives the compound literal lit the storage class of its type
// name.
func (l *lexer) storeLiteral(tn *TypeName, lit *Node) {
	l.gnuC(lit.Pos, compoundLiteral)
	s := tn.storage
	if s == nil {
		return
	}
	l.gnuC(lit.Pos, literalStorage)
	switch file := l.atFileScope(); {
	case file && s.register:
		l.Error("file-scope compound literal specifies 'register'")
	case s.thread != "" && s.register:
		l.Error("'" + s.thread + "' used with 'register'")
	case s.thread != "" && !s.static && !file:
		l.Error("compound literal implicitly auto and declared '" + s.thread + "'")
	case s.constexpr && variablyModified(tn.CT, l.sym.structDefs):
		l.Error("'constexpr' object has variably modified type")
	}
	lit.IsStatic, lit.IsRegister, lit.Constexpr, lit.IsThread = s.static || l.atFileScope(), s.register, s.constexpr, s.thread != ""
}

// genStaticLit returns the value of a compound literal with static storage, as
// genExpr returns that of a variable.
func (g *irGen) genStaticLit(n *Node) IRAddr {
	addr := IRAddr{Kind: AddrGlobal, Name: g.constSymbol(constVal{lit: n})}
	if n.Type != TypeIntArray && n.Type != TypeStruct {
		return addr
	}
	dst := g.newTemp()
	g.emit(Quad{Op: IRAddrOf, Dst: dst, Src1: addr})
	return dst
}

// ── initializers ──────────────────────────────────────────────────────────

// foldConstexpr is fold for the initializer of the constexpr object or
// compound literal decl.
func (plan *initPlan) foldConstexpr(decl *Node, st *symTable, errs *[]string) {
	if why := st.constexprQuals(typeOf(decl)); why != "" {
		*errs = append(*errs, why)
	}
	plan.copyConstStructs(st)
	for i := range plan.Leaves {
		l := &plan.Leaves[i]
		if why := st.foldConstexprLeaf(l); why != "" {
			st.errorAt(l.Expr, errs, "%s", why)
			return
		}
	}
}

// constexprQuals says why an object of type ct cannot be constexpr, "" if it
// can.
func (st *symTable) constexprQuals(ct *CType) string {
	const bad = qualVolatile | qualRestrict | qualAtomic
	if elemQuals(ct)&bad != 0 {
		return "invalid qualifiers for 'constexpr' object"
	}
	var inFields func(ct *CType) bool
	inFields = func(ct *CType) bool {
		ct = stripArrays(ct)
		sd := st.structDefs[ct.Tag]
		if ct.Kind != TypeStruct || sd == nil {
			return false
		}
		for _, f := range sd.Fields {
			if ft := fieldCType(&f); elemQuals(ft)&bad != 0 || inFields(ft) {
				return true
			}
		}
		return false
	}
	if inFields(ct) {
		return "invalid qualifiers for field of 'constexpr' object"
	}
	return ""
}

const (
	notRepresentable = "'constexpr' initializer not representable in type of object"
	notConstantInit  = "initializer element is not constant"
)

// foldConstexprLeaf evaluates one leaf of the initializer of a constexpr
// object. It returns what is wrong with it.
func (st *symTable) foldConstexprLeaf(l *initLeaf) string {
	switch {
	case l.Const != nil:
		return "" // copied from another object
	case l.IsStr:
		return stringRepresentable(l)
	}
	defer func(old bool) { st.constObjects = old }(st.constObjects)
	st.constObjects = true
	if why := st.complexRepresentable(l); why != "" {
		return why
	}
	v, ok := st.evalConst(l.Expr)
	from := l.Expr.Type
	if isIntegerType(l.Type) && (ok || st.integerConstant(l.Expr, false)) {
		// The value of a const object is no integer constant expression.
		st.constObjects = false
		if v, ok = st.evalConst(l.Expr); !ok || !st.integerConstant(l.Expr, true) {
			return "'constexpr' integer initializer is not an integer constant expression"
		}
	}
	switch {
	case !ok || l.Type == TypeStruct && !v.cplx:
		return notConstantInit
	case isAddressType(l.Type):
		if v.isAddr() || v.ival != 0 {
			return "'constexpr' pointer initializer is not null"
		}
	case !v.cplx && !representable(v, from, l.Type, l.Bits):
		return notRepresentable
	}
	to := l.Type
	if l.Bits != nil && to != TypeBool {
		to = TypeLong // see fold
	}
	if v, ok = v.convert(from, to); !ok {
		return notConstantInit
	}
	l.Const = &v
	return ""
}

// complexRepresentable checks the value of a leaf that has or gets a complex
// type.
func (st *symTable) complexRepresentable(l *initLeaf) string {
	e := l.Expr
	if e.Kind == KindCast && e.Op == implicitCast {
		e = e.Children[0]
	}
	switch {
	case l.Type != TypeStruct && isComplex(e):
		return "'constexpr' initializer for a real type is of complex type"
	case l.Type != TypeStruct || !isComplexCT(structCType(l.Tag)):
		return ""
	}
	v, ok := st.evalConst(e)
	if !ok {
		return notConstantInit
	}
	from, to := e.Type, partKind(l.Tag)
	parts := []constVal{v}
	if v.cplx {
		from = partKind(typeOf(e).Tag)
		parts = []constVal{{isFP: v.isFP, fval: v.fval, ival: v.ival, hi: v.hi}, {isFP: v.isFP, fval: v.imag, ival: v.iimag, hi: v.ihi}}
	}
	for _, part := range parts {
		if isFPType(from) && !isFPType(to) { // of a complex integer, which GCC does not check
			continue
		}
		if !representable(part, from, to, nil) {
			return notRepresentable
		}
	}
	return ""
}

// stringRepresentable checks that the characters of a string literal have the
// same values in the array it initializes.
func stringRepresentable(l *initLeaf) string {
	if from := strElem(l.Expr); from == l.Type || isUnsignedType(from) == isUnsignedType(l.Type) {
		return ""
	}
	if size, _ := scalarSize(l.Type); size != 1 {
		return ""
	}
	for i := 0; i < min(l.Len, len(l.Expr.Name)); i++ {
		if l.Expr.Name[i] > math.MaxInt8 {
			return notRepresentable
		}
	}
	return ""
}

// representable reports whether the arithmetic constant v of type from has the
// same value in the type to, or in the bit-field bits.
func representable(v constVal, from, to TypeKind, bits *StructField) bool {
	switch {
	case v.isFP && isFPType(to):
		size, _ := scalarSize(to)
		fromSize, _ := scalarSize(from)
		return size >= fromSize || !v.rounded && !isSignalingNaN(v.fval) &&
			(math.IsNaN(v.fval) || roundFP(v.fval, to) == v.fval)
	case v.isFP:
		return false
	case isFPType(to):
		x := new(big.Float).SetInt(intValue(v, from))
		w, _ := v.convert(from, to)
		return to == TypeLongDouble || x.Cmp(big.NewFloat(w.fval)) == 0
	}
	width := intBits(to)
	switch {
	case to == TypeBool:
		width = 1
	case bits != nil:
		width = bits.BitWidth
	}
	least, end := new(big.Int), new(big.Int).Lsh(big.NewInt(1), uint(width))
	if !isUnsignedType(to) {
		end.Rsh(end, 1)
		least.Neg(end)
	}
	x := intValue(v, from)
	return x.Cmp(least) >= 0 && x.Cmp(end) < 0
}

// isSignalingNaN reports whether v is a signaling NaN.
func isSignalingNaN(v float64) bool {
	return math.IsNaN(v) && math.Float64bits(v)&(1<<51) == 0
}

// integerConstant reports whether the type-checked expression n has the form
// of an integer constant expression as GCC sees it (C2X 6.6p8), and, if it is
// evaluated, that no operation in it overflows. That it has a value is for
// evalConst to say.
func (st *symTable) integerConstant(n *Node, evaluated bool) bool {
	if !isIntegerType(n.Type) {
		return false
	}
	all := func(nodes ...*Node) bool {
		for _, c := range nodes {
			if !st.integerConstant(c, evaluated) {
				return false
			}
		}
		return true
	}
	switch n.Kind {
	case KindNum, KindCharLit:
		return true
	case KindCast:
		c := n.Children[0]
		if isFPType(c.Type) {
			_, named := st.constexprValue(c)
			return c.Kind == KindFNum || named
		}
		return all(c)
	case KindUnary:
		return all(n.Children...) && !(evaluated && n.Op == "-" && st.overflows(n))
	case KindBinOp:
		return all(n.Children...) && !(evaluated && st.overflows(n))
	case KindLogAnd, KindLogOr:
		l, ok := st.evalConst(n.Children[0])
		decided := ok && l.isTrue() == (n.Kind == KindLogOr)
		return all(n.Children[0]) && st.integerConstant(n.Children[1], evaluated && !decided)
	case KindTernary:
		c, ok := st.evalConst(n.Children[0])
		return all(n.Children[0]) && st.integerConstant(n.Children[1], evaluated && ok && c.isTrue()) &&
			st.integerConstant(n.Children[2], evaluated && ok && !c.isTrue())
	case KindCondValue: // of "a ?: b", which is the condition
		return true
	case KindVar, KindFieldAccess, KindDeref, KindCompoundLit:
		_, ok := st.constexprValue(n)
		return ok
	case KindIndexExpr, KindArrayVar, KindArray2D:
		return false
	}
	_, ok := st.evalConst(n) // sizeof, a builtin
	return ok
}

// overflows reports whether the value of n, a unary minus or a binary operator
// with constant integer operands, is out of the range of its signed type.
func (st *symTable) overflows(n *Node) bool {
	t := n.Type
	if isUnsignedType(t) {
		return false
	}
	var x [2]*big.Int
	for i, c := range n.Children {
		v, ok := st.evalConst(c)
		if v, ok = v.convert(c.Type, t); !ok {
			return false
		}
		x[i] = intValue(v, t)
	}
	r := new(big.Int)
	switch {
	case n.Kind == KindUnary:
		r.Neg(x[0])
	case n.Op == "+":
		r.Add(x[0], x[1])
	case n.Op == "-":
		r.Sub(x[0], x[1])
	case n.Op == "*":
		r.Mul(x[0], x[1])
	case n.Op == "/" && x[1].Sign() != 0:
		r.Quo(x[0], x[1])
	default:
		return false
	}
	end := new(big.Int).Lsh(big.NewInt(1), uint(intBits(t)-1))
	return r.Cmp(end) >= 0 || r.Cmp(new(big.Int).Neg(end)) < 0
}

// ── values ────────────────────────────────────────────────────────────────

// constexprValue returns the value of the lvalue n if it is a constexpr object
// of scalar type, or such a member of one.
func (st *symTable) constexprValue(n *Node) (constVal, bool) {
	none := constVal{}
	if !st.constexprs || n.Type == TypeStruct || n.Type == TypeIntArray || n.Type == TypeVoid || !st.isConstexpr(n) {
		return none, false
	}
	plan, off, f, ok := st.constPart(n)
	if !ok {
		return none, false
	}
	if v, ok := plan.valueAt(off, typeOf(n), f, st); ok {
		return v, true
	}
	// A member that the initializer does not mention is zero. Of a union that
	// is the first one.
	size, _, err := layoutOf(typeOf(n), st.structDefs)
	lo, hi := off*8, (off+size)*8
	if f != nil {
		lo, hi = lo+f.BitOffset, lo+f.BitOffset+f.BitWidth
	}
	if l, _ := plan.covering(lo, hi, st); err != nil || l != nil || !st.firstMembers(n) {
		return none, false
	}
	return constVal{isFP: isFPType(n.Type)}, true
}

// isConstexpr reports whether n designates a constexpr object or a member of
// one, but not an element of an array.
func (st *symTable) isConstexpr(n *Node) bool {
	switch n = namedObject(n); n.Kind {
	case KindVar:
		e := st.lookup(n.Name)
		return e != nil && e.constexpr
	case KindCompoundLit:
		return n.Constexpr
	case KindFieldAccess:
		base := n.Children[0]
		if n.Op == "->" {
			if base.Kind != KindAddrOf {
				return false
			}
			base = base.Children[0]
		}
		return st.isConstexpr(base)
	}
	return false
}

// firstMembers reports whether every member of a union in the designation n is
// the first one of the union.
func (st *symTable) firstMembers(n *Node) bool {
	n = namedObject(n)
	if n.Kind != KindFieldAccess {
		return true
	}
	base := n.Children[0]
	tag := typeOf(base).Tag
	if n.Op == "->" {
		base = base.Children[0]
		tag = typeOf(base).Tag
	}
	return st.firstMember(tag, n.Name) && st.firstMembers(base)
}

// firstMember is firstMembers for the member name of the struct or union tag,
// which may be one of an unnamed member.
func (st *symTable) firstMember(tag, name string) bool {
	sd := st.structDefs[tag]
	if sd == nil {
		return false
	}
	for i, f := range sd.Fields {
		def := st.structDefs[f.StructTag]
		inner := f.Name == "" && f.Type == TypeStruct && def != nil && def.FindFieldDeep(name, st.structDefs) != nil
		if f.Name == name || inner {
			return (!sd.IsUnion || i == 0) && (!inner || st.firstMember(f.StructTag, name))
		}
	}
	return false
}

// foldConstexprRead makes n, if it reads a constexpr object, have the value of
// the object also where the program has not run its declaration: "goto" can
// jump over that.
func (st *symTable) foldConstexprRead(n *Node) {
	switch n.Kind {
	case KindVar, KindFieldAccess, KindDeref:
	default:
		return
	}
	v, ok := st.constexprValue(n)
	if !ok || is128(n.Type) || v.cplx || v.isAddr() {
		return
	}
	if v.isFP {
		n.Folded = &Node{Pos: n.Pos, Kind: KindFNum, FVal: v.fval, Type: n.Type}
	} else {
		n.Folded = &Node{Pos: n.Pos, Kind: KindNum, Val: int(v.ival), Type: n.Type}
	}
}

// constexprEntry gives the entry e of the constexpr object decl its value: the
// folded plan. An automatic scalar has no plan yet.
func (st *symTable) constexprEntry(e *symEntry, decl *Node, errs *[]string) {
	if !decl.Constexpr || len(decl.Children) == 0 {
		return
	}
	st.constexprs, e.constexpr = true, true
	e.init = decl.Init
	if e.init == nil {
		e.init = &initPlan{Leaves: []initLeaf{{Type: decl.Type, Tag: decl.StructTag, Expr: decl.Children[0]}}}
		e.init.foldConstexpr(decl, st, errs)
	}
}

// roundsLongDouble reports whether the digits of a long double constant say
// more than the double that gaston keeps of it.
func roundsLongDouble(digits string, v float64) bool {
	if math.IsInf(v, 0) {
		return true
	}
	x, _, err := big.ParseFloat(digits, 0, 113, big.ToNearestEven)
	return err == nil && x.Cmp(big.NewFloat(v)) != 0
}

// roundedOp reports whether the long double operation "a op b" with the result
// v, a double, has another result with all bits of the type.
func roundedOp(op string, a, b constVal, v float64) bool {
	if v == 0 && op == "*" || math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	if a.rounded || b.rounded {
		return true
	}
	x, y := big.NewFloat(a.fval), big.NewFloat(b.fval)
	r := new(big.Float).SetPrec(113)
	switch op {
	case "+":
		r.Add(x, y)
	case "-":
		r.Sub(x, y)
	case "*":
		r.Mul(x, y)
	case "/":
		r.Quo(x, y)
	}
	return r.Cmp(big.NewFloat(v)) != 0
}
