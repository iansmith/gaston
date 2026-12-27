package main

// deadcode.go — code that a constant condition makes unreachable.
//
// As under gcc, also without optimization, the operand of ?:, && or || and the
// body of an if, while or for that a constant condition excludes is not
// compiled, nor what a condition like "x && 0" excludes, whose value is known
// though it is not constant, so that a function called only there needs no definition. C
// libraries rely on it for calls that must never happen, for instance in macros
// that select a function by sizeof.

// condValue is what is known about a condition before the program runs.
type condValue uint8

const (
	condUnknown condValue = iota
	condFalse
	condTrue
	// The value is the same in every execution, but the condition is not a
	// constant expression and is evaluated all the same, for what its
	// operands do: f() && 0.
	condFalseAfter
	condTrueAfter
)

// value is c without the mark that the condition is evaluated.
func (c condValue) value() condValue {
	switch c {
	case condFalseAfter:
		return condFalse
	case condTrueAfter:
		return condTrue
	}
	return c
}

// evaluated reports whether the condition is compiled although its value is
// known.
func (c condValue) evaluated() bool { return c == condFalseAfter || c == condTrueAfter }

// after is c for a condition that is evaluated.
func (c condValue) after() condValue {
	switch c {
	case condFalse:
		return condFalseAfter
	case condTrue:
		return condTrueAfter
	}
	return c
}

// not is the value of !x for an x of value c.
func (c condValue) not() condValue {
	switch c {
	case condFalse:
		return condTrue
	case condTrue:
		return condFalse
	case condFalseAfter:
		return condTrueAfter
	case condTrueAfter:
		return condFalseAfter
	}
	return c
}

// checkCond type-checks a condition and records its value if it is constant.
// Conditions that depend on an address do not count: a weak symbol may be null.
func checkCond(n *Node, st *symTable, errs *[]string) {
	checkExpr(n, st, errs)
	unrounded(n)
	defer func(old bool) { st.noAddrs = old }(st.noAddrs)
	st.noAddrs = true
	if v, ok := st.evalConst(n); ok && v.isTrue() {
		n.Cond = condTrue
	} else if ok {
		n.Cond = condFalse
	} else {
		n.Cond = st.known(n)
	}
}

// known returns the value that every execution gives the condition n although
// n is not a constant expression: x && 0, x || 1, (x, 0), x & 0, x * 0, and
// what !, ?: and a conversion make of those. gcc folds them without
// optimization too, so a program may call a function that does not exist
// behind "if (err != OK && HAS_FEATURE)" with HAS_FEATURE 0. It is called for
// a checked expression, with st.noAddrs set.
func (st *symTable) known(n *Node) condValue {
	constant := func(n *Node) condValue {
		if v, ok := st.evalConst(n); ok && v.isTrue() {
			return condTrue
		} else if ok {
			return condFalse
		}
		return condUnknown
	}
	switch n.Kind {
	case KindLogAnd, KindLogOr:
		// The left operand went through checkCond. stop is its value that
		// leaves the right one out.
		stop := condFalse
		if n.Kind == KindLogOr {
			stop = condTrue
		}
		l, r := n.Children[0].Cond, st.known(n.Children[1])
		switch {
		case l.value() == stop:
			return l
		case l.evaluated():
			return r.after()
		case l != condUnknown:
			return r
		case r.value() == stop:
			return r.after()
		}
		return condUnknown
	case KindUnary:
		if n.Op == "!" {
			return st.known(n.Children[0]).not()
		}
	case KindCommaExpr:
		return st.known(n.Children[1]).after()
	case KindTernary:
		// The condition went through checkCond. A missing middle operand is
		// the condition itself.
		c, then, els := n.Children[0].Cond, n.Children[1], n.Children[2]
		t, e := condValue(condTrue), st.known(els)
		if then.Kind != KindCondValue {
			t = st.known(then)
		}
		switch {
		case c.value() == condTrue && !c.evaluated():
			return t
		case c.value() == condTrue:
			return t.after()
		case c.value() == condFalse && !c.evaluated():
			return e
		case c.value() == condFalse:
			return e.after()
		case t != condUnknown && t.value() == e.value() && then.Kind != KindCondValue:
			return t.after()
		}
		return condUnknown
	case KindBinOp:
		// An integer product or conjunction with the constant 0.
		if (n.Op == "*" || n.Op == "&") && isIntegerType(n.Type) && len(n.Children) == 2 {
			if constant(n.Children[0]) == condFalse || constant(n.Children[1]) == condFalse {
				return condFalseAfter
			}
		}
	case KindCast:
		// Zero stays zero. One stays nonzero; another value need not, in
		// a narrower type.
		inner := n.Children[0]
		v := st.known(inner)
		scalar := isIntegerType(n.Type) || isFPType(n.Type) || isPtrType(n.Type)
		if scalar && (v.value() == condFalse || v.value() == condTrue && (isLogical(inner) || n.Type == TypeBool)) {
			return v
		}
	case KindCall:
		// likely(x) is __builtin_expect(!!(x), 1): the first argument as
		// a long, after the hints.
		if (n.Name == "__builtin_expect" || n.Name == "__builtin_expect_with_probability") && len(n.Children) >= 2 {
			arg := n.Children[0]
			if v := st.known(arg); isLogical(arg) || v.value() == condFalse && isIntegerType(arg.Type) {
				return v.after()
			}
		}
	}
	return constant(n)
}

