package main

import (
	"fmt"
	"slices"
	"strings"
)

// Declarations: what the specifiers and declarators of grammar.y mean. Every
// place that names a type (variables, members, parameters, typedefs,
// prototypes, casts, sizeof) uses the same two rules, so a declarator is
// recorded as the list of its derivations and turned into a type here.

// DeclSpec holds declaration specifiers: a storage class, qualifiers,
// attributes and a type, in any order.
type DeclSpec struct {
	BaseType   *CType // set by endSpecifiers
	IsTypedef  bool
	IsStatic   bool
	IsExtern   bool
	automatic  string // "register" or "auto", if specified
	nStorage   int    // the number of storage-class specifiers
	IsInline   bool
	noreturn   bool
	quals      qualifiers
	attrs      declAttrs
	keywords   map[int]int // how often each arithmetic type keyword occurs
	named      *CType      // struct, enum, typedef name or typeof
	nNamed     int
	enumDef    []*Node // the constants of the enum defined here
	isTagged   bool    // named is a struct, union or enum specifier
	isAnon     bool    // named is a struct or union defined here without a tag
	tagDef     bool    // named is a struct, union or enum defined here
	stdPrefix  bool    // "[[a]]" stands in front of the specifiers (stdDecl)
	fixedEnum  bool    // named is an enum with an underlying type
	isAuto     bool    // __auto_type, or auto in C2X: the type is that of the initializer
	autoWord   string  // which of them
	autos      int     // how often "auto" was specified
	constexprs int     // how often "constexpr" was: see constexpr23.go
	thread     string  // _Thread_local, if specified inside parentheses
	sizes      []*Node // of the variable length arrays in typeof(type)
	newTag     string  // "'struct s' defined" or declared, by these specifiers

	// The typedef names so far that name the type itself, and whether they
	// have the attribute transparent_union: see transparentName.
	plainNames      int
	transparentName bool
}

// specifier adds one specifier to a DeclSpec.
type specifier func(*DeclSpec)

// declAttrs are the attributes that reach the grammar: those of a struct or
// union type, "packed" anywhere, and _Alignas. attrs.go handles the others.
// align is the strictest of all alignments given, alignas that of _Alignas.
type declAttrs struct {
	packed  bool
	align   int
	alignas int
	mode    int // index into machineModes plus one, 0 without the attribute
	// enumMode is the mode of the enumerated type that is defined here: the
	// last one, or the first that no enumerated type can have.
	enumMode int

	ofEnum       bool       // packed stands behind enum or behind the body of one: the type's, not what is declared with it
	afterKeyword bool       // from "struct [[a]]": see stdTagOnly
	late         []declAttr // of a parameter: see paramType
	nodiscard    *string    // the reason, "" for none: of a struct, union or enum, see unusedresult.go
	tagVis       bool       // "[[gnu::visibility(v)]]" behind struct, union or enum: see tagVisibility

	// transparent is the attribute "transparent_union" of a union type or a
	// typedef name, and transparentNo one that says nothing where it stands:
	// transparentunion.go.
	transparent, transparentNo bool

	said []declAttr // all of a struct, union or enum: hasattr.go
}

func (a *declAttrs) add(b declAttrs) {
	a.mode = addMode(a.mode, b.mode)
	if b.enumMode != 0 && (a.enumMode == 0 || attrModeOf(a.enumMode).class == modeInt) {
		a.enumMode = b.enumMode
	}
	a.packed = a.packed || b.packed
	a.ofEnum = a.ofEnum || b.ofEnum
	a.late = append(a.late, b.late...)
	a.said = append(a.said[:len(a.said):len(a.said)], b.said...)
	if b.nodiscard != nil {
		a.nodiscard = b.nodiscard
	}
	a.transparent = a.transparent || b.transparent
	a.transparentNo = a.transparentNo || b.transparentNo
	a.align = max(a.align, b.align)
	a.alignas = max(a.alignas, b.alignas)
}

// addType is add for the attributes of a type, where the last "aligned"
// counts; of those of a variable or a member it is the strictest.
func (a *declAttrs) addType(b declAttrs) {
	align := a.align
	a.add(b)
	if a.align = b.align; b.align == 0 {
		a.align = align
	}
}

// msStruct reports whether the attributes of a struct or union ask for the
// Microsoft layout of bit-fields.
func (a declAttrs) msStruct() bool {
	for _, s := range a.said {
		if s.name == "ms_struct" {
			return true
		}
	}
	return false
}

// structSpec is a struct, union or enum specifier.
type structSpec struct {
	typ    *CType
	isAnon bool
	isDef  bool      // a struct or union defined here
	attrs  declAttrs // written after a tag that is only referred to
	enum   []*Node   // the constants of an enum defined here
	fixed  bool      // an enum with an underlying type: see enum23.go
	newTag string    // see declaredTag
}

func keywordSpecifier(tok int) specifier {
	return func(ds *DeclSpec) {
		if ds.keywords == nil {
			ds.keywords = make(map[int]int)
		}
		ds.keywords[tok]++
	}
}

func typeSpecifier(ct *CType) specifier {
	return func(ds *DeclSpec) { ds.named = ct; ds.nNamed++ }
}

// typeofExpression is typeof(e), or typeof_unqual(e) if unqual is set, which
// begins at mark (notEvaluated). As in
// gcc, e is evaluated if its type is variably modified, like the bounds of a
// type name; only one that does something needs it. gcc has the type of
// "&a" for a variable length array a pass for one that is not.
func (l *lexer) typeofExpression(mark int, e *Node, unqual bool) specifier {
	if !l.atFileScope() && len(l.scope.protos) == 0 && e.Kind != KindAddrOf && hasEffect(e) && variablyModified(l.typeofQuietly(e), l.sym.structDefs) {
		size := &Node{Kind: KindVarDecl, Type: TypeUnsignedLong, Name: fmt.Sprint(sizeVarPrefix, l.sizeVars), Op: ofTypeof, Pos: e.Pos}
		l.sizeVars++
		zero := &Node{Kind: KindNum, Type: TypeUnsignedLong, Pos: e.Pos}
		size.Children = []*Node{{Kind: KindCommaExpr, Quiet: true, Pos: e.Pos, Children: []*Node{e.clone(), zero}}}
		e.Unqual = unqual
		return typeofName(&TypeName{CT: &CType{Kind: TypeTypeof, TypeofExpr: e}, sizes: []*Node{size}}, false)
	}
	l.notEvaluated(mark)
	return typeofOperand(e, unqual)
}

// ofTypeof marks the variable that stands for the evaluation of the operand of
// typeof.
const ofTypeof = "typeof"

// inMemberType returns those of sizes, which the type of a member has, that
// are evaluated there. gcc 13 does not evaluate the operand of a typeof there:
// the size of its type is known already, unless the operand itself computes it.
func inMemberType(sizes []*Node) []*Node {
	return slices.DeleteFunc(sizes, func(n *Node) bool { return n.Op == ofTypeof && !setsSize(n.Children[0]) })
}

// setsSize reports whether evaluating n computes the size of an array type.
func setsSize(n *Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case KindVarDecl:
		if strings.HasPrefix(n.Name, sizeVarPrefix) && len(n.Children) > 0 {
			return true
		}
	case KindAssign:
		if to := n.Children[0]; to.Kind == KindVar && strings.HasPrefix(to.Name, sizeVarPrefix) {
			return true
		}
	}
	return slices.ContainsFunc(n.Children, setsSize)
}

// typeofQuietly returns the type of e. What is wrong with e is reported where
// the type is used.
func (l *lexer) typeofQuietly(e *Node) *CType {
	defer l.inFunctionBody()()
	n := ctNode(KindCast, &CType{Kind: TypeTypeof, TypeofExpr: e.clone()}, "")
	var ignored []string
	resolveOperand(n.TypeofExpr, l.sym, &ignored)
	resolveTypeof(n, l.sym, &ignored)
	return typeOf(n)
}

// declaresFunction reports whether n, which the parser has just built, declares
// a function: "extern __typeof__(f) g;" is a variable until resolveTypeof
// looks at it.
func (l *lexer) declaresFunction(n *Node) bool {
	if n.Kind != KindVarDecl || n.Type != TypeTypeof || n.AutoType {
		return n.Kind == KindFunDecl
	}
	defer l.inFunctionBody()()
	p := ctNode(KindCast, ptrCType(&CType{Kind: TypeTypeof, TypeofExpr: n.TypeofExpr.clone()}), "")
	var ignored []string
	resolveOperand(p.TypeofExpr, l.sym, &ignored)
	resolveTypeof(p, l.sym, &ignored)
	ct := typeOf(p)
	return len(ignored) == 0 && ct.Pointee != nil && ct.Pointee.IsFuncType
}

// hasEffect reports whether evaluating n may do more than give a value.
func hasEffect(n *Node) bool {
	switch n.Kind {
	case KindAssign, KindCompoundAssign, KindPostInc, KindPostDec, KindPreInc, KindPreDec,
		KindCall, KindFuncPtrCall, KindIndirectCall, KindStmtExpr, KindVAArg:
		return true
	case KindSizeof, KindAlignof:
		return false
	}
	return slices.ContainsFunc(n.Children, func(c *Node) bool { return c != nil && hasEffect(c) })
}

