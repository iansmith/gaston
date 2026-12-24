// shiftcount.go — shifts by a constant that is out of range.
//
// A shift by a negative count or by the width of the type or more has no
// value in C. gcc warns, and folds the second kind in a constant expression as
// if the bits were shifted out one by one: 1 << 32 is 0 and -1 >> 32 is -1.
// It does not in the bound of an array, which then is no constant
// (symTable.wideShift), and it folds no shift by a negative count. A shift that is left
// to the running program does what the machine does: it takes the count modulo
// the width.
//
// The third warning is for a constant whose bits do not fit when it is
// shifted: 3 << 31. As in gcc none is given in C90, nor for a 1 that is
// shifted into the sign, and none of the three in an operand that is not
// evaluated.
package main

import (
	"fmt"
	"math/big"
)

// checkShifts gives warn the warnings for the shifts in the checked tree n.
func (st *symTable) checkShifts(n *Node, errs *[]string, warn func(string)) {
	if n == nil {
		return
	}
	defer st.leave(st.enter(n.Pos, errs), errs)
	truth := func(e *Node) (value, known bool) {
		v, ok := st.evalConst(e)
		return ok && (v.isAddr() || v.ival != 0 || v.hi != 0 || v.fval != 0 || v.cplx), ok
	}
	evaluated := n.Children
	switch n.Kind {
	case KindStructDef, KindEnumDef:
		return
	case KindTernary:
		if yes, known := truth(n.Children[0]); known && yes {
			evaluated = n.Children[:2]
		} else if known {
			evaluated = []*Node{n.Children[0], n.Children[2]}
		}
	case KindLogAnd, KindLogOr:
		if yes, known := truth(n.Children[0]); known && yes == (n.Kind == KindLogOr) {
			evaluated = n.Children[:1]
		}
	}
	for _, child := range evaluated {
		st.checkShifts(child, errs, warn)
	}
	if (n.Kind == KindBinOp || n.Kind == KindCompoundAssign) && (n.Op == "<<" || n.Op == ">>") {
		st.checkShift(n, warn)
	}
}

// checkShift gives the warning for the shift n, if it deserves one.
func (st *symTable) checkShift(n *Node, warn func(string)) {
	ln, rn := n.Children[0], n.Children[1]
	if intBits(ln.Type) == 0 || intBits(rn.Type) == 0 {
		return
	}
	r, ok := st.evalConst(rn)
	if !ok || r.isFP || r.cplx || r.isAddr() {
		return
	}
	t := promoted(ln).kind
	width, count := intBits(t), intValue(r, rn.Type)
	side := map[string]string{"<<": "left", ">>": "right"}[n.Op]
	switch {
	case count.Sign() < 0:
		warn(side + " shift count is negative")
		return
	case count.Cmp(big.NewInt(int64(width))) >= 0:
		warn(side + " shift count >= width of type")
		return
	case n.Op == ">>" || n.Kind != KindBinOp || isUnsignedType(t) || cStd.version < "199901L":
		return
	}
	l, ok := st.evalConst(ln)
	if !ok || l.isFP || l.cplx || l.isAddr() {
		return
	}
	l, _ = l.convert(ln.Type, t)
	x := intValue(l, t)
	needs := new(big.Int).Set(x)
	if x.Sign() < 0 {
		needs.Not(needs)
	}
	bits := needs.BitLen() + 1 + int(count.Int64())
	if bits > width+1 || bits == width+1 && x.Sign() < 0 {
		warn(fmt.Sprintf("result of '%s << %s' requires %d bits to represent, but '%s' only has %d bits",
			x, count, bits, gccTypeName(leafCType(t)), width))
	}
}

// shiftWarnings gives the warnings for the constant expression that was folded
// last.
func (l *lexer) shiftWarnings() {
	var ignored []string
	l.sym.checkShifts(l.folded, &ignored, l.warn)
}
