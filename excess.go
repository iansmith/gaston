// excess.go — the arithmetic of _Float16 and __bf16 in float.
//
// A processor without the extension fp16 has no instructions for the
// arithmetic of _Float16, and none has them for a single __bf16. gcc then
// computes in float, and the value of an expression keeps the precision and
// the range of float until something converts it: an assignment, an
// initialization, an argument, a result, a cast. In "a + b + c" the first sum
// is not rounded to _Float16. The type of the expression is still _Float16.
//
// So an operation on these types becomes one on float, inside a cast to the
// type that has excessOp as its Op. What reads the value as it was computed,
// another operation or a conversion, takes the cast away (unrounded); with
// anything else it stays and rounds.
package main

// excessOp is the Op of the cast of a value that has been computed in float.
const excessOp = "excess"

func hasExcess(n *Node) bool { return n.Kind == KindCast && n.Op == excessOp }

// unrounded makes of n, a checked expression, the value that was computed for
// it, if it is one that would be rounded.
func unrounded(n *Node) {
	if hasExcess(n) {
		*n = *n.Children[0]
	}
}

// inFloat reports whether the arithmetic of the type t is done in float in
// the function being checked.
func (st *symTable) inFloat(t TypeKind) bool {
	return t == TypeBF16 || t == TypeFloat16 && !targetOf(st.currentFunc).with("fp16")
}

// widen makes the operands at the places, checked expressions, those of an
// operation in float, if that is what gcc does it in, and reports whether the
// result has excess precision then.
func (st *symTable) widen(operands ...*Node) bool {
	excess := false
	for _, n := range operands {
		excess = excess || st.inFloat(n.Type)
	}
	if !excess {
		return false
	}
	for _, n := range operands {
		if unrounded(n); isHalf(n.Type) && n.Type != TypeFP16 {
			inner := *n
			*n = Node{Kind: KindCast, Op: implicitCast, Type: TypeFloat, Pos: n.Pos, Children: []*Node{&inner}}
		}
	}
	return true
}

// excessResult makes n, an operation of the type t that has become one in
// float, the value of the type, with excess precision.
func (st *symTable) excessResult(n *Node, t TypeKind) TypeKind {
	inner := *n
	inner.Type = TypeFloat
	*n = Node{Kind: KindCast, Op: excessOp, Type: t, Pos: n.Pos, Children: []*Node{&inner}}
	return t
}

// widenRight does the same for the right operand of the compound assignment n.
// The left one is an object, whose value float has: it is enough that the
// other is a float where the common type would be too narrow for it.
func (st *symTable) widenRight(n *Node) {
	right := n.Children[1]
	unrounded(right)
	if isHalf(n.Children[0].Type) && !isIntegerType(right.Type) || !isArithCT(typeOf(right)) || isFPType(right.Type) && !isHalf(right.Type) {
		return
	}
	inner := *right
	*right = Node{Kind: KindCast, Op: implicitCast, Type: TypeFloat, Pos: right.Pos, Children: []*Node{&inner}}
}
