package main

// evalwarn.go: the warnings that GCC gives for what an expression would
// compute, and the places where it gives none because nothing is computed:
// the operand of sizeof, _Alignof and typeof, the controlling expression of
// _Generic, and the operand that a constant condition excludes, which is an
// arm of ?: or the right operand of && or ||. Elsewhere an expression counts
// as evaluated, also in a statement that cannot be reached: "if (0) x / 0;".

// unevaluatedExpr checks an operand that is not evaluated.
func (st *symTable) unevaluatedExpr(n *Node, errs *[]string) TypeKind {
	st.unevaluated++
	defer func() { st.unevaluated-- }()
	return checkExpr(n, st, errs)
}

// checkArm checks the operand n, which is evaluated only when the truth of
// cond, an operand that has been checked, is want.
func (st *symTable) checkArm(n, cond *Node, want bool, errs *[]string) TypeKind {
	if truth, known := st.constantTruth(cond); known && truth != want || !known && st.mayFold(cond) {
		return st.unevaluatedExpr(n, errs)
	}
	return checkExpr(n, st, errs)
}

// mayFold reports whether n, whose value gaston does not know, may have one
// in GCC all the same: a call with constant arguments, like strlen(""), which
// GCC folds for the functions it knows. Both arms are left alone then.
func (st *symTable) mayFold(n *Node) bool {
	if _, ok := st.evalConst(n); ok {
		return true
	}
	switch n.Kind {
	case KindCall, KindUnary, KindBinOp, KindTernary, KindLogAnd, KindLogOr, KindCast:
		for _, c := range n.Children {
			if !st.mayFold(c) {
				return false
			}
		}
		return true
	}
	return n.Kind == KindCondValue
}

// constantTruth reports whether the condition n is true, if that is known
// when compiling. GCC decides it for an integer constant expression and for a
// few more forms; an operand that it warns in and gaston does not is a warning
// less, the other way round would be one that GCC does not have. So whatever
// has a constant value here decides.
func (st *symTable) constantTruth(n *Node) (truth, known bool) {
	if _, scalar := scalarSize(decay(typeOf(n)).Kind); !scalar {
		return false, false // an error that has been reported
	}
	if n.Kind == KindUnary && n.Op == "!" {
		truth, known = st.constantTruth(n.Children[0])
		return !truth, known
	}
	v, ok := st.evalConst(n)
	switch {
	case !ok || v.weak:
		return false, false
	case v.isAddr():
		return true, true
	case v.cplx:
		return false, false
	case v.isFP:
		return v.fval != 0, true
	}
	return v.ival != 0 || v.hi != 0, true
}

// zeroConstant reports whether n, an operand that has been checked, is an
// integer constant of the value zero as GCC's warnings see one: an expression
// of an integer type that folds to zero. A comma operator and a compound
// literal do not fold there, and neither does the value of a const object.
func (st *symTable) zeroConstant(n *Node) bool {
	if !isIntegerType(decay(typeOf(n)).Kind) || isComplex(n) || !foldsInGCC(n) {
		return false
	}
	v, ok := st.evalConst(n)
	return ok && !v.isAddr() && !v.isFP && !v.cplx && v.ival == 0 && v.hi == 0
}

func foldsInGCC(n *Node) bool {
	if n == nil {
		return true
	}
	switch n.Kind {
	case KindCommaExpr, KindCompoundLit, KindStmtExpr, KindAssign, KindCompoundAssign, KindCall, KindIndirectCall:
		return false
	}
	for _, c := range n.Children {
		if !foldsInGCC(c) {
			return false
		}
	}
	return true
}

// warnDivision gives GCC's warning for a division or remainder whose divisor
// is an integer constant zero, whatever the dividend is.
func (st *symTable) warnDivision(op string, divisor *Node) {
	if st.unevaluated == 0 && (op == "/" || op == "%") && st.zeroConstant(divisor) {
		st.warn("division by zero")
	}
}
