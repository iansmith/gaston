package main

import "fmt"

// nullptr23.go: nullptr and its type nullptr_t, of C2X, as GCC 13 has them.
//
// nullptr_t is represented as a pointer to an incomplete structure that no
// program can name: it has the size and the null value of a pointer, no other
// type is compatible with it, and nothing can be read through it. A value of
// it converts to any pointer type, to _Bool and to nullptr_t. Only null
// pointer constants convert to it. It has a truth value and compares equal to
// null pointers; no other operator takes it. As in GCC, the name
// nullptr_t is known in every mode and without <stddef.h>.

const nullptrTag = "<nullptr_t>"

func nullptrType() *CType { return ptrCType(structCType(nullptrTag)) }

func isNullptrT(ct *CType) bool {
	return ct.Kind == TypePtr && ct.Pointee != nil && ct.Pointee.Kind == TypeStruct && ct.Pointee.Tag == nullptrTag
}

// nullptrNode is the constant nullptr.
func nullptrNode(pos srcPos) *Node {
	zero := &Node{Pos: pos, Kind: KindNum, Type: TypeInt}
	n := &Node{Pos: pos, Kind: KindCast, Children: []*Node{zero}}
	setType(n, nullptrType())
	return n
}

// typeInMessage describes a scalar type in a message about nullptr_t.
func typeInMessage(ct *CType) string {
	if isNullptrT(ct) {
		return "a nullptr_t"
	}
	return typeClass(ct.Kind)
}

// nullptrConversion checks the conversion of the value from of type val to the
// type to, which are scalar, if one of them is nullptr_t. It reports whether
// that is so.
func (st *symTable) nullptrConversion(to, val *CType, from *Node, what string, errs *[]string) bool {
	switch {
	case isNullptrT(val):
		if !isPtrType(to.Kind) && to.Kind != TypeBool {
			st.report(errs, always, "%s: a nullptr_t cannot be converted to %s", what, typeInMessage(to))
		}
	case isNullptrT(to):
		if !st.isNullPointerConst(from) {
			st.report(errs, always, "%s: %s cannot be converted to a nullptr_t", what, typeInMessage(val))
		}
	default:
		return false
	}
	return true
}

// nullptrOperands checks the operands l and r of the binary operator op, or of
// "?:", if one of them is a nullptr_t. It reports whether that is so and
// nothing remains to be checked. Struct and void operands are left to
// checkValues.
func (st *symTable) nullptrOperands(op string, l, r *Node, errs *[]string) bool {
	lt, rt := unqualified(decay(typeOf(l))), unqualified(decay(typeOf(r)))
	if !isNullptrT(lt) && !isNullptrT(rt) || lt.Kind == TypeVoid || rt.Kind == TypeVoid {
		return false
	}
	n, other, otherType := l, r, rt
	if !isNullptrT(lt) {
		n, other, otherType = r, l, lt
	}
	ok := false
	switch op {
	case "==", "!=":
		ok = isPtrType(otherType.Kind) || st.isNullPointerConst(other)
	case "?:":
		ok = isPtrType(otherType.Kind)
	case "<", "<=", ">", ">=":
		// GCC takes the constant nullptr there as it takes a 0.
		if _, constant := st.evalConst(n); constant && isPtrType(otherType.Kind) && !isNullptrT(otherType) {
			st.report(errs, ifPedantic, "ordered comparison of pointer with integer zero")
			return true
		}
	}
	if !ok {
		*errs = append(*errs, fmt.Sprintf("invalid operands of %s: %s and %s", op, typeInMessage(lt), typeInMessage(rt)))
	}
	return true
}

// checkNullptrOperand checks the operand n of an operator that takes one, but
// not a nullptr_t.
func checkNullptrOperand(n *Node, what string, errs *[]string) bool {
	if !isNullptrT(decay(typeOf(n))) {
		return false
	}
	*errs = append(*errs, what+" of a nullptr_t")
	return true
}

// checkNullptrArgs reports a nullptr_t among the arguments of an atomic builtin
// that takes it for no pointer, for an object of the type obj (nil if the
// builtin has none), and an object of that type. GCC 13 has more words for
// some of them. "weak" of a compare and exchange and the operands of the queries
// whether an access is lock-free may be anything.
func (b *atomicBuiltin) checkNullptrArgs(n *Node, obj *CType) string {
	if obj != nil && isNullptrT(obj) {
		return "argument 1 points to a nullptr_t"
	}
	if b.form == atomLockFree {
		return ""
	}
	for i, arg := range n.Children {
		if !isNullptrT(decay(typeOf(arg))) {
			continue
		}
		number := b.args[i] == 'o' && !(b.form == atomCAS && i == 3)
		value := b.args[i] == 'v' && (obj == nil || !isPtrType(obj.Kind))
		if number || value {
			return fmt.Sprintf("incompatible type for argument %d: a nullptr_t", i+1)
		}
	}
	return ""
}
