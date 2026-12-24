package main

import (
	"fmt"
	"slices"
	"strings"
)

// noreturn.go — functions that are declared not to return.
//
// gcc ends the flow of control at a call of such a function, without
// optimization too: what follows the call is not in the object file, so a
// program may name a function there that does not exist. The declaration
// says it with the attribute noreturn, in the GNU or the standard syntax, or
// with _Noreturn, on any declaration of the function in the file: one after
// the call, or one in a block, counts as well.
//
// Only a call of the function by its name is such a call. One through a
// pointer whose type has the attribute returns as far as gaston knows, and so
// does one of a function declared with a typedef name that has it.
//
// A function that is declared so and returns all the same returns into the
// code that happens to follow the call, as under gcc.

// conflictingAttrs are the attributes that gcc does not accept together, each
// with those that it conflicts with: of two on one declaration of a function
// or on several, the first stays and the other is ignored with a warning.
// Neither _Noreturn nor the standard [[noreturn]] is ignored so, but the
// second is an attribute that others are ignored for.
var conflictingAttrs = map[string][]string{
	"alloc_align":        {"const", "pure", "noreturn"},
	"alloc_size":         {"const", "pure", "noreturn"},
	"const":              {"pure", "malloc", "alloc_align", "alloc_size", "noreturn"},
	"malloc":             {"const", "pure", "noreturn"},
	"noreturn":           {"const", "pure", "malloc", "returns_twice", "alloc_align", "alloc_size", "warn_unused_result"},
	"pure":               {"const", "malloc", "alloc_align", "alloc_size", "noreturn"},
	"returns_twice":      {"noreturn"},
	"warn_unused_result": {"noreturn"},
}

// returnsAttrs are those of them that gaston does nothing else with
// (ignoredAttrs).
var returnsAttrs = attrSet("alloc_align", "alloc_size", "const", "malloc", "pure", "warn_unused_result")

// aboutReturning reports whether an attribute of this kind takes part in that.
func aboutReturning(kind attrKind) bool {
	return kind == attrNoReturn || kind == attrReturns || kind == attrReturnsTwice
}

// standardSyntax marks, as the num of a declAttr, a noreturn written as the
// standard attribute and not as GNU's.
const standardSyntax = 1

// returningLast is the order in which gcc applies the attributes of a
// declaration as far as these are concerned: those of the declarators, then
// those before the first declarator, which are for all of them.
func returningLast(attrs []declAttr) []declAttr {
	last := func(a declAttr) bool { return aboutReturning(a.kind) && a.decl == allDeclarators }
	if !slices.ContainsFunc(attrs, last) {
		return attrs
	}
	var ordered, after []declAttr
	for _, a := range attrs {
		if last(a) {
			after = append(after, a)
		} else {
			ordered = append(ordered, a)
		}
	}
	return append(ordered, after...)
}

// applyReturning records the attribute noreturn of the declaration n, or one
// that it conflicts with, and reports whether it counts. On something other
// than a function, such as a pointer to one, they say nothing about a symbol.
// What typeof declares at file scope or as extern may be a function
// (resolveTypeof); if it is an object, no call by its name asks.
func (l *lexer) applyReturning(n *Node, a declAttr) bool {
	byTypeof := n.Kind == KindVarDecl && n.TypeofExpr != nil && (len(l.frames) == 0 || n.IsExtern)
	if n.Kind != KindFunDecl && !byTypeof {
		return true
	}
	s := l.symbolAttrs(n.Name)
	counts := l.holds(n, s, a)
	if counts && a.kind == attrNoReturn {
		s.NoReturn = true
	}
	return counts
}

// holds records the attribute a, one of conflictingAttrs, of the declaration n
// among those of its symbol s, and reports whether it counts. It does not if
// it conflicts with one that the function has, or if it says something about a
// result that the function does not have; gcc has a warning for each.
func (l *lexer) holds(n *Node, s *SymbolAttrs, a declAttr) bool {
	if a.num != standardSyntax || a.kind != attrNoReturn {
		conflict := false
		for _, other := range conflictingAttrs[a.name] {
			if s.held[other] {
				conflict = true
				l.warn(fmt.Sprintf("ignoring attribute '%s' because it conflicts with attribute '%s'", a.name, other))
			}
		}
		if conflict {
			return false
		}
	}
	if n.Kind == KindFunDecl {
		switch a.name {
		case "malloc", "alloc_size", "alloc_align":
			if !isAddressType(n.Type) {
				l.warn(fmt.Sprintf("'%s' attribute ignored on a function that does not return a pointer", a.name))
				return false
			}
		case "const", "pure":
			if n.Type == TypeVoid {
				l.warn(fmt.Sprintf("'%s' attribute on function returning 'void'", a.name))
			}
		case "warn_unused_result":
			if n.Type == TypeVoid {
				l.ignored(a)
				return false
			}
		}
	}
	if s.held == nil {
		s.held = make(map[string]bool)
	}
	s.held[a.name] = true
	return true
}

