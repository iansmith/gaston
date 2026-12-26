package main

import "fmt"

// vectorbuiltin.go: __builtin_shuffle, __builtin_shufflevector and
// __builtin_convertvector.

const (
	shuffleBuiltin       = builtinPrefix + "shuffle"
	shuffleVectorBuiltin = builtinPrefix + "shufflevector"
	convertVectorBuiltin = builtinPrefix + "convertvector"
)

// convertVectorNode is __builtin_convertvector(e, tn).
func convertVectorNode(pos srcPos, e *Node, tn *TypeName) *Node {
	return &Node{Pos: pos, Kind: KindCall, Name: convertVectorBuiltin, Children: []*Node{e, tn.operand()}}
}

// checkVectorBuiltin types a call of one of these builtins; done reports that
// n is one. What the call needs beyond its operands is made part of the tree:
// the result of __builtin_convertvector is its type, and the elements that
// __builtin_shufflevector takes are constants.
func (st *symTable) checkVectorBuiltin(n *Node, errs *[]string) (t TypeKind, done bool) {
	fail := func(format string, args ...any) (TypeKind, bool) {
		*errs = append(*errs, fmt.Sprintf(format, args...))
		n.Type = TypeInt
		return TypeInt, true
	}
	switch n.Name {
	case convertVectorBuiltin:
		if len(n.Children) == 1 {
			return setType(n, typeOf(n)), true // checked before
		}
		to := unqualified(st.operandType(n.Children[1], errs))
		checkExpr(n.Children[0], st, errs)
		from, v := vectorNode(n.Children[0]), vectorCT(to)
		switch {
		case from == nil:
			return fail("'%s' first argument must be a vector", n.Name)
		case v == nil:
			return fail("'%s' second argument must be a vector type", n.Name)
		case from.n != v.n:
			return fail("'%s' number of elements of the first argument vector and the second argument vector type should be the same", n.Name)
		}
		n.Children = n.Children[:1]
		return setType(n, to), true

	case shuffleBuiltin:
		if len(n.Children) != 2 && len(n.Children) != 3 {
			return fail("wrong number of arguments to '%s'", n.Name)
		}
		for _, arg := range n.Children {
			checkExpr(arg, st, errs)
		}
		ct, last := unqualified(decay(typeOf(n.Children[0]))), n.Children[len(n.Children)-1]
		v, mask := vectorCT(ct), vectorNode(last)
		switch {
		case mask == nil || mask.isFP():
			return fail("'%s' last argument must be an integer vector", n.Name)
		case v == nil || vectorNode(n.Children[len(n.Children)-2]) == nil:
			return fail("'%s' arguments must be vectors", n.Name)
		case len(n.Children) == 3 && n.Children[1].StructTag != ct.Tag:
			return fail("'%s' argument vectors must be of the same type", n.Name)
		case v.n != mask.n:
			return fail("'%s' number of elements of the argument vector(s) and the mask vector should be the same", n.Name)
		case v.elemSize() != mask.elemSize():
			return fail("'%s' argument vector(s) inner type must have the same size as inner type of the mask", n.Name)
		}
		return setType(n, ct), true

	case shuffleVectorBuiltin:
		if len(n.Children) < 3 {
			return fail("too few arguments to '%s'", n.Name)
		}
		for _, arg := range n.Children {
			checkExpr(arg, st, errs)
		}
		a, b, count := vectorNode(n.Children[0]), vectorNode(n.Children[1]), len(n.Children)-2
		switch {
		case a == nil || b == nil:
			return fail("'%s' arguments must be vectors", n.Name)
		case !compatible(a.elem, b.elem):
			return fail("'%s' argument vectors must have the same element type", n.Name)
		case count&(count-1) != 0:
			return fail("'%s' must specify a result with a power of two number of elements", n.Name)
		}
		for i, arg := range n.Children[2:] {
			c, ok := st.evalConst(arg)
			switch {
			case !ok || c.isAddr() || !isIntegerType(arg.Type):
				return fail("invalid element index to '%s'", n.Name)
			case c.ival < -1 || c.ival >= int64(a.n+b.n):
				return fail("invalid element index '%d' to '%s'", c.ival, n.Name)
			}
			n.Children[2+i] = &Node{Kind: KindNum, Val: int(c.ival), Type: TypeInt, Pos: arg.Pos}
		}
		return setType(n, st.vectorType(a.elem, count)), true
	}
	return 0, false
}

// genVectorBuiltin generates a call of one of these builtins, whose name after
// "__builtin_" is name.
func (g *irGen) genVectorBuiltin(n *Node, name string) (IRAddr, bool) {
	switch name {
	case "convertvector":
		from, to := vectorNode(n.Children[0]), vectorNode(n)
		base := g.aggregatePtr(g.genExpr(n.Children[0]))
		return g.eachElem(n.StructTag, func(i int) IRAddr {
			return g.convert(g.loadElem(base, from, i), from.elem.Kind, to.elem.Kind)
		}), true

	case "shuffle":
		last := len(n.Children) - 1
		v, mask := vectorNode(n), vectorNode(n.Children[last])
		table := g.vectorPair(n.Children[:last])
		indexes := g.aggregatePtr(g.genExpr(n.Children[last]))
		return g.eachElem(n.StructTag, func(i int) IRAddr {
			index := g.convert(g.loadElem(indexes, mask, i), mask.elem.Kind, TypeLong)
			index = g.genArith("&", TypeLong, index, constAddr(v.n*last-1))
			return g.loadMem(g.binTemp(IRAdd, table, g.scale(index, v.elemSize())), 0, v.elem.Kind)
		}), true

	case "shufflevector":
		a, b := vectorNode(n.Children[0]), vectorNode(n.Children[1])
		x := g.aggregatePtr(g.vectorOperand(n.Children[0], n.Children[1]))
		y := g.aggregatePtr(g.genExpr(n.Children[1]))
		return g.eachElem(n.StructTag, func(i int) IRAddr {
			index := max(n.Children[2+i].Val, 0) // -1 asks for any value
			if index >= a.n {
				return g.loadElem(y, b, index-a.n)
			}
			return g.loadElem(x, a, index)
		}), true
	}
	return IRAddr{}, false
}

// vectorPair returns the address of the elements of one vector, or of two of
// one type behind each other.
func (g *irGen) vectorPair(vectors []*Node) IRAddr {
	if len(vectors) == 1 {
		return g.aggregatePtr(g.copyVector(vectors[0].StructTag, g.genExpr(vectors[0])))
	}
	v := vectorNode(vectors[0])
	_, base := g.newVector(vectorTag(v.elem, 2*v.n))
	for i, n := range vectors {
		g.emit(Quad{Op: IRStructCopy, Dst: g.addOffset(base, i*v.size()), Src1: g.genExpr(n), Src2: constAddr(v.size())})
	}
	return base
}
