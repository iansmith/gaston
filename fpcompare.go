package main

// fpcompare.go — which floating-point comparisons raise the invalid exception.

// quietCompares maps the builtins behind isless and its relatives to the
// comparisons of which one has to hold. Unlike the operators < <= > >= they do
// not raise the invalid exception for a quiet NaN.
var quietCompares = map[string][]IROpCode{
	"__builtin_isless":         {IRFLt},
	"__builtin_islessequal":    {IRFLe},
	"__builtin_isgreater":      {IRFGt},
	"__builtin_isgreaterequal": {IRFGe},
	"__builtin_islessgreater":  {IRFLt, IRFGt},
	"__builtin_isunordered":    nil, // x is a NaN or y is a NaN
}

// signalsNaN reports whether q is a comparison that raises the invalid
// exception for a quiet NaN (C Annex F, F.9.3).
func (q Quad) signalsNaN() bool {
	return !q.Quiet && q.Op != IRFEq && q.Op != IRFNe
}

func declareQuietCompares(funcs map[string]*FuncSig) {
	for name := range quietCompares {
		funcs[name] = &FuncSig{Name: name, ReturnType: TypeInt,
			Params: []TypeKind{TypeDouble, TypeDouble}, ParamPointees: []*CType{nil, nil}}
	}
}

// quietCompare evaluates one of quietCompares on two constants.
func quietCompare(name string, x, y quad) bool {
	less, greater := fpCompare("<", x, y), fpCompare(">", x, y)
	switch name {
	case "__builtin_isless":
		return less
	case "__builtin_islessequal":
		return fpCompare("<=", x, y)
	case "__builtin_isgreater":
		return greater
	case "__builtin_isgreaterequal":
		return fpCompare(">=", x, y)
	case "__builtin_islessgreater":
		return less || greater
	}
	return x.isNaN() || y.isNaN()
}

// quietCompareType is the type in which a call of one of quietCompares compares.
func quietCompareType(n *Node) TypeKind {
	for _, arg := range n.Children {
		if arg.Type == TypeQuad {
			return TypeQuad
		}
	}
	return TypeDouble
}

func (g *irGen) genQuietCompare(n *Node) IRAddr {
	if quietCompareType(n) == TypeQuad {
		x := g.genExprAs(n.Children[0], TypeQuad)
		return g.quadQuietCompare(n.Name, x, g.genExprAs(n.Children[1], TypeQuad))
	}
	x, y := g.builtinArg(n, 0), g.builtinArg(n, 1)
	var holds []IRAddr
	if n.Name == "__builtin_isunordered" {
		for _, v := range []IRAddr{x, y} {
			holds = append(holds, g.newTemp())
			g.emit(Quad{Op: IRFIsNaN, Dst: holds[len(holds)-1], Src1: v})
		}
	}
	for _, op := range quietCompares[n.Name] {
		holds = append(holds, g.newTemp())
		g.emit(Quad{Op: op, Dst: holds[len(holds)-1], Src1: x, Src2: y, Quiet: true})
	}
	if len(holds) == 1 {
		return holds[0]
	}
	return g.binTemp(IRBitOr, holds[0], holds[1])
}
