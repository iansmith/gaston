package main

import "strings"

// vmcheck.go: where a VM structure (vmlayout.go) may be used as a value.
//
// The places that move structures around take their size for a constant, but
// for the few that are listed here. Everything else is refused, and so is a
// new kind of expression until somebody has looked at it: the size taken for
// a constant would be silent wrong code.

type runTimeChecker struct {
	st   *symTable
	errs *[]string
	seen map[*Node]bool // an initializer is reached through its plan too
	defs []*Node        // the definitions in the function, in order
}

// checkRunTimeStructs checks the uses of VM structures in the function fn.
func checkRunTimeStructs(fn *Node, st *symTable, errs *[]string) {
	if !st.runTimeStructs || len(*errs) > 0 {
		return
	}
	c := &runTimeChecker{st: st, errs: errs, seen: map[*Node]bool{}}
	for _, child := range fn.Children[:len(fn.Children)-1] {
		c.object(child)
	}
	c.walk(fn.Children[len(fn.Children)-1])
	fn.RunTimeStructs = c.defs
}

func (c *runTimeChecker) refuse(n *Node, tag, form string) {
	c.st.errorAt(n, c.errs, "%s of %s, whose size is known only at run time, is not supported", form, c.st.structDefs[tag].title())
}

// object checks the declaration n.
func (c *runTimeChecker) object(n *Node) {
	ct := typeOf(n)
	for ct.Kind == TypeIntArray {
		ct = ct.Pointee
	}
	if ct.Kind == TypeStruct && ct.Atomic && sizeVarOf(ct, c.st.structDefs) != "" {
		c.refuse(n, ct.Tag, "an _Atomic object")
	}
}

func (c *runTimeChecker) walk(n *Node) {
	if n == nil || c.seen[n] {
		return
	}
	c.seen[n] = true
	switch n.Kind {
	case KindFunDecl, KindEnumDef, KindExternNote:
		return
	case KindStructDef:
		c.defs = append(c.defs, n)
		return
	case KindVarDecl:
		c.object(n)
	}
	for i, child := range n.Children {
		if child != nil {
			c.use(n, i, child)
			c.walk(child)
		}
	}
	if n.Init != nil {
		for i := range n.Init.Leaves {
			c.walk(n.Init.Leaves[i].Expr)
		}
	}
}

// use checks the operand n, the child i of parent.
func (c *runTimeChecker) use(parent *Node, i int, n *Node) {
	switch n.Kind {
	case KindVarDecl, KindParam, KindFunDecl, KindStructDef, KindEnumDef, KindExternNote:
		return
	}
	defs := c.st.structDefs
	if isRunTimeStruct(n, defs) {
		if form := c.value(n); form != "" {
			c.refuse(n, n.StructTag, form)
			return
		}
		if form := c.place(parent, i, n); form != "" {
			c.refuse(n, n.StructTag, form)
			return
		}
	}
	if by := heldBy(n, defs); by != nil {
		if form := c.held(parent, i, n); form != "" {
			if by.Kind != KindStmtExpr {
				form = strings.Replace(form, "a statement expression with the value", "a call that returns an object", 1)
			}
			c.refuse(n, by.StructTag, form)
		}
	}
}

// value returns "" if the expression n, a VM structure, is of a kind that the
// code generator knows, or else what it is.
func (c *runTimeChecker) value(n *Node) string {
	if typeOf(n).Atomic {
		return "the use of an _Atomic object"
	}
	switch n.Kind {
	case KindVar, KindFieldAccess, KindIndexExpr, KindDeref, KindAssign, KindCommaExpr, KindTernary, KindVAArg,
		KindCall, KindFuncPtrCall, KindIndirectCall:
		return ""
	case KindStmtExpr:
		if last := n.Children[len(n.Children)-1]; last.Kind == KindExprStmt && len(last.Children) == 1 && last.Name == "" {
			return ""
		}
		return "a statement expression with this end and the type"
	case KindCast:
		if from := n.Children[0]; from.Type == TypeStruct && from.StructTag == n.StructTag {
			return ""
		}
		return "a cast to the type"
	case KindCompoundLit:
		return "a compound literal"
	}
	return "this expression with the type"
}

// place returns "" if the child i of parent may be the VM structure n, or else
// what the use is.
func (c *runTimeChecker) place(parent *Node, i int, n *Node) string {
	switch parent.Kind {
	case KindExprStmt:
		if parent.Name == "" || strings.ContainsAny(parent.Name, "mogVQ") {
			return ""
		}
		return "a register operand of an asm"
	case KindAssign, KindFieldAccess, KindAddrOf, KindCommaExpr, KindReturn:
		return ""
	case KindFor:
		if i == 0 || i == 2 {
			return ""
		}
	case KindTernary:
		if i > 0 {
			return ""
		}
	case KindCast:
		if parent.Type == TypeVoid || parent.Type == TypeStruct && parent.StructTag == n.StructTag {
			return ""
		}
		return "the conversion"
	case KindCall:
		if parent.AtomicCall == nil && !isBuiltinName(parent.Name) {
			return ""
		}
		return "the use as an argument of a builtin function"
	case KindFuncPtrCall:
		return ""
	case KindIndirectCall:
		if i > 0 {
			return ""
		}
	case KindInitList, KindInitEntry, KindVarDecl:
		return "initialization with the value"
	case KindAsm, KindAsmTies:
		return "an asm operand"
	}
	return "this use of the value"
}

// held returns "" if parent, whose child i is n, releases the object of a
// statement expression that n leaves allocated or hands it on, or else what
// the use is.
func (c *runTimeChecker) held(parent *Node, i int, n *Node) string {
	array := n.Type == TypeIntArray
	switch parent.Kind {
	case KindExprStmt:
		if parent.Name != "" {
			return "an asm operand in a statement expression with the value"
		}
	case KindCommaExpr:
		if i == 1 && array {
			return "an array in a statement expression with the value"
		}
	case KindAddrOf:
		return "the address of a statement expression with the value"
	case KindTernary:
		if isRunTimeStruct(n, c.st.structDefs) {
			return "an operand of ?: that is a statement expression with the value"
		}
	case KindAssign, KindCompoundAssign, KindPostInc, KindPostDec, KindPreInc, KindPreDec:
		if i == 0 {
			return "an assignment to a statement expression with the value"
		}
	}
	if !array {
		return ""
	}
	switch parent.Kind {
	case KindExprStmt, KindIndexExpr, KindDeref, KindCommaExpr:
		return ""
	case KindCast:
		if parent.Type == TypeVoid {
			return ""
		}
	}
	return "an array in a statement expression with the value"
}

// isBuiltinName reports whether a call of name is or may be expanded by the
// compiler.
func isBuiltinName(name string) bool {
	for _, prefix := range []string{builtinPrefix, "__atomic_", "__sync_", "__c11_", "__va_"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
