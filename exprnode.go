package main

// AST construction helpers for the expression section of grammar.y.

// TypeName is a C type-name (C11 §6.7.7) as used by casts, sizeof, _Alignof,
// compound literals and va_arg.
type TypeName struct {
	CT      *CType
	sizes   []*Node       // see declaredType and withSizes
	storage *literalClass // of a compound literal: see constexpr23.go
	unproto int           // how often it has "()" that is no prototype: strictproto.go
}

// node returns a node of the given kind carrying the type, in the same field
// layout a KindVarDecl uses.
func (tn *TypeName) node(kind NodeKind) *Node {
	ct := tn.CT
	unbound := ct.Kind == TypeIntArray && ct.Len < 0 && ct.SizeVar == ""
	if unbound {
		ct = arrayCType(ct.Pointee, 0) // the size comes from the initializer
	}
	n := ctNode(kind, ct, "")
	n.Unbound = unbound
	return n
}

// operand returns the type as an operand of a builtin that takes types.
func (tn *TypeName) operand() *Node {
	n := ctNode(KindTypeName, tn.CT, "")
	if n.TypeofExpr == nil {
		n.CT = tn.CT
	}
	return n
}

func binNode(pos srcPos, op string, l, r *Node) *Node {
	return &Node{Pos: pos, Kind: KindBinOp, Op: op, Children: []*Node{l, r}}
}

// indexNode builds base[idx], using the named-array forms when base is a
// plain variable so that codegen can address its storage directly.
func indexNode(pos srcPos, base, idx *Node) *Node {
	switch base.Kind {
	case KindVar:
		return &Node{Pos: pos, Kind: KindArrayVar, Name: base.Name, Children: []*Node{idx}}
	case KindArrayVar:
		return &Node{Pos: pos, Kind: KindArray2D, Name: base.Name, Children: []*Node{base.Children[0], idx}}
	}
	return &Node{Pos: pos, Kind: KindIndexExpr, Children: []*Node{base, idx}}
}

// callNode builds callee(args).
func callNode(callee *Node, args []*Node) *Node {
	if callee.Kind == KindVar {
		return &Node{Pos: callee.Pos, Kind: KindCall, Name: callee.Name, Parens: callee.Parens, Children: args}
	}
	return &Node{Pos: callee.Pos, Kind: KindIndirectCall, Children: append([]*Node{callee}, args...)}
}

// compoundLitNode builds (T){inits}.
func compoundLitNode(tn *TypeName, inits []*Node) *Node {
	n := tn.node(KindCompoundLit)
	n.Children = []*Node{{Kind: KindInitList, Children: inits}}
	return n
}

// designatedEntry nests the designators of ".a[1].b = init" from the outside
// in, one KindInitEntry each, with init in the innermost.
func designatedEntry(designators []*Node, init *Node) *Node {
	for i := len(designators) - 1; i >= 0; i-- {
		designators[i].Children = []*Node{init}
		init = designators[i]
	}
	return init
}

// rangeDesignator is the GNU designator "[first ... last]", which gives every
// element from first to last the value that follows.
func (l *lexer) rangeDesignator(pos srcPos, first, last int) *Node {
	if last < first {
		l.Error("empty index range in initializer")
		last = first
	}
	return &Node{Pos: pos, Kind: KindInitEntry, Op: "[", Val: first, Dim2: last - first}
}

// isLvalueForm reports whether n has the syntactic form of an lvalue.
func isLvalueForm(n *Node) bool {
	switch n.Kind {
	case KindIndexExpr:
		return !isVectorElems(n.Children[0]) || isLvalueForm(n.Children[0])
	case KindVar, KindArrayVar, KindArray2D, KindDeref:
		return true
	case KindCompoundLit:
		return n.Op != unionCastOp
	case KindFieldAccess:
		return n.Op == "->" || isLvalueForm(n.Children[0])
	}
	return false
}