// autoSpecifier is __auto_type. Only declare gives it a meaning; BaseType is
// int for the declarations that it rejects.
func autoSpecifier(ds *DeclSpec) {
	ds.named, ds.isAuto, ds.autoWord = leafCType(TypeInt), true, "__auto_type"
	ds.nNamed++
}

// noAutoType rejects __auto_type where no variable with an initializer is
// declared.
func (l *lexer) noAutoType(ds *DeclSpec) {
	if ds.isAuto {
		l.Error("'" + ds.autoWord + "' requires an initialized data declaration")
	}
}

// autoType returns the type of the variable that d declares with __auto_type:
// that of its initializer, which semcheck resolves like typeof.
func (l *lexer) autoType(g *declGroup, d *Declarator) *CType {
	ds := g.spec
	l.checkUnderspecified(ds, d)
	switch {
	case len(g.nodes) > 0:
		l.Error("'" + ds.autoWord + "' may only be used with a single declarator")
	case len(d.derivs) > 0:
		l.Error("'" + ds.autoWord + "' requires a plain identifier as declarator")
	case ds.IsTypedef || d.Init == nil:
		l.Error("'" + ds.autoWord + "' requires an initialized data declaration")
	case d.Init.Kind == KindInitList:
		l.Error("'" + ds.autoWord + "' requires an initializer that is an expression")
	default:
		return qualified(&CType{Kind: TypeTypeof, TypeofExpr: d.Init.clone()}, ds.quals)
	}
	return ds.BaseType
}

func (s *structSpec) specifier() specifier {
	return func(ds *DeclSpec) {
		ds.named, ds.isTagged, ds.isAnon, ds.enumDef = s.typ, true, s.isAnon, s.enum
		ds.tagDef = s.isDef || s.enum != nil
		ds.fixedEnum = s.fixed
		ds.nNamed++
		ds.attrs.add(s.attrs)
	}
}

func attrSpecifier(a declAttrs) specifier {
	return func(ds *DeclSpec) { ds.attrs.add(a) }
}

// alignSpecifier is the specifier _Alignas(n).
func (l *lexer) alignSpecifier(n int) specifier {
	if l.loose {
		l.loose = false
		l.Error("requested alignment is not an integer constant")
	}
	if n < 0 || n&(n-1) != 0 {
		l.Error("requested alignment is not a positive power of 2")
		n = 0
	}
	return attrSpecifier(declAttrs{align: n, alignas: n})
}

// alignOf returns the alignment of a type for the operator or specifier what.
func (l *lexer) alignOf(tn *TypeName, what string) int {
	return l.constIntExpr(l.sizedType(l.fixedType(tn), what).node(KindAlignof))
}

// checkAlignas checks that _Alignas does not reduce the alignment of an object
// or member (C11 6.7.5p4).
func (l *lexer) checkAlignas(name string, ct *CType, attrs declAttrs) {
	if attrs.alignas == 0 || l.incomplete(ct) != "" && ct.Kind != TypeIntArray {
		return
	}
	if natural, err := l.foldInt(ctNode(KindAlignof, ct, "")); err == "" && attrs.alignas < natural {
		l.Error(fmt.Sprintf("_Alignas cannot reduce the alignment of '%s'", name))
	}
}

// noAlignas rejects _Alignas in the declaration of what.
func (l *lexer) noAlignas(ds *DeclSpec, what string) {
	if ds.attrs.alignas > 0 {
		l.Error("alignment specified for " + what)
	}
}

func (ds *DeclSpec) with(s specifier) *DeclSpec {
	s(ds)
	return ds
}

// endSpecifiers determines the type once all specifiers are known.
func (l *lexer) endSpecifiers(ds *DeclSpec) *DeclSpec {
	l.longLongType(ds)
	switch {
	case ds.nNamed > 1 || ds.nNamed == 1 && len(ds.keywords) > 0:
		l.Error("two or more data types in declaration specifiers")
		ds.BaseType = ds.named
	case ds.nNamed == 1:
		ds.BaseType = ds.named
	case len(ds.keywords) == 0 && ds.inferType():
		ds.BaseType = ds.named
	case len(ds.keywords) == 0:
		l.implicitInt()
		ds.BaseType = leafCType(TypeInt)
	default:
		ct := arithmeticType(ds.keywords)
		if ct == nil {
			l.Error(invalidSpecifiers(ds.keywords))
			ct = leafCType(TypeInt)
		}
		l.complexSpecifier(ds, ct)
		ds.BaseType = ct
	}
	switch {
	case ds.enumDef == nil:
	case ds.fixedEnum:
		if ds.attrs.packed || ds.attrs.enumMode != 0 {
			l.ignoredEnumAttrs()
		}
	case ds.attrs.enumMode != 0: // also if it is packed
		l.enumInMode(ds.named, ds.enumDef, attrModeOf(ds.attrs.enumMode))
	case ds.attrs.packed && ds.attrs.ofEnum:
		ds.named.setEnumKind(enumKind(ds.enumDef, true))
	}
	if ds.quals&qualRestrict != 0 && !isPtrType(ds.BaseType.Kind) && ds.BaseType.Kind != TypeTypeof && ds.autoWord != "auto" {
		l.Error("invalid use of 'restrict'")
		ds.quals &^= qualRestrict
	}
	if ds.quals&qualAtomic != 0 && !l.canBeAtomic(ds.BaseType) {
		ds.quals &^= qualAtomic
	}
	ds.BaseType = qualified(ds.BaseType, ds.quals)
	if ds.nStorage > 1 {
		l.Error("multiple storage classes in declaration specifiers")
	}
	l.checkConstexprSpecifiers(ds)
	return ds
}

// arithmeticType returns the type denoted by a multiset of type keywords
// (C11 6.7.2p2), or nil if there is none.
func arithmeticType(count map[int]int) *CType {
	if count[COMPLEX] > 0 {
		return complexSpecifiers(count)
	}
	long, signed, unsigned := count[LONG], count[SIGNED] > 0, count[UNSIGNED] > 0
	base := INT
	bases := 0
	for tok, n := range count {
		if n > 1 && (tok != LONG || n > 2) {
			return nil
		}
		switch tok {
		case VOID, CHAR, SHORT, INT, FLOAT, DOUBLE, INT128, BOOL:
			if tok == INT && count[SHORT] > 0 {
				continue // "short int"
			}
			base = tok
			bases++
		}
	}
	if bases > 1 || signed && unsigned {
		return nil
	}
	pick := func(s, u TypeKind) *CType {
		if unsigned {
			return leafCType(u)
		}
		return leafCType(s)
	}
	if long > 0 {
		switch {
		case base == INT:
			ct := pick(TypeLong, TypeUnsignedLong)
			ct.Alt = long > 1
			return ct
		case base == DOUBLE && long == 1 && !signed && !unsigned:
			return longDoubleCType()
		}
		return nil
	}
	switch base {
	case INT:
		return pick(TypeInt, TypeUnsignedInt)
	case SHORT:
		return pick(TypeShort, TypeUnsignedShort)
	case INT128:
		return pick(TypeInt128, TypeUint128)
	case CHAR:
		if signed {
			return leafCType(TypeSignedChar)
		}
		return pick(TypeChar, TypeUnsignedChar)
	}
	if signed || unsigned {
		return nil
	}
	switch base {
	case VOID:
		return leafCType(TypeVoid)
	case BOOL:
		return leafCType(TypeBool)
	case FLOAT:
		return leafCType(TypeFloat)
	}
	return leafCType(TypeDouble)
}

// derivation is one step from the type of a declared name to the type its
// specifiers give: "pointer to", "array of" or "function returning".
type derivation struct {
	kind   TypeKind   // TypePtr, TypeIntArray or TypeFuncPtr
	bound  *Node      // array: the bound, nil for "[]"
	inside bool       // array: "[static n]" or "[const n]"
	quals  qualifiers // pointer, or array parameter as a pointer: "* const", "[const n]"
	star   bool       // array: "[*]"
	align  int        // pointer or array: of "* __attribute__((aligned(n)))", 0 without it (attrtype.go)
	vector int        // "vector_size" behind the "*", or in brackets behind another derivation, as in declAttrs.mode
	packed bool       // pointer: "packed" stands behind the "*", where it says nothing
	params []*Node    // function
	names  []*Node    // function: the identifier list of an old-style declarator, see oldc.go
	old    bool       // function: that of an old-style definition, whose names are no longer here
	empty  bool       // function: "()", in a mode where that is no prototype
}

// Declarator is a declared name (empty in a type name or an unnamed parameter)
// with its derivations, the one applied to the name first.
type Declarator struct {
	pos      srcPos
	Name     string
	derivs   []derivation
	attrs    declAttrs
	Init     *Node       // initializer
	initDefs []*Node     // what is to be defined right in front of that: see endPart
	own      *symEntry   // what the name is in its initializer, and
	hides    *symEntry   // what it was before: see beginInit
	groups   []typeGroup // the attributes of types in its parentheses (attrplace.go)
	width    *int        // bit-field width
	label    *asmLabel
	grouped  bool      // "(declarator)" with nothing behind it yet (stdattr.go)
	seq      int       // see underspec.go
	as       *symEntry // what the name was before
}

func (d *Declarator) derive(dv ...derivation) *Declarator {
	d.derivs = append(d.derivs, dv...)
	d.grouped = false
	return d
}

