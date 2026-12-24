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
