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
// that it conflicts with. On something other than a function, such as a
// pointer to one, they say nothing about a symbol. What typeof declares at
// file scope or as extern may be a function (resolveTypeof); if it is an
// object, no call by its name asks.
func (l *lexer) applyReturning(n *Node, a declAttr) {
	byTypeof := n.Kind == KindVarDecl && n.TypeofExpr != nil && (len(l.frames) == 0 || n.IsExtern)
	if n.Kind != KindFunDecl && !byTypeof {
		return
	}
	s := l.symbolAttrs(n.Name)
	if l.holds(n, s, a) && a.kind == attrNoReturn {
		s.NoReturn = true
	}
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

// stdAttrs consumes a [[...]] specifier, after its opening brackets, and
// records what it says about returning: noreturn, which gcc knows by these
// names and also as _Noreturn, which is what <stdnoreturn.h> makes of the
// word, and GNU's attributes that noreturn conflicts with. Every other
// attribute in this syntax is passed over.
func (l *lexer) stdAttrs() {
	start := l.pos
	for depth := 2; l.pos < len(l.src) && depth > 0; l.pos++ {
		switch l.src[l.pos] {
		case '\n':
			l.line++
			for marker := true; marker && strings.HasPrefix(l.src[l.pos+1:], "#"); l.pos-- {
				l.pos++
				marker = l.lineMarker()
			}
		case '"', '\'':
			// A literal ends on its line; a quote that does not is a
			// character like any other here.
			if end := stringEnd(l.src, l.pos); end < len(l.src) && !strings.Contains(l.src[l.pos:end], "\n") {
				l.pos = end
			}
		case '[':
			depth++
		case ']':
			depth--
		}
	}
	body := withoutMarkers(l.src[start:min(l.pos, len(l.src))])
	for range 2 {
		body = strings.TrimSuffix(strings.TrimSpace(body), "]")
	}
	for _, attr := range splitAttrs(body) {
		name := strings.Join(strings.Fields(attr), "")
		scope := ""
		if i := strings.Index(name, "::"); i >= 0 {
			scope, name = name[:i], name[i+2:]
		}
		gnu := scope == "gnu" || scope == "__gnu__"
		standard := scope == "" && name == "_Noreturn"
		if n := len(name); n > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__") {
			name = name[2 : n-2]
		}
		a := declAttr{name: name, decl: l.frame.commas}
		switch {
		case standard || scope == "" && name == "noreturn":
			a.kind, a.name, a.num = attrNoReturn, "noreturn", standardSyntax
		case gnu && a.name == "noreturn":
			a.kind = attrNoReturn
		case gnu && returnsAttrs[a.name]:
			a.kind = attrReturns
		case gnu && a.name == "returns_twice":
			a.kind = attrReturnsTwice
		default:
			continue
		}
		// It belongs to the declaration it starts, or to the declarator
		// whose name it follows; after a type, or after the parameters, gcc
		// ignores it.
		switch {
		case l.frame.parens > 0:
			continue
		case l.startsDecl():
			a.decl = allDeclarators
		case l.prevTok != ID || !l.inDeclarator() || l.scope.afterType:
			continue
		}
		l.frame.attrs = append(l.frame.attrs, a)
	}
}

// startsDecl reports whether the next token is the first of a declaration or
// a statement.
func (l *lexer) startsDecl() bool {
	switch l.prevTok {
	case 0, int(';'), int('{'):
		return true
	case int('}'):
		return !l.closedStruct && !l.closedEnum // not after the body of a type
	}
	return false
}

// splitAttrs returns the attributes of an attribute list: what the commas
// outside parentheses and strings separate, each without its arguments.
func splitAttrs(list string) []string {
	var attrs []string
	depth, start, end := 0, 0, -1 // end: where the arguments of this one begin
	add := func(to int) {
		if end < 0 {
			end = to
		}
		if s := strings.TrimSpace(list[start:end]); s != "" {
			attrs = append(attrs, s)
		}
		start, end = to+1, -1
	}
	for i := 0; i < len(list); i++ {
		switch c := list[i]; {
		case c == '"' || c == '\'':
			for i++; i < len(list) && list[i] != c; i++ {
				if list[i] == '\\' {
					i++
				}
			}
		case c == '(' || c == '[' || c == '{':
			if depth == 0 && end < 0 {
				end = i
			}
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == ',' && depth == 0:
			add(i)
		}
	}
	add(len(list))
	return attrs
}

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
