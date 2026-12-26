package main

// Constant expressions fold while parsing, because array bounds, enumerators
// and bit-field widths are needed right away. The lexer therefore keeps a
// symbol table of the declarations seen so far (l.sym), scoped like typedef
// names, and folding is that of semcheck: checkExpr and then evalConst.

import (
	"fmt"
	"os"
)

// tryConstInt returns the value of n if it is an integer constant expression.
func (l *lexer) tryConstInt(n *Node) (int, bool) {
	v, err := l.foldInt(n)
	return v, err == "" && l.lax == ""
}

// constIntExpr returns the value of n, and reports an error if that is not a
// constant. l.loose tells of one that is no integer constant expression, which
// is for the place of n to report: see looseConst.
func (l *lexer) constIntExpr(n *Node) int {
	v, err := l.foldInt(n)
	l.fixed.kind = l.folded
	switch {
	case err != "":
		l.Error("not an integer constant expression: " + err)
	case l.inConstArg: // of an attribute: GCC takes what it folds without a word
	default:
		l.loose = l.loose || l.lax != ""
		if l.overflowed && warnOpts.enabled("pedantic") {
			l.pedantic(constantOverflow)
		}
	}
	return v
}

// The reasons why an expression is constant only as GCC folds it, which it
// tells with -pedantic: a shift that wideShift folds, an operation whose
// result does not fit its type, if a comparison or the like makes another
// value of that result, a call of a library function, and an operand that no
// integer constant expression has (strictIntConst).
const (
	laxShift    = "a shift by the width of the type or more"
	laxOverflow = "an operation in it overflows"
	laxCall     = "it calls a library function"
	laxOperand  = "it has an operand of another type"
)

// constantOverflow is said, with -pedantic, where a constant is needed that is
// the result of an operation that overflowed.
const constantOverflow = "overflow in constant expression"

// strictConstInt is constIntExpr where GCC takes a constant expression only:
// the bound of the array of the given name, which tryConstInt has looked at
// before.
func (l *lexer) strictConstInt(n *Node, name string) int {
	v, err := l.foldAgain(n)
	switch {
	case err != "":
		l.Error("not an integer constant expression: " + err)
	case l.lax != "" && l.atFileScope() && name != "":
		l.Error(variableSize + name + "' at file scope")
	case l.lax != "":
		l.Error("not an integer constant expression: " + l.lax)
	}
	return v
}

// notConstant is what foldInt says of an expression that has a value, but not
// one that the compiler knows.
const notConstant = "it depends on a value known only at run time"

// foldAgain is foldInt for an expression whose warnings tryConstInt has given.
func (l *lexer) foldAgain(n *Node) (int, string) {
	l.again = true
	defer func() { l.again = false }()
	return l.foldInt(n)
}

// foldInt returns the value of n if it is an integer constant expression,
// else why it is not one.
//
// The warnings of the check are those of the program if the expression is
// constant: nothing checks it again. If it is not, it is an error or the
// bound of a variable length array, which semcheck sees.
func (l *lexer) foldInt(n *Node) (int, string) {
	st := l.sym
	said, werror, pos := len(st.warnings), st.werror, st.pos
	st.pos = l.tokPos
	if l.operands.inside() {
		st.unevaluated++
	}
	v, err := l.foldChecked(n)
	if l.operands.inside() {
		st.unevaluated--
	}
	if err == "" && !l.again {
		for _, w := range st.warnings[said:] {
			fmt.Fprintln(os.Stderr, w)
		}
		if st.werror && !werror {
			l.errors++
		}
	}
	st.warnings, st.werror, st.pos = st.warnings[:said], werror, pos
	if err != "" {
		l.lax = "" // it is not constant for GCC either
	}
	return v, err
}

// unevaluated follows the parentheses of the operands of sizeof, _Alignof and
// typeof as the lexer reads them: what the parser folds in there, the bounds
// of a type name for one, is computed without GCC's warnings for what a
// program evaluates (evalwarn.go).
type unevaluated struct {
	depth   int   // open parentheses
	open    []int // those of them that are of such an operand
	keyword bool  // the last token was sizeof, _Alignof or typeof
	closed  bool  // the last token closed such an operand: the parser may not have reduced it yet
}

