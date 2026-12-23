package main

import "fmt"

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
	v, err := l.foldInt(n)
	if err != "" {
		l.Error("not an integer constant expression: " + err)
	}
	return v
}

func (l *lexer) foldInt(n *Node) (int, string) {
	c := n.clone() // checking rewrites the tree
	var errs []string
	t := checkExpr(c, l.sym, &errs)
	if len(errs) > 0 {
		return 0, errs[0]
	}
	if isFPType(t) {
		return 0, "it is a floating-point expression"
	}
	v, ok := l.sym.evalConst(c)
	if !ok || v.isFP || v.isAddr() {
		return 0, "it depends on a value known only at run time"
	}
	return int(v.ival), ""
}

// arrayBound stores the bound n in d: a constant makes an array, anything
// else a variable length array.
func (l *lexer) arrayBound(d *Declarator, n *Node) *Declarator {
	d.IsArray = true
	v, ok := l.tryConstInt(n)
	switch {
	case ok && v < 0:
		l.Error(fmt.Sprintf("size of array '%s' is negative", d.Name))
	case ok:
		d.ArraySize = v
	case l.atFileScope():
		d.ArraySize = l.constIntExpr(n) // reports the error
	default:
		d.IsVLA, d.VLAExpr = true, n
	}
	return d
}

// checkVLA reports what a variable length array cannot have.
func (l *lexer) checkVLA(ds *DeclSpec, d *Declarator) {
	switch {
	case d.IsVLA && (ds.IsStatic || ds.IsExtern):
		l.Error(fmt.Sprintf("size of static array '%s' is not constant", d.Name))
	case d.IsVLA && d.Init != nil:
		l.Error(fmt.Sprintf("variable length array '%s' cannot be initialized", d.Name))
	}
}

// typeNameBound adds the array bound n to tn.
func (l *lexer) typeNameBound(tn *TypeName, n *Node) *TypeName {
	v, ok := l.tryConstInt(n)
	switch {
	case ok && v < 0:
		l.Error("size of array type is negative")
	case !ok && l.atFileScope():
		v = l.constIntExpr(n) // reports the error
	case !ok:
		v = 1
		if tn.Count != nil {
			n = binNode("*", tn.Count, n)
		}
		tn.Count = n
	}
	tn.Dims = append(tn.Dims, v)
	return tn
}

// fixedType rejects variable length array types where only sizeof allows them.
func (l *lexer) fixedType(tn *TypeName) *TypeName {
	if tn.Count != nil {
		l.Error("variable length array type is only supported in sizeof")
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

// noteParams makes the parameters known in the body of a function definition.
// It is called at the start of every block.
func (l *lexer) noteParams() {
	if len(l.scope.scopes) == 2 {
		l.noteDecls(l.params)
	}
	l.params = nil
}

func (l *lexer) noteFunc(n *Node) {
	c := *n
	if !c.IsExtern && len(c.Children) > 0 {
		c.Children = c.Children[:len(c.Children)-1] // without the body
	}
	c.IsExtern = true
	var ignored []string
	checkFunDecl(&c, l.sym, &ignored)
}

func (l *lexer) noteVar(n *Node, errs *[]string) {
	c := *n
	c.Children = nil
	c.TypeofExpr = n.TypeofExpr.clone()
	resolveTypeof(&c, l.sym, errs)
	if c.Kind == KindFunDecl {
		l.noteFunc(&c)
		return
	}
	e := &symEntry{name: c.Name, typ: c.Type, isGlobal: l.atFileScope(), isConst: c.IsConst, constVal: c.Val,
		structTag: c.StructTag, pointee: c.Pointee, elemType: c.ElemType, elemPointee: c.ElemPointee}
	if n.Kind == KindVarDecl {
		if c.Type == TypeIntArray && c.Val <= 0 && !c.IsVLA && len(n.Children) > 0 {
			planInit(&c, n.Children[0].clone(), false, l.sym, errs) // completes the bound
		}
		e.setArray(&c)
	}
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