// funcDeriv makes the derivation "function with these parameters".
func (l *lexer) funcDeriv(params []*Node) derivation {
	for _, p := range params {
		if p.Type == TypeVoid && p.CT == nil && p.Name != "..." && (len(params) > 1 || p.Name != "") {
			l.Error("parameter has type void")
		}
	}
	if len(params) == 1 && params[0].Type == TypeVoid && params[0].Name == "" {
		// "(void)" for no parameters is the type void itself (C11 6.7.6.3p10).
		if p := params[0]; p.IsRegister || typeOf(p).Enum == "" && typeOf(p).quals() != 0 {
			l.Error("'void' as only parameter may not be qualified")
		}
	}
	return derivation{kind: TypeFuncPtr, params: params, empty: len(params) == 0 && !emptyIsVoid()}
}

// declContext is what a declarator is part of.
type declContext int

const (
	inVariable declContext = iota
	inParam
	inMember
	inTypedef
	inTypeName
)

// pointerTo returns the type "pointer to ct".
func pointerTo(ct *CType) *CType {
	if ct.IsFuncType {
		return &CType{Kind: TypeFuncPtr, Pointee: ct}
	}
	return ptrCType(ct)
}

// declared returns the type that the specifiers ds and the declarator d give
// to the declared name, like declaredType, in the machine mode that the
// attribute "mode" names, if they have it.
func (l *lexer) declared(ds *DeclSpec, d *Declarator, ctx declContext) (ct *CType, sizes []*Node) {
	if len(ds.sizes) > 0 { // from typeof(int[n]): evaluated once
		before := ds.sizes
		ds.sizes = nil
		defer func() { sizes = append(before, sizes...) }()
	}
	l.duplicateQuals(ds, d)
	attrs := ds.attrs
	attrs.add(d.attrs)
	if attrs.packed && !attrs.ofEnum && (ctx == inVariable || ctx == inParam || ctx == inTypedef) {
		l.warn("'packed' attribute ignored") // gcc: it is for a member and for a type
	}
	name := "type name"
	if d.Name != "" {
		name = "'" + d.Name + "'"
	}
	if attrs.transparentNo || attrs.transparent && ctx != inTypedef {
		l.warn("'transparent_union' attribute ignored")
	}
	if attrs.mode == 0 {
		base := ds.BaseType
		if ds.IsExtern && ctx == inVariable && !l.atFileScope() {
			// A declaration with linkage in a block is moved to file scope
			// (resolveBlockScopes), where what its typeof names in the
			// function is not in scope: the type is needed now.
			defer l.inFunctionBody()()
			base = l.typeofNow(base, name)
		}
		return l.declaredType(base, d, ctx)
	}
	// The mode needs the type now, not in semcheck.
	ct, sizes = l.declaredType(l.typeofNow(ds.BaseType, name), d, ctx)
	mode := attrModeOf(attrs.mode)
	if ds.isAuto {
		l.Error("attribute 'mode' with __auto_type is not supported")
		return ct, sizes
	}
	if ctx == inParam && ct.Kind == TypeIntArray {
		// The parameter is a pointer, and the mode is checked for that.
		l.modeType(ptrCType(ct.Pointee), mode)
		return ct, sizes
	}
	return l.modeType(ct, mode), sizes
}

// modeIntKind returns the integer type of the given size in bytes.
func modeIntKind(size int, unsigned bool) TypeKind {
	kinds := map[int][2]TypeKind{1: {TypeSignedChar, TypeUnsignedChar}, 2: {TypeShort, TypeUnsignedShort},
		4: {TypeInt, TypeUnsignedInt}, 8: {TypeLong, TypeUnsignedLong}, 16: {TypeInt128, TypeUint128}}
	if unsigned {
		return kinds[size][1]
	}
	return kinds[size][0]
}

// enumInMode gives the enum ct, which is defined with the given constants, the
// integer type of the machine mode m: an unsigned one unless a constant is
// negative. The constants keep their types.
func (l *lexer) enumInMode(ct *CType, constants []*Node, m machineMode) {
	if m.class != modeInt {
		l.Error("cannot use mode '" + m.name + "' for enumerated types")
		return
	}
	negative := slices.ContainsFunc(constants, func(c *Node) bool { return c.Val < 0 })
	kind := modeIntKind(m.size, !negative)
	for _, c := range constants {
		if v := int64(c.Val); m.size < 8 && canonConst(v, kind) != v {
			l.Error("specified mode too small for enumerated values")
			return
		}
	}
	ct.setEnumKind(kind)
}

// modeType returns ct in the machine mode m, as gcc has it: the mode gives
// the width, and ct says whether the type is an integer, a floating or a
// complex type and whether it is signed. Qualifiers and an alignment stay.
// A pointer only takes the mode it has. Other types have no modes.
func (l *lexer) modeType(ct *CType, m machineMode) *CType {
	if m.class == modeVector {
		return l.vectorOfType(ct, m)
	}
	out := *ct
	out.Alt = false
	intKind := func(kind TypeKind) TypeKind {
		return modeIntKind(m.size, isUnsignedType(kind)) // signed also for the parts of a complex floating type
	}
	fpType := func() *CType {
		switch m.size {
		case 4:
			return leafCType(TypeFloat)
		case 8:
			return leafCType(TypeDouble)
		}
		if useLongDouble64 {
			l.Error("machine mode '" + m.name + "' is not supported with -mlong-double-64")
		}
		return longDoubleCType()
	}
	_, scalar := scalarSize(ct.Kind)
	switch {
	case ct.IsFuncType || ct.Kind == TypeBool || ct.Kind == TypeVoid:
	case isPtrType(ct.Kind):
		if m.class != modeInt || m.size != 8 {
			l.Error("invalid pointer mode '" + m.name + "'")
		}
		return ct
	case isComplexCT(ct):
		var part *CType
		switch m.class {
		case modeComplexInt:
			part = leafCType(intKind(partKind(ct.Tag)))
		case modeComplexFloat:
			part = fpType()
		}
		if part != nil {
			out.Tag = complexCType(part).Tag
			return &out
		}
	case !scalar:
	case isFPType(ct.Kind):
		if m.class == modeFloat {
			fp := fpType()
			out.Kind, out.Alt = fp.Kind, fp.Alt
			return &out
		}
	case m.class == modeInt:
		if out.Kind = intKind(ct.Kind); ct.Enum != "" {
			// An enumerated type of its own, the same wherever the enum has
			// this mode.
			out.Enum = fmt.Sprint(ct.Enum, enumInMode, 8*m.size, " bits")
		}
		return &out
	}
	if ct.Enum != "" && scalar {
		l.Error("cannot use mode '" + m.name + "' for enumerated types")
		return ct
	}
	l.Error("mode '" + m.name + "' applied to inappropriate type")
	return ct
}

