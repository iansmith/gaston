package main

import (
	"cmp"
	"slices"
)

// caserange.go: the labels of a switch as gcc keeps them, which gives its
// rules for case ranges ("case 1 ... 3:", a GNU extension) and the diagnostics
// of labels that the type of the controlling expression cannot have.

// caseRange is the Val of a KindCase node that was written "case low ... high".
const caseRange = -2

// caseBound is a case value in the promoted type of the controlling
// expression, as a number of 128 bits in two's complement.
type caseBound struct {
	hi int64
	lo uint64
}

// cmp compares two values of a type that is unsigned or not.
func (a caseBound) cmp(b caseBound, unsigned bool) int {
	switch {
	case a.hi == b.hi:
		return cmp.Compare(a.lo, b.lo)
	case unsigned:
		return cmp.Compare(uint64(a.hi), uint64(b.hi))
	}
	return cmp.Compare(a.hi, b.hi)
}

// caseEntry is a label with a value: the values low to high. ranged says that
// high is not low; a range with high below low is empty.
type caseEntry struct {
	low, high caseBound
	ranged    bool
	node      *Node
}

// caseTable has the labels of a switch in the order of their low values.
type caseTable struct {
	unsigned bool // the type of the values
	entries  []caseEntry
}

// add enters a label, and returns false for one that has a value of a label
// already there: the same low value, or an overlap with the label before it
// or after it in the order of the table. That is gcc's test (c_add_case_label)
// and it is done as gcc does it, because an empty range takes part in it with
// the bounds it was written with: after "case 5 ... 1:", which matches
// nothing, "case 5:" and "case 2 ... 7:" are duplicates and "case 3:" is not.
func (t *caseTable) add(e caseEntry) bool {
	i, found := slices.BinarySearchFunc(t.entries, e.low, func(have caseEntry, low caseBound) int {
		return have.low.cmp(low, t.unsigned)
	})
	if found {
		return false
	}
	if i > 0 && t.entries[i-1].ranged && t.entries[i-1].high.cmp(e.low, t.unsigned) >= 0 {
		return false
	}
	if i < len(t.entries) && e.ranged && t.entries[i].low.cmp(e.high, t.unsigned) <= 0 {
		return false
	}
	t.entries = slices.Insert(t.entries, i, e)
	return true
}

// checkCaseRange reports what there is to say about the range of the label c,
// whose bounds compare as order says, and returns whether it is a range still:
// one whose bounds are equal is a label with one value, and becomes that.
func (st *symTable) checkCaseRange(c *Node, order int, errs *[]string) bool {
	defer st.leave(st.enter(c.Pos, errs), errs)
	switch {
	case order == 0:
		c.Children = slices.Delete(c.Children, 1, 2)
		c.Val = 0
		return false
	case order > 0:
		st.warn("empty range specified")
	}
	return true
}

// checkCaseBounds warns about the labels of a switch that the type of its
// controlling expression ctl, before its promotion, has no value for, or not
// for all of a range. Such a label matches the values the type does have, as
// it would without the warning. gcc gives these warnings when the switch is
// complete, in the order of the values.
func (st *symTable) checkCaseBounds(ctl *Node, table caseTable, errs *[]string) {
	bits := intBits(ctl.Type)
	if ctl.BitWidth > 0 || bits >= 64 {
		return // a bit-field gets no such warning from gcc
	}
	minimum, maximum := caseBound{}, caseBound{lo: 1<<bits - 1}
	switch {
	case ctl.Type == TypeBool:
		maximum.lo = 1
	case !isUnsignedType(ctl.Type):
		maximum.lo >>= 1
		minimum = caseBound{hi: -1, lo: -(maximum.lo + 1)}
	}
	for _, e := range table.entries {
		below := func(b caseBound) bool { return b.cmp(minimum, table.unsigned) < 0 }
		above := func(b caseBound) bool { return b.cmp(maximum, table.unsigned) > 0 }
		outer := st.enter(e.node.Pos, errs)
		switch {
		case below(e.low) && below(e.high):
			st.warn("case label value is less than minimum value for type")
		case above(e.low) && above(e.high):
			st.warn("case label value exceeds maximum value for type")
		default:
			if below(e.low) && !below(e.high) {
				st.warn("lower value in case label range less than minimum value for type")
			}
			if !above(e.low) && above(e.high) {
				st.warn("upper value in case label range exceeds maximum value for type")
			}
		}
		st.leave(outer, errs)
	}
}

// caseSelects reports whether the label c, whose values checkCases folded to
// the type of the switch, is the label of the value want of that type: its
// value, or one of the values of its range, which are in the order of the
// type.
func caseSelects(c *Node, want int, unsigned bool) bool {
	low := c.Children[0].Val
	if c.Val != caseRange {
		return low == want
	}
	high := c.Children[1].Val
	if unsigned {
		return uint64(low) <= uint64(want) && uint64(want) <= uint64(high)
	}
	return low <= want && want <= high
}