// isLogical reports whether n is an expression with the value 0 or 1.
func isLogical(n *Node) bool {
	return n.Kind == KindLogAnd || n.Kind == KindLogOr || n.Kind == KindUnary && n.Op == "!"
}

// genDecided compiles the condition cond for what its operands do, when
// excluded has used its value in place of a test.
func (g *irGen) genDecided(cond *Node) {
	if cond != nil && cond.Cond.evaluated() {
		g.genExpr(cond)
	}
}

// excluded reports whether code that runs only if cond has the value when is
// unreachable: cond has the other value and no label leads into the code.
func excluded(cond *Node, when condValue, code ...*Node) bool {
	if cond == nil || cond.Cond == condUnknown || cond.Cond.value() == when {
		return false
	}
	for _, n := range code {
		if hasLabel(n, false) {
			return false
		}
	}
	return true
}

// hasLabel reports whether n contains a label that a jump from outside n can
// have as its target. inSwitch says that n belongs to a switch inside the code
// in question, to which its case labels then belong.
func hasLabel(n *Node, inSwitch bool) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case KindLabel:
		return true
	case KindCase:
		if !inSwitch {
			return true
		}
	case KindSwitch:
		return hasLabel(n.Children[0], inSwitch) || hasLabel(n.Children[1], true)
	}
	for _, c := range n.Children {
		if hasLabel(c, inSwitch) {
			return true
		}
	}
	if n.Init != nil {
		for _, leaf := range n.Init.Leaves {
			if hasLabel(leaf.Expr, inSwitch) {
				return true
			}
		}
	}
	return false
}

// ── statements that nothing reaches ──────────────────────────────────────────
//
// gcc builds the flow graph of a function before it compiles it, without
// optimization too, and what no path from the entry reaches is not in the
// object file: the statements after a return, a goto, a break or a continue,
// after a loop that cannot end, and the cases of a switch whose value is known
// that it does not select. The rule here is the same for code without labels;
// a label, or a case label of a switch whose value is not known, is taken as
// reached, and everything from it on is compiled.

// decideSwitch records, for a switch whose controlling expression has one
// value in every execution, that the dispatch is known (sw.Cond, with the mark
// that the expression is evaluated all the same) and which label it selects
// (the Cond of that case or default; none if it selects nothing). It is called
// after checkCases, which has folded the case values.
func (st *symTable) decideSwitch(sw *Node) {
	ctl := sw.Children[0]
	ctlType := promoted(ctl)
	if !isIntegerType(ctl.Type) || is128(ctlType.kind) {
		return
	}
	defer func(old bool) { st.noAddrs = old }(st.noAddrs)
	st.noAddrs = true
	val, ok := st.knownInt(ctl)
	if !ok {
		return
	}
	dispatch := condValue(condTrueAfter)
	if _, constant := st.evalConst(ctl); constant {
		dispatch = condTrue
	}
	want := int(ctlType.constant(val))
	var selected, deflt *Node
	for _, c := range switchCases(sw.Children[1]) {
		switch {
		case c.Val == -1:
			deflt = c
		case c.Children[0].Kind != KindNum || c.Val == caseRange && c.Children[1].Kind != KindNum:
			return // a case that checkCases refused
		case caseSelects(c, want, isUnsignedType(ctlType.kind)):
			selected = c
		}
	}
	if selected == nil {
		selected = deflt
	}
	if selected != nil {
		selected.Cond = condTrue
	}
	sw.Cond = dispatch
}