// declaredType returns the type that base and the declarator d give to the
// declared name. The bounds of variable length arrays are evaluated where the
// declaration is: sizes are the declarations of the variables that hold the
// sizes of these types (see CType.SizeVar).
func (l *lexer) declaredType(base *CType, d *Declarator, ctx declContext) (ct *CType, sizes []*Node) {
	name := "type name"
	if d.Name != "" {
		name = "'" + d.Name + "'"
	}
	derives := func(kind TypeKind) bool {
		return slices.ContainsFunc(d.derivs, func(dv derivation) bool { return dv.kind == kind })
	}
	// An array of variable length arrays is one too, with a size to compute.
	ofVLAs := derives(TypeIntArray) && base.Kind == TypeTypeof && !l.atFileScope() && isVLA(l.typeofQuietly(base.TypeofExpr))
	if ctx == inParam || derives(TypeFuncPtr) || ofVLAs {
		base = l.typeofNow(base, name)
	}
	ct = base
	for i := len(d.derivs) - 1; i >= 0; i-- {
		dv := d.derivs[i]
		ct = l.groupType(d, i+1, ct, name)
		switch dv.kind {
		case TypePtr:
			if dv.quals&qualRestrict != 0 && ct.IsFuncType {
				l.Error("invalid use of 'restrict'")
			}
			if dv.packed {
				l.packedIgnored(pointerTo(l.typeofNow(ct, name)))
			}
			if dv.vector != 0 {
				ct = l.vectorOfType(l.typeofNow(ct, name), attrModeOf(dv.vector))
			}
			ct = alignedType(qualified(pointerTo(ct), dv.quals), dv.align)
		case TypeFuncPtr:
			if ct.IsFuncType || ct.Kind == TypeIntArray {
				l.Error(fmt.Sprintf("%s declared as function returning a function or an array", name))
			}
			l.namesOnly(dv)
			l.strictDeclarator(dv)
			ct = funcTypeCType(ct, dv.params)
			ct.Fn.NoProto = ct.Fn.NoProto || len(dv.names) > 0 || dv.old
		case TypeIntArray:
			l.arrayElement(ct)
			if ct.IsFuncType {
				l.Error(fmt.Sprintf("%s declared as array of functions", name))
			} else if why := l.incomplete(ct); why != "" {
				l.Error(fmt.Sprintf("array %s has elements of incomplete type: %s", name, why))
			} else if ct.Align > 0 && sizeVarOf(ct, l.sym.structDefs) == "" {
				switch size := sizeofCT(ct, l.sym.structDefs); {
				case ct.Align > size:
					l.Error(fmt.Sprintf("array %s has elements that are aligned to more than their size", name))
				case size%ct.Align != 0:
					l.Error(fmt.Sprintf("array %s has elements whose size is not a multiple of their alignment", name))
				}
			}
			decays := i == 0 && ctx == inParam
			inProto := (ctx == inParam || ctx == inMember) && len(l.scope.protos) > 0
			if dv.star && inProto {
				l.scope.protos[len(l.scope.protos)-1].star = true // no function definition has it: see beginBody
			}
			if (dv.inside || dv.star && ctx != inParam && !inProto) && !decays {
				l.Error("'static', a qualifier or '*' in an array bound outside a parameter")
			}
			n, isConst := -1, true
			if dv.bound != nil {
				n, isConst = l.tryConstInt(dv.bound)
				if l.lax == laxOperand && (n < 0 || ctx == inMember || l.atFileScope() && (ctx == inVariable || ctx == inTypedef)) {
					// Else gcc has an array of variable length here.
					if isConst = true; n >= 0 && l.atFileScope() {
						l.pedantic(variableSize + d.Name + "' at file scope")
					}
				}
				l.variableBound(d, isConst)
				if isConst {
					switch {
					case !l.overflowed:
					case l.atFileScope() && ctx != inParam:
						l.Error(fmt.Sprintf("size of array %s is the result of an operation that overflows", name))
					case warnOpts.enabled("pedantic"):
						l.pedantic(constantOverflow)
					}
					l.arrayBound(d, n)
				}
			}
			// The bounds of a type name in a parameter list are like those of
			// a parameter.
			inList := ctx == inTypeName && len(l.scope.protos) > 0
			if (ctx == inParam || inList) && !isConst {
				l.checkBound(dv.bound, name)
				if decays {
					// The parameter is a pointer, and its bound is evaluated
					// on entry to the function all the same.
					_, size := l.variableArray(ct, dv.bound)
					size.Name = boundVarPrefix + strings.TrimPrefix(size.Name, sizeVarPrefix)
					sizes = append(sizes, size)
				}
			}
			switch {
			case dv.bound != nil && isConst && n < 0:
				l.Error(fmt.Sprintf("size of array %s is negative", name))
				ct = arrayCType(ct, 1)
			case decays && dv.quals != 0:
				ct = qualified(ptrCType(ct), dv.quals)
			case decays:
				// A pointer: the bound does not matter.
				ct = arrayCType(ct, max(n, 0))
			case dv.star:
				// Only in a prototype, where nothing asks for the size.
				ct = &CType{Kind: TypeIntArray, Pointee: ct, Len: -1, SizeVar: "*"}
			case dv.bound == nil && sizeVarOf(ct, l.sym.structDefs) != "":
				// An array of unknown bound of variable length arrays: an
				// incomplete type, which a pointer may point to.
				ct = &CType{Kind: TypeIntArray, Pointee: ct, Len: -1}
			case isConst && sizeVarOf(ct, l.sym.structDefs) == "":
				ct = arrayCType(ct, n)
				if _, _, err := layoutOf(ct, l.sym.structDefs); err == errTooLarge {
					l.Error(fmt.Sprintf("size of array %s is too large", name))
					ct = arrayCType(ct.Pointee, 1)
				}
			case ctx == inMember && (!l.atFileScope() || len(l.scope.protos) > 0) && (sizeVarOf(ct, l.sym.structDefs) != "" || l.atRunTime(dv.bound)):
				// In a function or its parameter list: GNU C, see vmlayout.go.
				var size *Node
				ct, size = l.variableArray(ct, dv.bound)
				sizes = append(sizes, size)
			case ctx == inMember || l.atFileScope() && ctx != inParam && !inList:
				ct = arrayCType(ct, l.strictConstInt(dv.bound, d.Name)) // reports the error
			default:
				var size *Node
				ct, size = l.variableArray(ct, dv.bound)
				sizes = append(sizes, size)
			}
			ct = alignedType(ct, dv.align)
		}
		if dv.vector != 0 && dv.kind != TypePtr {
			ct = l.vectorOfType(l.typeofNow(ct, name), attrModeOf(dv.vector))
		}
	}
	ct = l.groupType(d, 0, ct, name)
	if ctx == inParam && ct.IsFuncType {
		ct = pointerTo(ct)
	}
	return ct, sizes
}

// checkBound reports what is wrong with the bound of an array parameter: a
// name that is not declared, an operand of a wrong type, a bound that is no
// integer. Unless the declaration is a function definition, nothing evaluates
// the bound, and so nothing else checks it.
func (l *lexer) checkBound(bound *Node, name string) {
	c := bound.clone() // checking rewrites the tree
	var errs []string
	checkExpr(c, l.sym, &errs)
	if slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, sizeVarPrefix) }) {
		// The bound has the size of a variable length array in it, whose
		// variable is declared after the parameters (noteDecls).
		return
	}
	if len(errs) == 0 && !isIntegerType(decay(typeOf(c)).Kind) {
		l.Error(fmt.Sprintf("size of array %s has non-integer type", name))
	}
	for _, e := range errs {
		l.Error(e)
	}
}

// sizeVarPrefix begins the names of the variables that hold array sizes.
const sizeVarPrefix = "#size."

// boundVarPrefix begins the names of those that only stand for the evaluation
// of the bound of an array parameter, which is a pointer.
const boundVarPrefix = sizeVarPrefix + "bound."

// variableArray returns the type "array of bound elem", whose size is known at
// run time, and the declaration of the variable that holds it.
func (l *lexer) variableArray(elem *CType, bound *Node) (*CType, *Node) {
	name := fmt.Sprint(sizeVarPrefix, l.sizeVars)
	l.sizeVars++
	count := &Node{Kind: KindCast, Op: arraySizeOp, Type: TypeUnsignedLong, Pos: bound.Pos, Children: []*Node{bound},
		Quiet: l.lax != ""} // tryConstInt has given the warnings of a bound that only GCC folds
	size := &Node{Kind: KindVarDecl, Type: TypeUnsignedLong, Name: name,
		Children: []*Node{binNode(bound.Pos, "*", count, ctNode(KindSizeof, elem, ""))}}
	return &CType{Kind: TypeIntArray, Pointee: elem, Len: -1, SizeVar: name}, size
}

// incomplete returns why an object cannot have type ct, or "".
func (l *lexer) incomplete(ct *CType) string {
	switch {
	case ct.IsFuncType:
		return "it is a function type"
	case ct.Kind == TypeVoid && ct.Enum != "":
		return fmt.Sprintf("undefined enum '%s'", ct.Enum)
	case ct.Kind == TypeVoid:
		return "it is void"
	case ct.Kind == TypeStruct && l.sym.structDefs[ct.Tag] == nil:
		return fmt.Sprintf("undefined struct '%s'", writtenTag(ct.Tag))
	case ct.Kind == TypeIntArray && ct.Len < 0 && ct.SizeVar == "":
		return "the array size is missing"
	case ct.Kind == TypeIntArray:
		return l.incomplete(ct.Pointee)
	}
	return ""
}

// declGroup is a declaration being parsed. Each declarator is processed as it
// ends, because the next one may already refer to it.
type declGroup struct {
	spec  *DeclSpec
	nodes []*Node
}

