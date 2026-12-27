package main

import (
	"fmt"
	"os"
	"slices"
)

// noreturnwarn.go: gcc's two warnings of a function that is declared not to
// return and does. Neither belongs to an option: only -w turns them off.
//
//	_Noreturn void f(int a)
//	{
//		if (a)
//			return;         function declared 'noreturn' has a 'return' statement
//	}                               'noreturn' function does return
//
// The first is about every return statement of a definition that is declared so
// up to there. The second is about a function whose end something reaches, or
// one of its return statements, and which is compiled: not an inline
// definition, nor a static inline function that nothing refers to. A later
// declaration counts for it. It stands at the return statement if the
// function has one and does not run off its end, else at the closing brace.

// funcEnd is what the parser knows of a function definition.
type funcEnd struct {
	brace    srcPos // the closing one
	noReturn bool   // the function is declared so, here or before
}

// defined applies the attributes of a function definition, decls (see
// endFunction), and notes what the warnings need.
func (l *lexer) defined(decls []*Node) []*Node {
	decls = l.applyAttrs(decls)
	n := decls[len(decls)-1]
	s := l.symAttrs[n.Name]
	if l.funcEnds == nil {
		l.funcEnds = make(map[*Node]funcEnd)
	}
	l.funcEnds[n] = funcEnd{brace: l.closed, noReturn: s != nil && s.NoReturn}
	return decls
}

// ownReturns returns which of the library functions that gcc knows not to
// return are functions of the program's own in the file decls: static, of
// another type, or defined in the old style without a declaration before. It
// calls known with the other definitions of them.
func ownReturns(decls []*Node, known func(*Node)) map[string]bool {
	own, declared := make(map[string]bool), make(map[string]bool)
	for _, n := range decls {
		if n.Kind != KindFunDecl || !slices.Contains(noReturnLibrary, n.Name) {
			continue
		}
		switch isDefinition := !n.IsExtern; {
		case n.IsStatic || !plainBuiltin(n.Name) || n.Fn != nil && !declaresBuiltin(n.Name, n.Fn),
			isDefinition && n.NoProto && !declared[n.Name]:
			own[n.Name] = true
		case isDefinition && !own[n.Name]:
			known(n)
		}
		declared[n.Name] = true
	}
	return own
}

var noReturnLibrary = []string{"abort", "exit", "_Exit", "_exit"}

// knownReturns notes the definitions of library functions.
func (l *lexer) knownReturns(decls []*Node) {
	if len(l.funcEnds) == 0 {
		return // the table of the library functions itself is parsed so
	}
	ownReturns(decls, func(n *Node) {
		if end, ok := l.funcEnds[n]; ok {
			end.noReturn = true
			l.funcEnds[n] = end
		}
	})
}

// returnStatement is called with the return statement n of the definition fn.
func (st *symTable) returnStatement(n, fn *Node) {
	if !st.funcEnds[fn].noReturn {
		return
	}
	outer := st.pos
	st.pos = returnPos(n)
	st.warn("function declared 'noreturn' has a 'return' statement")
	st.pos = outer
}

// returnPos returns the position that gcc gives a return statement: that of
// its value, if it has one.
func returnPos(n *Node) srcPos {
	if len(n.Children) > 0 && n.Children[0].Pos.line > 0 {
		return n.Children[0].Pos
	}
	return n.Pos
}

// flowMarks is what the generated code of a function does not say of its flow.
type flowMarks struct {
	noReturn bool         // the function is declared noreturn: only then is the rest of use
	jumps    map[int]bool // the conditional jumps of which gcc knows whether they are taken (condfold.go)
	stops    []int        // control does not reach these quads from the ones before them
	returns  []srcPos     // the return statements that were generated
	end      bool         // the return at the end of the body was generated too
}

// genAnyCall generates a call, and notes if control does not pass it.
func (g *irGen) genAnyCall(n *Node) IRAddr {
	var v IRAddr
	switch n.Kind {
	case KindCall:
		if v, ok := tgt.front.builtins().gen(g, n); ok {
			return v
		}
		v = g.genCall(n)
	case KindFuncPtrCall:
		v = g.genFuncPtrCall(n)
	default:
		v = g.genIndirectCall(n)
	}
	if g.callEnds(n) {
		g.flow.stops = append(g.flow.stops, len(g.fn.Quads))
	}
	return v
}

// promisedNoReturn reports whether the definition n is of a function that is
// declared not to return, and not a copy of an inline definition, which gcc
// does not make.
func (g *irGen) promisedNoReturn(n *Node) bool {
	end, ok := g.funcEnds[n]
	a := g.prog.SymAttrs[n.Name]
	return ok && (end.noReturn || a != nil && a.NoReturn)
}

// warnReturns is called with the definition n when its code is generated.
func (g *irGen) warnReturns(n *Node) {
	if !g.flow.noReturn || !g.returns(n) {
		return
	}
	pos := g.funcEnds[n].brace
	if !g.flow.end && len(g.flow.returns) == 1 {
		pos = g.flow.returns[0]
	}
	const msg = "'noreturn' function does return"
	line, isError := warnOpts.diagnostic(warningClass(msg), pos.file, pos.prefix(), msg, pos.usedIn())
	if line != "" {
		fmt.Fprintln(os.Stderr, line)
	}
	g.prog.Werror = g.prog.Werror || isError
}

// returns reports whether control can reach a return of the function n that
// was just generated, along the jumps of its code.
func (g *irGen) returns(n *Node) bool {
	quads := g.fn.Quads
	at := make(map[string]int)
	for i, q := range quads {
		if q.Op == IRLabel {
			at[q.Extra] = i
		}
	}
	stops := make(map[int]bool)
	for _, i := range g.flow.stops {
		stops[i] = true
	}
	seen := make([]bool, len(quads))
	work := []int{0}
	for _, label := range g.nestTargets() {
		work = append(work, at[nestPadLabel+label])
	}
	jump := func(label string) {
		if i, ok := at[label]; ok {
			work = append(work, i)
		}
	}
	for len(work) > 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
	next:
		for ; i < len(quads) && !seen[i]; i++ {
			seen[i] = true
			switch q := quads[i]; q.Op {
			case IRReturn:
				return true
			case IRJump:
				jump(q.Extra)
				break next
			case IRJumpT, IRJumpF:
				taken, known := g.flow.jumps[i]
				if taken || !known {
					jump(q.Extra)
				}
				if taken {
					break next
				}
			case IRAsm:
				for _, label := range q.asmStubs() {
					jump(label)
				}
			case IRNonlocalGoto:
				break next
			case IRIndirectJump:
				for _, label := range addressedLabels(n, nil) {
					jump("user_" + label)
				}
				break next
			}
			if stops[i+1] {
				break
			}
		}
	}
	return false
}

// addressedLabels appends to labels those whose address the code or the data
// of n takes.
func addressedLabels(n *Node, labels []string) []string {
	if n == nil {
		return labels
	}
	if n.Kind == KindLabelAddr {
		labels = append(labels, n.Name)
	}
	for _, c := range n.Children {
		labels = addressedLabels(c, labels)
	}
	if n.Init != nil {
		for _, leaf := range n.Init.Leaves {
			labels = addressedLabels(leaf.Expr, labels)
		}
	}
	return labels
}