// symbolAttrs returns the attributes of the symbol name, to be changed.
func (l *lexer) symbolAttrs(name string) *SymbolAttrs {
	s := l.symAttrs[name]
	if s == nil {
		s = &SymbolAttrs{}
		l.symAttrs[name] = s
	}
	return s
}

// noReturn records that the function name is declared _Noreturn.
func (l *lexer) noReturn(name string) { l.symbolAttrs(name).NoReturn = true }

// noReturn reports whether a declaration of the function name says that it
// does not return, or gcc knows that of the name itself.
func (g *irGen) noReturn(name string) bool {
	if a := g.prog.SymAttrs[name]; a != nil && a.NoReturn {
		return true
	}
	switch strings.TrimPrefix(name, builtinPrefix) {
	case "unreachable", "trap", "longjmp":
		return strings.HasPrefix(name, builtinPrefix)
	case "abort", "exit", "_Exit", "_exit":
		return true
	}
	return false
}

// neverReturns reports whether the evaluation of the expression n never
// completes: it calls, whatever the values of its operands are, a function
// that does not return. A call through an object is a KindFuncPtrCall, and
// is taken to return.
func (g *irGen) neverReturns(n *Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case KindCall:
		if g.noReturn(n.Name) {
			return true
		}
		// A builtin need not evaluate its arguments.
		return !strings.HasPrefix(n.Name, builtinPrefix) && g.anyNeverReturns(n.Children)
	case KindLogAnd, KindLogOr:
		// The right operand is evaluated if the left one has the value
		// that does not decide the result.
		left, right := n.Children[0], n.Children[1]
		needs := condTrue
		if n.Kind == KindLogOr {
			needs = condFalse
		}
		return g.neverReturns(left) || left.Cond.value() == condValue(needs) && g.neverReturns(right)
	case KindTernary:
		cond, then, els := n.Children[0], n.Children[1], n.Children[2]
		switch known := cond.Cond.value(); {
		case g.neverReturns(cond):
			return true
		case known == condTrue:
			return g.neverReturns(then)
		case known == condFalse:
			return g.neverReturns(els)
		}
		return g.neverReturns(then) && g.neverReturns(els)
	case KindCommaExpr, KindAssign, KindCompoundAssign, KindBinOp, KindUnary, KindCast,
		KindDeref, KindAddrOf, KindFieldAccess, KindIndexExpr, KindArrayVar, KindArray2D,
		KindPostInc, KindPostDec, KindPreInc, KindPreDec, KindFuncPtrCall, KindIndirectCall:
		// Every operand is evaluated.
		return g.anyNeverReturns(n.Children)
	}
	return false
}

func (g *irGen) anyNeverReturns(nodes []*Node) bool {
	for _, n := range nodes {
		if g.neverReturns(n) {
			return true
		}
	}
	return false
}

// initNeverReturns reports whether the initialization of the object that n
// declares never completes. The initializer of a static object is not
// evaluated.
func (g *irGen) initNeverReturns(n *Node) bool {
	if n.Kind != KindVarDecl || n.IsStatic || n.IsExtern || n.IsConst || len(n.Children) == 0 {
		return false
	}
	if n.Children[0].Kind != KindInitList {
		return g.neverReturns(n.Children[0])
	}
	if n.Init != nil {
		for _, leaf := range n.Init.Leaves {
			if g.neverReturns(leaf.Expr) {
				return true
			}
		}
	}
	return false
}

// forInitNeverReturns reports whether the first clause of the for statement n
// never completes, so that nothing reaches its condition from there.
func (g *irGen) forInitNeverReturns(n *Node) bool {
	init := n.Children[0]
	if init == nil || init.Kind != KindCompound {
		return g.neverReturns(init)
	}
	return !g.ends(init, true)
}