func (l *lexer) declare(g *declGroup, d *Declarator) *declGroup {
	ds := g.spec
	ctx := inVariable
	if ds.IsTypedef {
		ctx = inTypedef
	}
	ct, sizes := l.declared(ds, d, ctx)
	isAuto, infers := false, false
	if ds.isAuto {
		ct, sizes = l.autoType(g, d), nil
		isAuto = ct.Kind == TypeTypeof
		infers = isAuto && ds.autoWord == "auto"
	}
	ct = l.constexprType(g, d, ct)
	l.noThread(ds)
	if hasSizes(l.pending) {
		// The declarators before this one may change what the bounds depend on.
		g.nodes = l.pendingAfter(g.nodes)
	}
	g.nodes = append(g.nodes, l.noteDecls(sizes)...)
	if !usesName(d.initDefs, d.Name) {
		g.nodes = append(g.nodes, d.initDefs...)
		d.initDefs = nil
	}
	attrs := ds.attrs
	attrs.add(d.attrs)

	if ct.IsFuncType && !ds.IsTypedef && ds.BaseType.Kind != TypeTypeof && variablyModified(ct.Fn.Ret, l.sym.structDefs) {
		// With typeof(&a) before it gcc takes it.
		l.Error(fmt.Sprintf("function '%s' has a variably modified type", d.Name))
	}
	l.checkStorage(ds, d.Name, ct.IsFuncType, d.Init != nil, d.label != nil)
	l.noreturnFunction(ds, d, ct)
	l.inlineDeclares(ds, d, ct)
	if ds.IsTypedef {
		old := l.typedefHere(d.Name)
		l.transparentName(ds, d, ct, attrs.transparent, slices.Concat(g.nodes, l.pending))
		l.declareName(d.Name, nameTypedef, false)
		// An asm label (d.label) names nothing here: gcc takes it without a word.
		if d.Init != nil {
			l.Error(fmt.Sprintf("typedef '%s' is initialized", d.Name))
		}
		if attrs.align > 0 {
			l.Error(fmt.Sprintf("alignment specified for typedef '%s'", d.Name))
		}
		switch {
		case old == nil:
		case !compatible(old, ct):
			l.Error(fmt.Sprintf("conflicting types for typedef '%s'", d.Name))
		case !sameType(old, ct):
			l.Error(fmt.Sprintf("redefinition of typedef '%s' with different type", d.Name))
		case variablyModified(ct, l.sym.structDefs):
			l.Error(fmt.Sprintf("redefinition of typedef '%s' with variably modified type", d.Name))
		case old.Align > 0 && ct.Align == 0:
			ct = old
		}
		l.typedefDeclaredAt(d.Name, d.pos, old != nil && sameType(old, ct))
		l.typedefDeclared(d.Name, ct)
		l.registerTypedef(d.Name, ct.byName(d.Name, !l.atFileScope()))
		l.frame.typedefs = append(l.frame.typedefs, d.Name)
		return g
	}
	if l.atFileScope() {
		delete(l.typedefs, d.Name) // a name the lexer predefines
	}

	nested := l.nestedPrototype(ds, d, ct)
	if nested == nil {
		l.declareName(d.Name, nameOther, ct.IsFuncType || ds.IsExtern)
	}
	var n *Node
	if ct.IsFuncType {
		if d.Init != nil {
			l.Error(fmt.Sprintf("function '%s' is initialized like a variable", d.Name))
		}
		l.protoAfterOldDef(d.Name, ct)
		n = l.funcNode(ds, d, ct)
		n.IsExtern, n.Nest = true, nested
		if l.atFileScope() {
			l.noteLinkage(ds, d.Name)
		}
	} else {
		unbound := ct.Kind == TypeIntArray && ct.Len < 0 && ct.SizeVar == "" && d.Init != nil
		if unbound {
			ct = arrayCType(ct.Pointee, 0) // size inferred from the initializer
		}
		n = ctNode(KindVarDecl, ct, d.Name)
		n.Unbound = unbound
		n.Pos = d.pos
		n.IsStatic, n.IsExtern, n.IsRegister = ds.IsStatic, ds.IsExtern, ds.automatic == "register"
		n.AutoType, n.Infers = isAuto, infers
		if n.Constexpr = ds.constexprs > 0; n.Constexpr && l.atFileScope() {
			n.IsStatic = true
		}
		if d.Init != nil {
			n.Children = append([]*Node{d.Init}, d.initDefs...)
			if ds.IsExtern {
				l.externInit(n)
			}
		}
		runTime := sizeVarOf(ct, l.sym.structDefs) != ""
		what := "variable length array"
		if ct.Kind == TypeStruct {
			what = "variable-sized object"
		}
		switch {
		case ds.IsStatic && runTime && ct.Kind == TypeStruct:
			l.Error(fmt.Sprintf("size of static object '%s' is not constant", d.Name))
		case ds.IsExtern && len(sizes) > 0 || ds.IsStatic && runTime:
			l.Error(fmt.Sprintf("size of static array '%s' is not constant", d.Name))
		case ds.IsExtern && variablyModified(ct, l.sym.structDefs): // from typeof
			l.Error(fmt.Sprintf("object '%s' with variably modified type must have no linkage", d.Name))
		case runTime && emptyInit(n):
			n.Children, n.Zeroed = nil, true
		case d.Init != nil && (runTime || unbound && sizeVarOf(ct.Pointee, l.sym.structDefs) != ""):
			l.Error(fmt.Sprintf("%s '%s' cannot be initialized", what, d.Name))
		}
		l.checkObjectType(n, ct)
		l.checkAlignas(d.Name, ct, attrs)
	}
	l.applyAsmLabel(n, d.label)
	n.Align = attrs.align
	g.nodes = append(g.nodes, l.noteDecls([]*Node{n})...)
	return g
}

// checkObjectType reports a variable whose type is incomplete. At file scope
// the type of a tentative definition may be completed later in the file.
func (l *lexer) checkObjectType(n *Node, ct *CType) {
	if n.IsExtern {
		return
	}
	why := l.incomplete(ct)
	switch {
	case why == "":
	case l.atFileScope() && len(n.Children) == 0 && (ct.Kind == TypeStruct || ct.Kind == TypeVoid && ct.Enum != ""):
		l.tentative = append(l.tentative, n)
	case l.atFileScope() && len(n.Children) == 0 && ct.Kind == TypeIntArray:
		// one element, unless completed later
	default:
		l.Error(fmt.Sprintf("variable '%s' has incomplete type: %s", n.Name, why))
	}
}

// endOfFile returns the declarations that remain to be placed, after checking
// that the types of all tentative definitions were completed.
func (l *lexer) endOfFile() []*Node {
	for _, n := range l.tentative {
		ct := n.CT
		if n.Type == TypeStruct {
			ct = structCType(n.StructTag)
		}
		if why := l.incomplete(ct); why != "" {
			l.srcPos = n.Pos // the lexer is done
			l.Error(fmt.Sprintf("variable '%s' has incomplete type: %s", n.Name, why))
		}
	}
	return l.withPending(nil)
}

// funcNode builds the KindFunDecl node of a function declared by d with type ct.
func (l *lexer) funcNode(ds *DeclSpec, d *Declarator, ct *CType) *Node {
	l.noAlignas(ds, "a function")
	l.noAutoType(ds)
	n := &Node{Pos: d.pos, Kind: KindFunDecl, Name: d.Name, IsStatic: ds.IsStatic, IsExtern: ds.IsExtern, IsInline: ds.IsInline}
	ret := ct.Fn.Ret
	n.Type, n.StructTag, n.Pointee = ret.Kind, ret.Tag, ret.valuePointee()
	n.NoProto, n.Fn = ct.Fn.NoProto, ct.Fn
	if ds.noreturn && (d.Name != "main" || freestanding) { // else gcc has a warning in place of it
		l.noReturn(n.Name)
	}
	if len(d.derivs) == 0 {
		n.Children = ct.Fn.paramNodes() // declared through a function typedef
		return n
	}
	params := d.derivs[0].params
	if len(params) == 1 && params[0].Type == TypeVoid && params[0].Name != "..." && typeOf(params[0]).Enum == "" {
		params = nil // "(void)"
	}
	n.Children = append([]*Node(nil), params...)
	return n
}

// incompleteParam returns why the parameter p of a function definition cannot
// have its type, or "". An enum that the parameter list defines after p
// referred to it is complete here, and p gets that type.
func (l *lexer) incompleteParam(p *Node) string {
	switch {
	case p.Type == TypeStruct:
		return l.incomplete(structCType(p.StructTag))
	case p.Type == TypeVoid && p.CT != nil && p.CT.Enum != "":
		if why := l.incomplete(p.CT); why != "" {
			return why
		}
		setDeclType(p, p.CT)
	}
	return ""
}

// funcHead is a function definition up to its body.
type funcHead struct {
	node  *Node
	sizes []*Node // declares the sizes of variable length arrays in the parameters
}

// beginFunction starts a function definition.
func (l *lexer) beginFunction(ds *DeclSpec, d *Declarator) *funcHead {
	l.strictDefinition(d)
	ct, _ := l.declared(ds, d, inVariable)
	ct = l.keepsVoid(ds, d, ct)
	nested := l.inBlock()
	if !nested || ds.automatic != "auto" {
		l.checkDefinitionStorage(ds)
	}
	l.noConstexprFunction(ds)
	l.noreturnFunction(ds, d, ct)
	if !nested {
		l.inlineDefinition(ds, d)
	}
	if !ct.IsFuncType || len(d.derivs) == 0 || ds.IsTypedef {
		l.Error(fmt.Sprintf("'%s' is not declared as a function but has a body", d.Name))
		ct = funcTypeCType(leafCType(TypeInt), nil)
		d.derivs = []derivation{l.funcDeriv(nil)}
	}
	if !nested {
		l.mainDefinition(ds, d, ct)
	}
	l.unnamedParams(d)
	if ret := ct.Fn.Ret; ret.Kind != TypeVoid || ret.Enum != "" {
		if why := l.incomplete(ret); why != "" {
			l.Error(fmt.Sprintf("function '%s' returns an incomplete type: %s", d.Name, why))
		}
	}
	n := l.funcNode(ds, d, ct)
	for i, p := range n.Children {
		why := l.incompleteParam(p)
		switch {
		case why != "" && p.Name == "":
			l.Error(fmt.Sprintf("parameter %d has incomplete type: %s", i+1, why))
		case why != "":
			l.Error(fmt.Sprintf("parameter '%s' has incomplete type: %s", p.Name, why))
		}
	}
	if nested {
		l.nestedAgain(n)
	} else {
		l.inline.defining = true
		l.noteLinkage(ds, d.Name)
		l.inline.defining = false
		// The body may have begun: the name belongs to the scope of the file.
		l.declareIn(l.scope.scopes[0], d.Name, nameOther, true)
	}
	n.InlineOnly = ds.IsExtern && ds.IsInline // in GNU C90, see funcLinkage
	h := &funcHead{node: n}
	// As in gcc, the sizes of the parameters' types come first, then the
	// bounds of the parameters that are arrays.
	var bounds []*Node
	for _, p := range n.Children {
		for _, size := range l.noteDecls(p.Children) {
			if strings.HasPrefix(size.Name, boundVarPrefix) {
				bounds = append(bounds, size)
			} else {
				h.sizes = append(h.sizes, size)
			}
		}
		p.Children = nil
	}
	h.sizes = append(h.sizes, bounds...)
	proto := *n
	proto.IsExtern = true
	l.noteFunc(&proto)
	l.alignHead(n)
	l.sym.noteAligned(n)
	l.params = n.Children
	l.function, l.usedFuncNames = n.Name, nil
	return h
}