// knownInt returns the value that every execution gives the integer
// expression n: that of a constant expression, of the right operand of a comma
// and of a conversion of those to an integer type; 0 for what known finds
// false, and 1 for a comparison or a logical operation that it finds true.
func (st *symTable) knownInt(n *Node) (int64, bool) {
	if v, ok := st.evalConst(n); ok {
		return v.ival, !v.isFP && !v.cplx && !v.isAddr()
	}
	switch n.Kind {
	case KindCommaExpr:
		return st.knownInt(n.Children[1])
	case KindCast:
		inner := n.Children[0]
		if !isIntegerType(n.Type) || !isIntegerType(inner.Type) || is128(n.Type) || is128(inner.Type) {
			return 0, false
		}
		v, ok := st.knownInt(inner)
		if n.Type == TypeBool && v != 0 {
			v = 1
		}
		return canonConst(v, n.Type), ok
	}
	comparison := n.Kind == KindBinOp && (n.Op == "==" || n.Op == "!=" || n.Op == "<" || n.Op == ">" || n.Op == "<=" || n.Op == ">=")
	switch k := st.known(n).value(); {
	case k == condFalse && isIntegerType(n.Type):
		return 0, true
	case k == condTrue && (isLogical(n) || comparison):
		return 1, true
	}
	return 0, false
}

// leadsTo reports whether the statement n is target under labels only, so that
// a jump to target starts n.
func leadsTo(n, target *Node) bool {
	for n != nil {
		if n == target {
			return true
		}
		if n.Kind != KindCase && n.Kind != KindLabel {
			return false
		}
		n = n.Children[len(n.Children)-1]
	}
	return false
}

// isStatement reports whether a block item is a statement, which can be left
// out, and not a declaration, whose object a later statement may name.
func isStatement(n *Node) bool {
	switch n.Kind {
	case KindExprStmt, KindCompound, KindSelection, KindIteration, KindFor, KindDoWhile, KindSwitch, KindCase,
		KindReturn, KindBreak, KindContinue, KindGoto, KindIndirectGoto, KindLabel, KindAsm, KindAsmTies:
		return true
	}
	return false
}

// ends reports whether control can reach the end of the statement n when it
// reaches n's start, if start says that something does, or a label in n.
// Where that takes more than the shape of the statement, the answer is yes.
// A call of a function that does not return (noreturn.go) ends the flow like
// a jump: after it as a statement, in an initializer, or in the condition of
// a statement, whose parts it then leaves to their labels.
func (g *irGen) ends(n *Node, start bool) bool {
	if n == nil {
		return start
	}
	if !start && !hasLabel(n, false) {
		return false
	}
	switch n.Kind {
	case KindReturn, KindGoto, KindIndirectGoto, KindBreak, KindContinue:
		return false
	case KindExprStmt:
		return len(n.Children) == 0 || !start || !g.neverReturns(n.Children[0])
	case KindVarDecl:
		return !start || !g.initNeverReturns(n)
	case KindLabel, KindCase:
		return g.ends(n.Children[len(n.Children)-1], true)
	case KindCompound:
		reached := start
		for _, c := range n.Children {
			if reached || hasLabel(c, false) {
				reached = g.ends(c, reached)
			}
		}
		return reached
	case KindSelection:
		// Children: [cond, then] or [cond, then, else]. The condition says
		// which arm is reached at its start.
		then, els := n.Children[1], (*Node)(nil)
		if len(n.Children) > 2 {
			els = n.Children[2]
		}
		cond := n.Children[0].Cond.value()
		start = start && !g.neverReturns(n.Children[0])
		return g.ends(then, start && cond != condFalse) || g.ends(els, start && cond != condTrue)
	case KindIteration:
		// Children: [cond, body]
		return g.loopEnds(n.Children[0], n.Children[1], start)
	case KindFor:
		// Children: [init, cond, post, body]
		return g.loopEnds(n.Children[1], n.Children[3], start && !g.forInitNeverReturns(n))
	case KindSwitch:
		// Children: [expr, body]. Without the dispatch only a label that
		// is not a case label leads into the body.
		body := n.Children[1]
		if start && g.neverReturns(n.Children[0]) && !hasLabel(body, true) {
			return false
		}
		// The statement is left by break, by a dispatch that selects
		// nothing, and at the end of the body, which only labels lead into.
		selects := false
		for _, c := range switchCases(body) {
			selects = selects || c.Val == -1
		}
		return hasJump(body, KindBreak) || start && !selects || g.ends(body, false)
	case KindDoWhile:
		// Children: [body, cond]. The loop is left by break, or after the
		// condition, which the end of the body and continue lead to.
		body, cond := n.Children[0], n.Children[1]
		if hasJump(body, KindBreak) {
			return true
		}
		if cond.Cond.value() == condTrue || g.neverReturns(cond) {
			return false
		}
		return g.ends(body, start) || hasJump(body, KindContinue)
	}
	return true
}