func (u *unevaluated) token(tok int) {
	u.closed = false
	switch tok {
	case '(':
		u.depth++
		if u.keyword {
			u.open = append(u.open, u.depth)
		}
	case ')':
		if n := len(u.open); n > 0 && u.open[n-1] == u.depth {
			u.open, u.closed = u.open[:n-1], true
		}
		u.depth--
	}
	u.keyword = tok == SIZEOF || tok == ALIGNOF || tok == TYPEOF
}

func (u *unevaluated) inside() bool { return len(u.open) > 0 || u.closed }

func (l *lexer) foldChecked(n *Node) (int, string) {
	l.lax, l.overflowed = "", false
	c := n.clone() // checking rewrites the tree
	var errs []string
	t := checkExpr(c, l.sym, &errs)
	l.folded = t
	if len(errs) > 0 {
		return 0, errs[0]
	}
	if isFPType(t) {
		return 0, "it is a floating-point expression"
	}
	if isPtrType(decay(typeOf(c)).Kind) {
		return 0, "it is a pointer"
	}
	defer func(old bool) { l.sym.foldMore = old }(l.sym.foldMore)
	l.sym.foldMore, l.sym.foldedCall = true, false
	v, ok, wide := l.sym.evalStrict(c)
	called := l.sym.foldedCall
	l.overflowed = l.sym.carriesOverflow(c)
	switch {
	case wide:
		l.lax = laxShift
	case !l.overflowed && l.sym.hasOverflow(c):
		l.lax = laxOverflow
	case called:
		l.lax = laxCall
	case !strictIntConst(c):
		l.lax = laxOperand
	}
	if ok && v.cplx {
		return 0, "it is a complex expression"
	}
	if !ok || v.isFP || v.isAddr() {
		return 0, notConstant
	}
	if !fits64(v, t) {
		return 0, "its value does not fit in 64 bits"
	}
	if is128(t) { // the type of 64 bits that tells the sign
		l.folded = TypeLong
		if v.hi == 0 && v.ival < 0 {
			l.folded = TypeUnsignedLong
		}
	}
	return int(v.ival), ""
}

// vlaMember is the error for a member of a structure or union that is a
// variable length array, or an array of them: a GNU extension, which makes the
// size of the type and the places of its members values of the run time. A
// member that points to such an array is no trouble, and is accepted where the
// array type has a typedef name; with the bound in the member's own declarator
// it gets this error too.
const vlaMember = "a variable length array in a structure is a GNU extension that gaston does not support"

// atRunTime reports whether the array bound n is an integer expression that
// only the running program can evaluate, or one that is constant only as GCC
// folds it: the bound of a variable length array.
func (l *lexer) atRunTime(n *Node) bool {
	_, why := l.foldAgain(n)
	return why == notConstant || l.lax != ""
}

// isVLA reports whether ct is a variable length array, or an array of them.
func isVLA(ct *CType) bool {
	for ; ct != nil && ct.Kind == TypeIntArray; ct = ct.Pointee {
		if ct.SizeVar != "" {
			return true
		}
	}
	return false
}

// fixedType rejects variable length array types where they are not supported.
func (l *lexer) fixedType(tn *TypeName) *TypeName {
	if len(tn.sizes) > 0 {
		l.Error("variable length array type is only supported in sizeof, casts and declarations")
	}
	return tn
}

// note makes an identifier known to later constant expressions in its scope.
func (l *lexer) note(name string, e *symEntry) {
	restoreLater(l, l.sym.globals, name)
	l.sym.globals[name] = e
}

// noteDecls makes declarations known to later constant expressions. Errors in
// them are left for semcheck to report.
func (l *lexer) noteDecls(decls []*Node) []*Node {
	var ignored []string
	for _, n := range decls {
		switch n.Kind {
		case KindStructDef:
			if sd := buildStructDef(n, &ignored, l.sym.structDefs); sd != nil {
				l.sym.structDefs[sd.Name] = sd
			}
		case KindFunDecl:
			l.noteFunc(n)
		case KindVarDecl, KindParam:
			l.noteVar(n, &ignored)
		}
	}
	return decls
}