// endFunction adds the body.
func (l *lexer) endFunction(h *funcHead, body *Node) []*Node {
	if !l.inBlock() {
		l.inlineEnd()
	}
	h.node.IsExtern = false // a definition
	for _, name := range l.usedFuncNames {
		// In front: the size of an old-style parameter may use it.
		h.sizes = append([]*Node{l.funcNameDecl(name)}, h.sizes...)
	}
	body.Children = append(append(l.takeSizeVars(), h.sizes...), body.Children...)
	h.node.Children = append(h.node.Children, body)
	if l.inBlock() {
		return l.endNested(h.node)
	}
	defer func() { l.function = "" }()
	return l.inlineDeclared(h.node)
}

// funcNames are the names that every function declares as if its body started
// with "static const char __func__[] = "function-name";" (C11 6.4.2.2). The
// last two are GCC extensions, which mean the same in C.
var funcNames = []string{"__func__", "__FUNCTION__", "__PRETTY_FUNCTION__"}

// useFuncName notes that the current function uses name if it is a funcName.
func (l *lexer) useFuncName(name string) {
	if slices.Contains(funcNames, name) && !slices.Contains(l.usedFuncNames, name) {
		l.usedFuncNames = append(l.usedFuncNames, name)
	}
}

// funcNameDecl returns the declaration of a funcName in the current function.
func (l *lexer) funcNameDecl(name string) *Node {
	n := ctNode(KindVarDecl, arrayCType(constType(leafCType(TypeChar)), 0), name)
	n.IsStatic, n.Unbound = true, true
	n.Children = []*Node{strLitNode(l.function, TypeChar)}
	return n
}

// param builds the node of a function parameter.
func (l *lexer) param(ds *DeclSpec, d *Declarator) *Node {
	if ds.IsTypedef || ds.IsStatic || ds.IsExtern || ds.automatic == "auto" || ds.constexprs > 0 {
		l.Error("storage class specified for a parameter")
	}
	l.noThread(ds)
	l.noAlignas(ds, "a parameter")
	l.noAutoType(ds)
	l.paramAttrs(ds)
	if ds.noreturn {
		l.pedantic(fmt.Sprintf("parameter '%s' declared '_Noreturn'", d.Name))
	}
	l.inlineParam(ds, d)
	ct, sizes := l.declared(ds, d, inParam)
	late := append(ds.attrs.late, d.attrs.late...)
	n := ctNode(KindParam, l.paramType(ct, d.Name, late), d.Name)
	n.Pos, n.IsRegister = d.pos, ds.automatic == "register"
	if n.Pos.line == 0 {
		n.Pos = l.srcPos // no name: where the parameter ends
	}
	n.ArrayParam = ct.Kind == TypeIntArray || len(d.derivs) > 0 && d.derivs[0].kind == TypeIntArray
	n.Children = append(l.paramSizes(), sizes...) // for beginFunction; unused in a prototype
	if d.Name != "" {
		// In scope in the rest of the parameter list (see prototype.go).
		if l.sameAsForward(n); l.typedefs[d.Name] != nil {
			l.shadowTypedef(d.Name)
		}
		var ignored []string
		l.noteVar(n, &ignored)
		l.declareName(d.Name, nameParam, false)
		for _, a := range late {
			l.say(n, a)
		}
	}
	return n
}

// paramSizes takes the sizes from the pending definitions if the parameter just
// read defines a structure with a variably modified type. They are evaluated
// like those of the array types that a parameter names. (Without a structure
// they are of type names in bounds, and come in front of all parameters.)
func (l *lexer) paramSizes() []*Node {
	from := 0
	if protos := l.scope.protos; len(protos) > 0 {
		from = protos[len(protos)-1].pending
	}
	if !slices.ContainsFunc(l.pending[from:], func(n *Node) bool {
		return n.Kind == KindStructDef && l.sym.structDefs[n.Name] != nil && l.sym.structDefs[n.Name].Variable
	}) {
		return nil
	}
	outer := l.pending[:from:from]
	l.pending = l.pending[from:]
	sizes := l.takeSizeVars()
	l.pending = append(outer, l.pending...)
	return sizes
}

// emptyDecl handles a declaration without declarators, which only declares
// what its specifiers define.
func (l *lexer) emptyDecl(ds *DeclSpec) {
	if ds.stdPrefix {
		l.warn("empty declaration") // gcc, of "[[a]] struct s { ... };"
	}
	l.noAutoType(ds)
	l.emptyDeclaration(ds)
	l.nothingDeclared()
}

// arrayStatic marks "static" among what stands between the brackets of an
// array parameter before its size (C11 6.7.6.3p7), arrayStaticLast that it is
// behind qualifiers; the other bits there are qualifiers.
const (
	arrayStatic     = 1 << 16
	arrayStaticLast = 1 << 17
	arrayQuals      = arrayStatic - 1
)

// arrayQualifiers adds q, written as word at pos, to the list of such words.
// Qualifiers may stand on one side of "static" only.
func (l *lexer) arrayQualifiers(pos srcPos, word string, list, q int) int {
	switch {
	case list&q&arrayStatic != 0:
		l.Error("'static' twice in an array declarator")
	case list&arrayStaticLast != 0:
		l.Error(fmt.Sprintf("expected expression before '%s'", word))
	case q == arrayStatic:
		return list | arrayStatic | arrayStaticLast
	}
	return list&^arrayQuals | int(l.addQualifier(pos, word, qualifiers(list&arrayQuals), qualifiers(q&arrayQuals))) | q
}

// qualifiedArray is the array derivation with words before the bound, which
// is nil if there is none: "static" says that the argument has at least so
// many elements, and needs the number.
func (l *lexer) qualifiedArray(pos srcPos, words int, bound *Node) derivation {
	l.gnuC(pos, arrayWordsC90)
	if words&arrayStatic != 0 && bound == nil {
		l.Error("'static' in an array declarator without the size of the array")
	}
	return derivation{kind: TypeIntArray, bound: bound, inside: true, quals: qualifiers(words & arrayQuals)}
}

// qualifiedStar is the array derivation "[const *]": qualifiers, but not
// "static", may stand before the star.
func (l *lexer) qualifiedStar(pos srcPos, words int) derivation {
	if words&arrayStatic != 0 {
		l.Error("'static' may not be used with an unspecified variable length array size")
		words &^= arrayStatic
	}
	dv := l.qualifiedArray(pos, words, nil)
	l.gnuC(pos, starC90)
	dv.star = true
	return dv
}

// members builds the nodes of one member declaration.
func (l *lexer) members(ds *DeclSpec, decls []*Declarator) []*Node {
	if ds.hasStorage() || ds.IsInline || ds.noreturn {
		l.Error("storage class specified for a member")
	}
	l.noAutoType(ds)
	// An unnamed struct or union member has no declarator, so "packed" and
	// the attributes of attrs.go among the specifiers say nothing of it, as
	// in gcc: only its type's own count.
	unnamed := decls == nil
	if decls == nil {
		l.nothingDeclared()
		if !ds.isAnon {
			// "struct tag { ... };" only declares the tag.
			l.emptyMember()
			return nil
		}
		l.gnuC(srcPos{}, unnamedMember, cStd.year())
		decls = []*Declarator{{}} // its members belong to the enclosing type
	}
	var out []*Node
	for _, d := range decls {
		ct, sizes := l.declared(ds, d, inMember)
		own := l.memberSizes(ct, inMemberType(sizes))
		if ct.Kind == TypeIntArray && ct.Len < 0 && ct.SizeVar == "" {
			l.gnuC(d.pos, flexibleC90)
		}
		attrs := ds.attrs
		attrs.add(d.attrs)
		n := ctNode(KindVarDecl, ct, d.Name)
		n.Pos = d.pos
		// gcc has the type of "&a" for a variable length array a pass for one
		// that is not variably modified.
		ofAddress := n.TypeofExpr != nil && n.TypeofExpr.Kind == KindAddrOf
		if n.TypeofExpr != nil {
			ct = l.memberTypeof(n)
		}
		if variablyModified(ct, l.sym.structDefs) && !(len(d.derivs) == 0 && ofAddress) {
			l.pedantic("a member of a structure or union cannot have a variably modified type")
		}
		n.IsPacked, n.Align = attrs.packed && !unnamed, attrs.align
		if d.width != nil {
			l.noAlignas(ds, "a bit-field")
			// gcc has the type as written limit the width, not the mode.
			limit := ct
			if attrs.mode != 0 && len(d.derivs) == 0 {
				was, _ := scalarSize(ds.BaseType.Kind)
				if now, _ := scalarSize(ct.Kind); was > 0 && was < now {
					limit = ds.BaseType
				}
			}
			n.BitWidth = l.bitWidth(d, limit)
		} else if why := l.incomplete(ct); why != "" && !(ct.Kind == TypeIntArray && ct.Len < 0) {
			l.Error(fmt.Sprintf("member '%s' has incomplete type: %s", d.Name, why))
		} else {
			l.checkAlignas(d.Name, ct, attrs)
			if n.IsPacked {
				l.packedField(ct)
			}
		}
		n.Children = own
		out = append(out, n)
	}
	return out
}

