package main

import "strings"

// discard.go: an expression whose value nothing uses.
//
// gcc compiles such an expression, without optimization too, for what it does
// and not for its value: "(void)&x;", "v[i];" and "x + f();" read nothing of
// x, v and i and leave no reference to x and v in the object file, so that a
// program links that only names an object or a function which no file defines.
// What an expression does is to call, to assign, and to access a volatile
// object. The left operand of && and || and the first one of ?: are tested if
// what depends on them is not known; gcc does that too, and also for the last
// operand of && and ||.

// genDiscard generates what the expression n does.
func (g *irGen) genDiscard(n *Node) {
	outer := g.pos
	if n.Pos.line > 0 {
		g.pos = n.Pos
	}
	g.discardValue(n)
	g.pos = outer // not on a panic, as in genExpr
}

func (g *irGen) discardAll(nodes []*Node) {
	for _, n := range nodes {
		if n != nil {
			g.genDiscard(n)
		}
	}
}

func (g *irGen) discardValue(n *Node) {
	if g.discardRunTimeCall(n) {
		return
	}
	switch n.Kind {
	case KindNum, KindCharLit, KindFNum, KindStrLit, KindLabelAddr, KindCondValue:
	case KindVar, KindIndexExpr, KindDeref, KindFieldAccess:
		if !g.accessed(n) || n.Kind == KindVar && g.isFuncName(n) {
			g.discardPlace(n)
		} else if v := g.genExpr(n); n.Type == TypeStruct && !typeOf(n).Atomic {
			g.holdValue(g.aggregatePtr(v), typeOf(n)) // v is the object: this reads it
		}
	case KindAddrOf:
		g.discardPlace(n.Children[0])
	case KindBinOp, KindUnary, KindCast, KindCommaExpr:
		g.discardAll(n.Children)
	case KindLogAnd, KindLogOr:
		// The value of the left operand that needs the right one.
		needs := condValue(condTrue)
		if n.Kind == KindLogOr {
			needs = condFalse
		}
		if n.Children[0].Cond == needs {
			g.genDiscard(n.Children[1])
		} else {
			g.genExpr(n)
		}
	case KindTernary:
		if n.Type == TypeStruct && !isComplex(n) {
			g.genExpr(n) // gcc makes the copy
		} else {
			g.discardTernary(n)
		}
	case KindStmtExpr:
		g.lives.held++
		depth := g.scopeDepth()
		g.genCompound(&Node{Kind: KindCompound, Pos: n.Pos, Children: n.Children})
		g.leaveScope(depth)
		g.lives.held--
	case KindCall:
		if onlyValue(n.Name) {
			g.discardAll(n.Children)
		} else {
			g.genExpr(n)
		}
	default:
		g.genExpr(n)
	}
}

// discardPlace generates what the lvalue n does without an access to the
// object: its address is not used either.
func (g *irGen) discardPlace(n *Node) {
	switch n.Kind {
	case KindVar:
	case KindIndexExpr, KindDeref:
		g.discardAll(n.Children)
	case KindFieldAccess:
		if base := n.Children[0]; base.Type == TypeStruct {
			g.discardPlace(base)
		} else {
			g.genDiscard(base)
		}
	default:
		g.genDiscard(n)
	}
}

// accessed reports whether evaluating the lvalue n is an access that counts:
// the object is volatile or atomic. An array is not read as a whole, and a
// volatile structure or union is if it has the size of a register or two. (An
// _Atomic one is if gaston can read it: atomicLoad.) A part of a complex object
// is read with the object.
func (g *irGen) accessed(n *Node) bool {
	if n.Kind == KindFieldAccess && isComplex(n.Children[0]) {
		return g.accessed(n.Children[0])
	}
	ct := typeOf(n)
	switch {
	case ct.Kind == TypeIntArray:
		return false
	case ct.Atomic:
		return ct.Kind != TypeStruct || g.sizeof(ct) <= 8
	}
	return ct.Volatile && g.inRegister(ct)
}

// inRegister reports whether gcc moves an object of type ct as one integer (it
// has a mode other than BLKmode): it is scalar, or it and all its members have
// the size of an integer.
func (g *irGen) inRegister(ct *CType) bool {
	switch ct.Kind {
	case TypeStruct:
		if complexPart(ct.Tag) != nil {
			return true
		}
		def := g.prog.StructDefs[ct.Tag]
		if def == nil || def.SizeVar != "" {
			return false
		}
		for _, f := range def.Fields {
			if f.IsFlexArray || f.mustBytes() != 0 && !g.inRegister(fieldCType(&f)) {
				return false
			}
		}
	case TypeIntArray:
	default:
		return true
	}
	size := g.sizeof(ct)
	return size > 0 && size <= 16 && size&(size-1) == 0
}

// discardTernary is genTernary without a result.
func (g *irGen) discardTernary(n *Node) {
	cond, then, els := n.Children[0], n.Children[1], n.Children[2]
	switch {
	case excluded(cond, condTrue, then):
		g.genDecided(cond)
		g.genDiscard(els)
		return
	case excluded(cond, condFalse, els):
		g.genDecided(cond)
		g.genDiscard(then)
		return
	}
	elseLbl, endLbl := g.newLabel(), g.newLabel()
	g.branch(IRJumpF, cond, elseLbl)
	g.genDiscard(then)
	g.emitJump(endLbl)
	g.emitLabel(elseLbl)
	g.genDiscard(els)
	g.emitLabel(endLbl)
}

// onlyValue reports whether a call of the function name does nothing but
// compute a value: it is a builtin that gaston expands and that gcc drops when
// nothing uses that. The calls of functions that gcc drops too, those of the
// library such as strlen and __builtin_copysignf and those that are declared
// const or pure, are made.
func onlyValue(name string) bool {
	name, ok := strings.CutPrefix(name, builtinPrefix)
	return ok && (valueBuiltins[name] || absFuncs[name])
}

var valueBuiltins = attrSet(
	"clz", "clzl", "clzll", "ctz", "ctzl", "ctzll", "clrsb", "clrsbl", "clrsbll", "ffs", "ffsl", "ffsll",
	"parity", "parityl", "parityll", "popcount", "popcountl", "popcountll",
	"bswap16", "bswap32", "bswap64", "bswap128", "expect", "expect_with_probability",
	"isnan", "isnanf", "isnanl", "signbit", "signbitf", "signbitl", "copysign", "fma", "fmaf", "fmal",
	"isless", "islessequal", "isgreater", "isgreaterequal", "islessgreater", "isunordered",
	"complex", "conj", "conjf", "conjl", "creal", "crealf", "creall", "cimag", "cimagf", "cimagl")
