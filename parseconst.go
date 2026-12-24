package main

// Constant expressions fold while parsing, because array bounds, enumerators
// and bit-field widths are needed right away. The lexer therefore keeps a
// symbol table of the declarations seen so far (l.sym), scoped like typedef
// names, and folding is that of semcheck: checkExpr and then evalConst.

// tryConstInt returns the value of n if it is an integer constant expression.
func (l *lexer) tryConstInt(n *Node) (int, bool) {
	v, err := l.foldInt(n)
	return v, err == ""
}

// constIntExpr returns the value of n, and reports an error if that is not an
// integer constant expression.
func (l *lexer) constIntExpr(n *Node) int {
	v, _ := l.constIntTyped(n)
	return v
}

// constIntTyped is constIntExpr that returns the type of n too, for one of 128
// bits the type of 64 that has the value.
func (l *lexer) constIntTyped(n *Node) (int, TypeKind) {
	v, t, err := l.foldIntTyped(n)
	if err != "" {
		l.Error("not an integer constant expression: " + err)
		t = TypeInt
	}
	return v, t
}

// notConstant is what foldInt says of an expression that has a value, but not
// one that the compiler knows.
const notConstant = "it depends on a value known only at run time"

func (l *lexer) foldInt(n *Node) (int, string) {
	v, _, err := l.foldIntTyped(n)
	return v, err
}

func (l *lexer) foldIntTyped(n *Node) (int, TypeKind, string) {
	c := n.clone() // checking rewrites the tree
	var errs []string
	t := checkExpr(c, l.sym, &errs)
	if len(errs) > 0 {
		return 0, TypeInt, errs[0]
	}
	if isFPType(t) {
		return 0, TypeInt, "it is a floating-point expression"
	}
	if isPtrType(decay(typeOf(c)).Kind) {
		return 0, TypeInt, "it is a pointer"
	}
	v, ok := l.sym.evalConst(c)
	if ok && v.cplx {
		return 0, TypeInt, "it is a complex expression"
	}
	if !ok || v.isFP || v.isAddr() {
		return 0, TypeInt, notConstant
	}
	if !fits64(v, t) {
		return 0, TypeInt, "its value does not fit in 64 bits"
	}
	if is128(t) {
		if t = TypeLong; v.hi == 0 && v.ival < 0 {
			t = TypeUnsignedLong
		}
	}
	return int(v.ival), t, ""
}

// vlaMember is the error for a member of a structure or union that is a
// variable length array, or an array of them: a GNU extension, which makes the
// size of the type and the places of its members values of the run time. A
// member that points to such an array is no trouble, and is accepted where the
// array type has a typedef name; with the bound in the member's own declarator
// it gets this error too.
const vlaMember = "a variable length array in a structure is a GNU extension that gaston does not support"

// atRunTime reports whether the array bound n is an integer expression that
// only the running program can evaluate: the bound of a variable length array.
func (l *lexer) atRunTime(n *Node) bool {
	_, why := l.foldInt(n)
	return why == notConstant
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
	if n.Kind == KindVarDecl && c.Unbound && len(n.Children) > 0 && !bound {
		planInit(&c, n.Children[0].clone(), false, l.sym, errs) // completes the bound
	}
	ct := typeOf(&c)
	if bound && c.Type == TypeIntArray && ct.Len <= 0 {
		ct = was.ct
	}
	if n.Kind == KindParam {
		ct = decay(ct)
	}
	e := &symEntry{name: c.Name, typ: ct.Kind, ct: ct, isGlobal: l.inner() == l.scope.scopes[0],
		isConst: c.IsConst, constVal: c.Val, decl: n}
	if was != nil && l.atFileScope() {
		e.align = was.declaredAlign() // of an earlier declaration of the object
		e.isStatic = was.isStatic     // and its linkage (externInit)
	}
	e.isStatic = e.isStatic || n.IsStatic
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
	if e := l.sym.globals[name]; e != nil && e.isConst {
		return &Node{Kind: KindNum, Val: e.constVal, Type: e.typ}
	}
	return &Node{Kind: KindVar, Name: name}
}