// memberSizes takes the definitions of the array sizes in the type ct of a
// member. As in gcc those of arrays that the member points to are evaluated
// where it is declared; those of the member itself, which are returned, where
// the structure ends.
func (l *lexer) memberSizes(ct *CType, sizes []*Node) (own []*Node) {
	for _, size := range sizes {
		array := ct
		for array.Kind == TypeIntArray && array.SizeVar != size.Name {
			array = array.Pointee
		}
		if array.Kind == TypeIntArray {
			own = append(own, size)
			l.noteDecls([]*Node{size})
		} else {
			l.addPending(size)
		}
	}
	return own
}

// inFunctionBody gives the declarations seen so far (l.sym) what checking a
// statement expression needs, in the body of a function: a function it is in
// and a scope for what it declares, which the returned function removes. The
// parameters and locals of the function itself are in l.sym as they are.
func (l *lexer) inFunctionBody() (leave func()) {
	st := l.sym
	if st.locals != nil {
		return func() {}
	}
	st.locals, st.currentFunc = make(map[string]*symEntry), &Node{Kind: KindFunDecl, Name: l.function}
	return func() { st.locals, st.currentFunc = nil, nil }
}

// typeofHere replaces typeof(expr) in the type of n while the parser is at it.
func (l *lexer) typeofHere(n *Node, errs *[]string) {
	if l.atFileScope() {
		resolveTypeof(n, l.sym, errs)
		return
	}
	defer l.inFunctionBody()()
	expr := n.TypeofExpr
	resolveOperand(expr, l.sym, errs)
	resolveTypeof(n, l.sym, errs)
	l.keepStructs(expr)
}

// keepStructs has the structures that the operand e of a typeof defines
// defined in front of the declaration too: the operand is dropped, and its type
// may be one of them. (Those with a size that the program computes are kept
// with the operand, which is evaluated then.)
func (l *lexer) keepStructs(e *Node) {
	if e == nil {
		return
	}
	if e.Kind == KindStructDef {
		if sd := l.sym.structDefs[e.Name]; sd != nil && !sd.Variable && !l.kept[e.Name] {
			if l.kept == nil {
				l.kept = make(map[string]bool)
			}
			l.kept[e.Name] = true // two declarators can share the operand
			l.addPending(e.clone())
		}
	}
	for _, c := range e.Children {
		l.keepStructs(c)
	}
}

// typeofNow returns base with typeof(expr) replaced by the type of expr, for
// the declaration of name. The declarations of objects wait for semcheck with
// that (resolveTypeof); the type of a parameter and the type a function returns
// are part of a function type, which is built here.
func (l *lexer) typeofNow(base *CType, name string) *CType {
	if base.Kind != TypeTypeof {
		return base
	}
	// In "typeof(f) *", typeof(f) is the type of the function f, not of its
	// address: resolveTypeof gives that for the pointer.
	n := ctNode(KindCast, ptrCType(base), "")
	n.TypeofExpr = n.TypeofExpr.clone() // the declarators of one declaration share it
	var errs []string
	l.typeofHere(n, &errs)
	for _, e := range errs {
		l.Error(e)
	}
	if len(errs) > 0 {
		return qualified(leafCType(TypeInt), base.quals()) // reported: an int in its place
	}
	return typeOf(n).Pointee
}

// memberTypeof replaces typeof(expr) in the type of member n by the type of
// expr and returns the type n then has. Other declarations wait for semcheck
// with that (resolveTypeof); the type of a member is needed where the struct
// ends, for its layout.
func (l *lexer) memberTypeof(n *Node) *CType {
	var errs []string
	n.TypeofExpr = n.TypeofExpr.clone() // the declarators of one declaration share it
	l.typeofHere(n, &errs)
	for _, e := range errs {
		l.Error(e)
	}
	switch ct := typeOf(n); {
	case n.Kind == KindFunDecl:
		l.Error(fmt.Sprintf("member '%s' declared as a function", n.Name))
	case isVLA(ct) && l.atFileScope():
		l.Error(fmt.Sprintf("member '%s' has a variably modified type", n.Name))
	case len(errs) == 0:
		return ct
	}
	// Reported: an int in its place.
	*n = Node{Kind: KindVarDecl, Name: n.Name, Pos: n.Pos}
	setDeclType(n, leafCType(TypeInt))
	return typeOf(n)
}

// bitWidth checks the width of bit-field d. A width of zero is encoded as -1,
// since 0 means "not a bit-field" in a node.
func (l *lexer) bitWidth(d *Declarator, ct *CType) int {
	l.atomicBitField(d.Name, ct)
	if is128(ct.Kind) {
		l.Error("a bit-field of a 128-bit type is a GNU extension that gaston does not support")
		return 1
	}
	size, ok := scalarSize(ct.Kind)
	if !ok || size > 8 || isFPType(ct.Kind) || isPtrType(ct.Kind) {
		l.Error(fmt.Sprintf("bit-field '%s' has invalid type", d.Name))
		return 1
	}
	bits := 8 * size
	if ct.Kind == TypeBool {
		bits = 1
	}
	w := *d.width
	switch {
	case w < 0:
		l.Error(fmt.Sprintf("negative width in bit-field '%s'", d.Name))
	case w > bits:
		l.Error(fmt.Sprintf("width of bit-field '%s' exceeds its type", d.Name))
	case w == 0 && d.Name != "":
		l.Error(fmt.Sprintf("zero width for bit-field '%s'", d.Name))
	case w < l.enumBits[ct.Enum]:
		name, pos := d.Name, d.pos
		if name == "" {
			name, pos = "<anonymous>", l.tokPos
		}
		l.at(pos, func() { l.warn("'" + name + "' is narrower than values of its type") })
	}
	if w == 0 {
		return -1
	}
	return w
}

// defineStruct handles the definition of a struct or union. An empty tag
// stands for an anonymous one.
func (l *lexer) defineStruct(isUnion bool, tag string, attrs declAttrs, members []*Node) *structSpec {
	spec := &structSpec{isAnon: tag == "", isDef: true}
	l.namedMembers(isUnion, members)
	if tag == "" {
		tag = l.nextAnon()
	} else if l.sym.structDefs[tag] != nil {
		l.Error(fmt.Sprintf("redefinition of struct or union '%s'", writtenTag(tag)))
	}
	spec.typ = structCType(tag)
	keyword := "struct"
	if isUnion {
		keyword = "union"
	}
	l.nodiscardTag(keyword, tag, attrs)
	l.sayTag(tag, attrs)
	l.sayMembers(tag, members)
	seen := make(map[string]bool)
	for i, m := range members {
		l.memberNames(m, func(name string) {
			if seen[name] {
				l.Error(fmt.Sprintf("duplicate member '%s'", name))
			}
			seen[name] = true
		})
		if m.Type == TypeIntArray && m.Val < 0 && m.CT.SizeVar == "" {
			switch {
			case isUnion:
				l.Error(fmt.Sprintf("flexible array member '%s' in a union", m.Name))
			case i != len(members)-1:
				l.Error(fmt.Sprintf("flexible array member '%s' is not at the end of the struct", m.Name))
			case i == 0:
				l.Error(fmt.Sprintf("flexible array member '%s' in a struct without other members", m.Name))
			}
		}
	}
	if attrs.mode != 0 {
		l.Error("mode '" + attrModeOf(attrs.mode).name + "' applied to inappropriate type")
	}
	def := &Node{Pos: l.tokPos, Kind: KindStructDef, Name: tag, Children: members,
		IsUnion: isUnion, IsPacked: attrs.packed, Align: attrs.align, Pack: l.packClosed,
		MSStruct: l.msClosed || attrs.msStruct()}
	for _, a := range attrs.said {
		if a.kind == attrOwn {
			def.Own = a.own.keep(def.Own, attrOnStruct)
		}
	}
	for _, m := range members {
		l.pending = append(l.pending, m.Children...)
		m.Children = nil
	}
	l.addPending(def)
	if sd := l.sym.structDefs[tag]; sd != nil {
		for _, size := range sd.sizes {
			l.addPending(size)
		}
	}
	if attrs.transparent {
		l.makeTransparent(def)
	}
	return spec
}

// memberNames calls f for the names that member m adds to its struct.
func (l *lexer) memberNames(m *Node, f func(string)) {
	if m.Name != "" {
		f(m.Name)
		return
	}
	if m.Type == TypeStruct {
		l.fieldNames(m.StructTag, f)
	}
}

func (l *lexer) fieldNames(tag string, f func(string)) {
	sd := l.sym.structDefs[tag]
	if sd == nil {
		return
	}
	for _, field := range sd.Fields {
		if field.Name != "" {
			f(field.Name)
		} else if field.Type == TypeStruct {
			l.fieldNames(field.StructTag, f)
		}
	}
}

