package main

// deadcode.go — code that a constant condition makes unreachable.
//
// As under gcc, also without optimization, the operand of ?:, && or || and the
// body of an if, while or for that a constant condition excludes is not
// compiled, so that a function called only there needs no definition. C
// libraries rely on it for calls that must never happen, for instance in macros
// that select a function by sizeof.

// condValue is what is known about a condition before the program runs.
type condValue uint8

const (
	condUnknown condValue = iota
	condFalse
	condTrue
)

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
	}
}

// excluded reports whether code that runs only if cond has the value when is
// unreachable: cond has the other value and no label leads into the code.
func excluded(cond *Node, when condValue, code ...*Node) bool {
	if cond == nil || cond.Cond == condUnknown || cond.Cond == when {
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