// loopEnds is ends for a while or for statement with the condition cond, nil
// for none. A loop without an end is left by break only, and so is one whose
// condition nothing reaches: it is entered at a label in the body, which does
// not lead back.
func (g *irGen) loopEnds(cond, body *Node, start bool) bool {
	if hasJump(body, KindBreak) {
		return true
	}
	if cond == nil || cond.Cond.value() == condTrue || g.neverReturns(cond) {
		return false
	}
	return start || g.loopsBack(body)
}

// loopsBack reports whether the body of a loop that is entered at a label in
// it leads to the test of the condition: by its end or by continue.
func (g *irGen) loopsBack(body *Node) bool {
	return g.ends(body, false) || hasJump(body, KindContinue)
}

// hasJump reports whether the body of a loop has a break or a continue (kind)
// that leaves or continues that loop: one that is not in a loop of its own,
// nor, for a break, in a switch.
func hasJump(n *Node, kind NodeKind) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case kind:
		return true
	case KindIteration, KindFor, KindDoWhile:
		return false
	case KindSwitch:
		if kind == KindBreak {
			return false
		}
	}
	for _, c := range n.Children {
		if hasJump(c, kind) {
			return true
		}
	}
	if n.Init != nil {
		for _, leaf := range n.Init.Leaves {
			if hasJump(leaf.Expr, kind) {
				return true
			}
		}
	}
	return false
}

// deadEntry describes a statement whose start nothing reaches, so that only a
// label in it leads into it, and what precedes the first one is not compiled:
// the body of a switch, the arm of an if that the condition excludes, the body
// of a loop whose condition is false, and a statement after a return or
// another jump.
type deadEntry struct {
	stmt *Node
	// The case labels of the enclosing switch lead nowhere, because its
	// dispatch is known or is itself not reached; but for selected, the
	// label that a known dispatch goes to, if any.
	noCases  bool
	selected *Node
}

// enters reports whether a jump can lead into the statement or declaration n
// inside the statement that entry describes.
func (entry deadEntry) enters(n *Node) bool {
	return hasLabel(n, entry.noCases) || entry.selects(n)
}

// selects reports whether the known dispatch of the switch goes to the start
// of the statement n.
func (entry deadEntry) selects(n *Node) bool {
	return entry.selected != nil && leadsTo(n, entry.selected)
}

// takeDead reports whether nothing reaches the start of the statement n that
// is about to be compiled, and how it is entered then.
func (g *irGen) takeDead(n *Node) (deadEntry, bool) {
	entry := g.dead
	if n == nil || entry.stmt != n {
		return deadEntry{}, false
	}
	g.dead = deadEntry{}
	return entry, true
}

// genDead compiles the statement n, whose start nothing reaches, for what the
// labels in it lead to; without one nothing of it is compiled. noCases says
// that the case labels of the enclosing switch are no way in.
func (g *irGen) genDead(n *Node, noCases bool) {
	entry := deadEntry{stmt: n, noCases: noCases}
	if n == nil || !entry.enters(n) {
		return
	}
	g.dead = entry
	g.genStmt(n)
	g.dead = deadEntry{}
}

// genLoopBody compiles the test of the condition of a while or for statement,
// which leaves the loop for end, and the body. Where the condition is known
// to be false and the loop is compiled for a label in the body, there is no
// test, and the body is compiled from the label on. It reports whether
// something reaches what follows the body in the loop: its end does, or a
// continue statement.
func (g *irGen) genLoopBody(cond, body *Node, end string) (back bool) {
	start := false // something reaches the start of the body
	switch {
	case cond == nil:
		start = true
		g.genStmt(body)
	case cond.Cond.value() == condFalse:
		g.genDecided(cond)
		g.emitJump(end)
		g.genDead(body, false)
	case g.neverReturns(cond):
		g.genExpr(cond)
		g.genDead(body, false)
	default:
		start = true
		g.branch(IRJumpF, cond, end)
		g.genStmt(body)
	}
	return g.ends(body, start) || hasJump(body, KindContinue)
}

// knownDispatch returns the label that the switch n goes to, if that is known
// and the body is a block of which the label heads a statement; then the
// statements of the block that the label does not lead to can be left out.
func knownDispatch(n *Node, cases []*Node) (selected *Node, ok bool) {
	body := n.Children[1]
	if n.Cond == condUnknown || body.Kind != KindCompound {
		return nil, false
	}
	for _, c := range cases {
		if c.Cond == condTrue {
			selected = c
		}
	}
	if selected == nil {
		return nil, true
	}
	for _, item := range body.Children {
		if leadsTo(item, selected) {
			return selected, true
		}
	}
	return nil, false
}