// noteParams, called at the start of every block, makes the parameters and the
// names of the function known in the body of a function definition.
func (l *lexer) noteParams() {
	if len(l.scope.scopes) == 2 {
		l.noteDecls(l.params)
		for _, name := range funcNames {
			l.noteDecls([]*Node{l.funcNameDecl(name)})
		}
	}
	l.params = nil
}

func (l *lexer) noteFunc(n *Node) {
	l.sym.noteAligned(n) // its attributes come later
	c := *n
	if !c.IsExtern && len(c.Children) > 0 {
		c.Children = c.Children[:len(c.Children)-1] // without the body
	}
	c.IsExtern = true
	var ignored []string
	checkFunDecl(&c, l.sym, &ignored)
	if e := l.sym.globals[c.Name]; e != nil && e.isConst {
		// The function hides an enumeration constant of an enclosing scope.
		restoreLater(l, l.sym.globals, c.Name)
		delete(l.sym.globals, c.Name)
	}
}

func (l *lexer) noteVar(n *Node, errs *[]string) {
	c := *n
	c.Children = nil
	c.TypeofExpr = n.TypeofExpr.clone()
	resolveTypeof(&c, l.sym, errs)
	if c.Kind == KindFunDecl {
		l.noteFunc(&c)
		l.sym.noteAligned(n)
		return
	}
	was := l.sym.globals[c.Name]
	bound := l.atFileScope() && was != nil && was.typ == TypeIntArray && was.ct.Len > 0 // by an earlier declaration
	if n.Constexpr && len(n.Children) > 0 && c.Kind == KindVarDecl {
		l.sym.constexprs = true
		if bound {
			c.Unbound = false
		}
		c.Init = planInit(&c, n.Children[0].clone(), true, l.sym, errs)
	} else if n.Kind == KindVarDecl && c.Unbound && len(n.Children) > 0 && !bound {
		planInit(&c, n.Children[0].clone(), false, l.sym, errs) // completes the bound
	}
	ct := typeOf(&c)
	if bound && c.Unbound {
		ct = was.ct
	}
	if n.Kind == KindParam {
		ct = decay(ct)
	}
	if was != nil && !was.isConst && (l.atFileScope() || n.IsExtern && (was.isGlobal || was.decl != nil && was.decl.IsExtern)) && compatible(ct, was.ct) {
		ct = compositeType(ct, was.ct) // of the same object: with what the earlier declaration knows
	}
	e := &symEntry{name: c.Name, typ: ct.Kind, ct: ct, isGlobal: l.inner() == l.scope.scopes[0],
		isConst: c.IsConst, constVal: c.Val, decl: n,
		array: n.Kind == KindParam && (n.ArrayParam || typeOf(&c).Kind == TypeIntArray)}
	if was != nil && l.atFileScope() {
		e.align = was.declaredAlign() // of an earlier declaration of the object
		e.isStatic = was.isStatic     // and its linkage (externInit)
	}
	e.isStatic = e.isStatic || n.IsStatic
	e.constexpr, e.init = n.Constexpr, c.Init
	l.note(c.Name, e)
}

// clone returns a deep copy of the tree. Types are shared: they are not
// modified after parsing.
func (n *Node) clone() *Node {
	if n == nil {
		return nil
	}
	c := *n
	c.TypeofExpr = n.TypeofExpr.clone()
	c.Children = make([]*Node, len(n.Children))
	for i, child := range n.Children {
		c.Children[i] = child.clone()
	}
	return &c
}

// nameNode is the primary expression name. An enumeration constant is replaced
// by its value here, where the scopes are those of this point of the program:
// one declared later in the block, or in a statement that has ended, is not
// meant.
func (l *lexer) nameNode(name string) *Node {
	l.usesName(name)
	l.fileFuncName(name)
	if e := l.sym.globals[name]; e != nil && e.isConst {
		if is128(e.typ) {
			n := &Node{Kind: KindCast, Type: e.typ, Children: []*Node{{Kind: KindNum, Val: e.constVal, Type: e.constKind}}}
			if e.ct != nil && e.ct.Alt {
				n.CT = e.ct
			}
			return n
		}
		n := &Node{Kind: KindNum, Val: e.constVal, Type: e.typ}
		if e.ct != nil && e.ct.Alt {
			n.CT = e.ct
		}
		return n
	}
	return &Node{Kind: KindVar, Name: name}
}