// enumerator declares an enumeration constant. In a function its uses are
// replaced by its value as they are read (see nameNode), so that the
// declaration, whose scope may be a statement, is not passed on.
// given: the value was written.
func (l *lexer) enumerator(name string, val enumValue, given bool) *Node {
	if l.inForInit() {
		l.Error(fmt.Sprintf("'%s' is declared in the first clause of a for statement", name))
	}
	l.declareName(name, nameEnumConst, false)
	if _, isTypedef := l.typedefs[name]; isTypedef && l.inner() != l.scope.scopes[0] {
		l.shadowTypedef(name) // of an enclosing scope: see lexer.identifier
	}
	l.looseConst("enumerator value for '" + name + "' is not an integer constant expression")
	base := l.constantBase()
	if base != nil {
		if val.isTooLarge() {
			l.Error("enumerator value of 128 bits is not supported")
		}
		l.checkFixedValue(base, val.val, given)
		if val.fits(TypeInt) {
			val.kind = TypeInt
		}
	} else {
		val = l.enumConstant(val)
		base = leafCType(val.kind)
	}
	l.note(name, &symEntry{name: name, typ: base.Kind, ct: base, isConst: true, constVal: val.val, constKind: val.kind, isGlobal: l.atFileScope()})
	l.enumNext = val.next()
	n := &Node{Kind: KindVarDecl, Name: name, Val: val.val, IsConst: true}
	setType(n, base)
	if l.inner() == l.scope.scopes[0] {
		l.pending = append(l.pending, n)
	}
	return n
}

// addPending records the definition of a type or an enumeration constant. It
// can occur anywhere in a declaration or an expression; its node is placed
// before the declaration or statement of the innermost block it is part of.
func (l *lexer) addPending(n *Node) {
	l.pending = append(l.pending, l.noteDecls([]*Node{n})...)
}

// withPending returns the pending definitions followed by nodes.
func (l *lexer) withPending(nodes []*Node) []*Node {
	if l.atFileScope() && len(l.outerPending) == 0 { // the brace that ends a function may have been read
		l.takeSizeVars()
	}
	out := append(l.pending, nodes...)
	l.pending = nil
	return out
}

// takeSizeVars removes from what is pending at file scope the variables that
// withSizes declared: those of a parameter list. In a function definition they
// belong to the body, and nothing evaluates a prototype.
func (l *lexer) takeSizeVars() []*Node {
	var sizes, others []*Node
	for _, n := range l.pending {
		if strings.HasPrefix(n.Name, sizeVarPrefix) {
			sizes = append(sizes, n)
		} else {
			others = append(others, n)
		}
	}
	l.pending = others
	return sizes
}

// pendingAfter returns nodes followed by the pending definitions.
func (l *lexer) pendingAfter(nodes []*Node) []*Node {
	out := append(nodes, l.pending...)
	l.pending = nil
	return out
}

// hasSizes reports whether defs compute the size of a variable length array.
// Such definitions have a place in the order of evaluation; that of other types
// is of no account.
func hasSizes(defs []*Node) bool {
	return slices.ContainsFunc(defs, func(n *Node) bool {
		return n.Kind == KindVarDecl && strings.HasPrefix(n.Name, sizeVarPrefix) && len(n.Children) > 0
	})
}

// beginPart sets aside what is pending where a part of a statement begins that
// has a place of its own in the order of evaluation: a substatement, the
// statement after a label, an initializer, or the clauses of a for statement
// after the first. As in gcc, the array sizes in the types that the part
// defines are computed there. The other expressions of a statement, the
// condition of a loop and the right operand of && among them, are no such
// parts: what they define is computed once, in front of the statement.
func (l *lexer) beginPart() {
	l.outerPending = append(l.outerPending, l.pending)
	l.pending = nil
}

// endPart ends the part and returns the definitions to be placed in front of
// it: none if they compute no size, and then they stay pending.
func (l *lexer) endPart() (defs []*Node) {
	last := len(l.outerPending) - 1
	if hasSizes(l.pending) {
		defs, l.pending = l.pending, nil
	}
	l.pending = append(l.outerPending[last], l.pending...)
	l.outerPending = l.outerPending[:last]
	return defs
}

// partStatement ends the part that is the statement n, and returns n behind
// its definitions.
func (l *lexer) partStatement(n *Node) *Node {
	defs := l.endPart()
	if len(defs) == 0 {
		return n
	}
	return &Node{Pos: n.Pos, Kind: KindCompound, Children: append(defs, n)}
}

// firstClause ends the part that begins after the first clause of a for
// statement, and returns that clause, nil if there is none, followed by the
// definitions.
func (l *lexer) firstClause(first *Node) *Node {
	defs := l.endPart()
	if len(defs) == 0 {
		return first
	}
	switch {
	case first == nil:
		first = &Node{Pos: defs[0].Pos, Kind: KindCompound}
	case first.Kind != KindCompound:
		first = &Node{Pos: first.Pos, Kind: KindCompound, Children: []*Node{{Pos: first.Pos, Kind: KindExprStmt, Children: []*Node{first}}}}
	}
	first.Children = append(first.Children, defs...)
	return first
}

// beginBlock sets aside what the statement around a new block has pending.
func (l *lexer) beginBlock() {
	l.noteParams()
	l.outerPending = append(l.outerPending, l.pending)
	l.pending = nil
	l.localLabels = append(l.localLabels, nil)
	l.beginNestBlock()
	l.sourceTypes.blocks = append(l.sourceTypes.blocks, nil)
}

// endBlock closes the block whose items are given, and returns the Notes of its
// node.
func (l *lexer) endBlock(items []*Node) *blockNotes {
	l.bindLocalLabels(items)
	l.endNestBlock()
	last := len(l.outerPending) - 1
	l.pending = append(l.outerPending[last], l.pending...)
	l.outerPending = l.outerPending[:last]
	blocks := l.sourceTypes.blocks
	l.sourceTypes.blocks = blocks[:len(blocks)-1]
	return blocks[len(blocks)-1]
}

// typeName builds a type name from its parts.
func (l *lexer) typeName(ds *DeclSpec, d *Declarator) *TypeName {
	if ds.IsInline || ds.noreturn {
		l.Error("storage class specified in a type name")
	}
	storage := l.storageOfLiteral(ds)
	l.noAlignas(ds, "a type name")
	l.noAutoType(ds)
	attrs := l.innerAttrs()
	l.inTypeName, l.unproto = true, 0
	ct, sizes := l.declared(ds, d, inTypeName)
	l.inTypeName = false
	ct = l.typeNameAttrs(ds, ct, attrs)
	return &TypeName{CT: ct, sizes: sizes, storage: storage, unproto: l.unproto}
}

// withSizes makes e, an expression that uses tn, compute the sizes of the
// variable length arrays in tn first. Their variables are declared in front of
// the statement, but are set each time e is evaluated.
func (l *lexer) withSizes(tn *TypeName, e *Node) *Node {
	if len(tn.sizes) > 0 && l.function == "" && len(l.scope.protos) == 0 {
		l.Error("not an integer constant expression: " + notConstant) // no function computes them
		return e
	}
	for i := len(tn.sizes) - 1; i >= 0; i-- {
		size := tn.sizes[i]
		set := &Node{Kind: KindAssign, Children: []*Node{{Kind: KindVar, Name: size.Name}, size.Children[0]}}
		size.Children = nil
		l.addPending(size)
		e = &Node{Kind: KindCommaExpr, Children: []*Node{set, e}}
	}
	return e
}

// sizeofSizes is withSizes for the type name of a sizeof, which begins at mark
// (notEvaluated). The bounds are computed if the size depends on them, but as
// a part of that operand: quietly (evalwarn.go). Else, for a pointer to a
// variable length array, they are only checked, and e is a constant.
func (l *lexer) sizeofSizes(tn *TypeName, mark int, e *Node) *Node {
	if !l.namesVLA(tn) {
		l.notEvaluated(mark)
		for _, size := range tn.sizes {
			if value := size.Children[0]; value.Kind == KindBinOp { // see variableArray
				count := value.Children[0]
				l.checkBound(count.Children[0], "type name")
			}
		}
		return e
	}
	n := len(tn.sizes)
	e = l.withSizes(tn, e)
	for c := e; n > 0; n, c = n-1, c.Children[1] {
		c.Quiet = true
	}
	return e
}

// namesVLA reports whether tn, which has the given sizes, is a variable length
// array itself.
func (l *lexer) namesVLA(tn *TypeName) bool {
	if isVLA(tn.CT) || len(tn.sizes) == 0 {
		return len(tn.sizes) > 0
	}
	elem := tn.CT
	for elem.Kind == TypeIntArray && elem.Pointee != nil {
		elem = elem.Pointee
	}
	return elem.Kind == TypeTypeof && isVLA(l.typeofQuietly(elem.TypeofExpr))
}

// sizedType checks that tn names a type that has a size.
func (l *lexer) sizedType(tn *TypeName, what string) *TypeName {
	if tn.CT.Kind == TypeVoid || tn.CT.IsFuncType {
		return tn // 1 in GNU C
	}
	if why := l.incomplete(tn.CT); why != "" {
		l.Error(fmt.Sprintf("%s of an incomplete type: %s", what, why))
	}
	return tn
}

// staticAssert checks a _Static_assert declaration.
func (l *lexer) staticAssert(ok int, msg string) {
	l.looseConst("expression in static assertion is not an integer constant expression")
	if ok == 0 {
		if msg != "" {
			msg = ": " + msg
		}
		l.Error("_Static_assert failed" + msg)
	}
}
