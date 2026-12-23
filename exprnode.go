package main

// AST construction helpers for the expression section of grammar.y.

import "strings"

// TypeName is a C type-name (C11 §6.7.7) as used by casts, sizeof, _Alignof,
// compound literals and va_arg.
type TypeName struct {
	CT    *CType
	Count *Node // product of the bounds that are not constant, which are 1 in CT
}

// node returns a node of the given kind carrying the type, in the same field
// layout a KindVarDecl uses.
func (tn *TypeName) node(kind NodeKind) *Node {
	ct := tn.CT
	if ct.Kind == TypeIntArray && ct.Len < 0 {
		ct = arrayCType(ct.Pointee, 0) // the size comes from the initializer
	}
	return ctNode(kind, ct, "")
}

// sizeofNode builds sizeof(T).
func (tn *TypeName) sizeofNode() *Node {
	n := tn.node(KindSizeof)
	if tn.Count != nil {
		count := &Node{Kind: KindCast, Type: TypeUnsignedLong, Children: []*Node{tn.Count}}
		n = binNode("*", count, n)
	}
	return n
}

func binNode(op string, l, r *Node) *Node {
	return &Node{Kind: KindBinOp, Op: op, Children: []*Node{l, r}}
}

// indexNode builds base[idx], using the named-array forms when base is a
// plain variable so that codegen can address its storage directly.
func indexNode(base, idx *Node) *Node {
	switch base.Kind {
	case KindVar:
		return &Node{Kind: KindArrayVar, Name: base.Name, Children: []*Node{idx}}
	case KindArrayVar:
		return &Node{Kind: KindArray2D, Name: base.Name, Children: []*Node{base.Children[0], idx}}
	}
	return &Node{Kind: KindIndexExpr, Children: []*Node{base, idx}}
}

// callNode builds callee(args).
func callNode(callee *Node, args []*Node) *Node {
	if callee.Kind == KindVar {
		return &Node{Kind: KindCall, Name: callee.Name, Children: args}
	}
	return &Node{Kind: KindIndirectCall, Children: append([]*Node{callee}, args...)}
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

// emptyAsmNode lowers an asm statement whose template is empty. Each operand is
// a KindExprStmt named by its constraint. With no instructions, a read-write
// operand keeps its value, so evaluating the operands is all there is to do; a
// write-only operand would be left undefined and is an error.
//
// The statement is also a barrier to the optimizer. gaston needs nothing for
// that: it evaluates every expression and performs every load and store in
// program order.
func emptyAsmNode(l *lexer, outputs, inputs []*Node) *Node {
	for _, o := range outputs {
		switch {
		case !strings.HasPrefix(o.Name, "+"):
			l.Error("inline asm with an empty template leaves output operand \"" + o.Name + "\" undefined")
		case !isLvalueForm(o.Children[0]):
			l.Error("asm output operand is not an lvalue")
		}
	}
	for _, i := range inputs {
		if strings.ContainsAny(i.Name, "+=") {
			l.Error("asm input operand has output constraint \"" + i.Name + "\"")
		}
	}
	return &Node{Kind: KindCompound, Children: append(outputs, inputs...)}
}

// isLvalueForm reports whether n has the syntactic form of an lvalue.
func isLvalueForm(n *Node) bool {
	switch n.Kind {
	case KindVar, KindArrayVar, KindArray2D, KindIndexExpr, KindDeref, KindCompoundLit:
		return true
	case KindFieldAccess:
		return n.Op == "->" || isLvalueForm(n.Children[0])
	}
	return false
}
