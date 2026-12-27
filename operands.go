package main

import "fmt"

// operands.go: the constraints on the operands of operators that code
// generation relies on: lvalues where an object is stored to or its address
// taken, and arithmetic, integer or pointer operands (C11 6.5.2-6.5.16).

// isLvalue reports whether the type-checked expression n designates an object.
func (st *symTable) isLvalue(n *Node) bool {
	if isFuncName(n, st) || n.Kind == KindDeref && n.Children[0].Type == TypeFuncPtr {
		return false // a function
	}
	return isLvalueForm(n)
}

// checkStore checks that n, the left operand of an assignment or the operand of
// ++ or --, can be stored to. what describes the operation.
func (st *symTable) checkStore(n *Node, what string, errs *[]string) {
	operand := what + " operand"
	if what == "assignment" {
		operand = "left operand of assignment"
	}
	switch {
	case n.Type == TypeIntArray && isLvalueForm(n) || n.Kind == KindStrLit:
		*errs = append(*errs, what+" of an expression with array type")
	case !st.isLvalue(n):
		*errs = append(*errs, "lvalue required as "+operand)
	case n.Type == TypeVoid:
		*errs = append(*errs, operand+": invalid use of void expression") // "*p = x" with a void *p
	case n.Type == TypeStruct && st.sized(typeOf(n)) != nil:
		*errs = append(*errs, fmt.Sprintf("%s: %v", operand, st.sized(typeOf(n))))
	default:
		st.checkWritable(n, what, errs)
	}
}

// checkAddressable checks the operand n of unary &, which is not a function.
func (st *symTable) checkAddressable(n *Node, errs *[]string) {
	switch {
	case n.Kind == KindStrLit:
	case !st.isLvalue(n):
		*errs = append(*errs, "lvalue required as unary & operand")
	case n.Kind == KindFieldAccess && n.BitWidth > 0:
		*errs = append(*errs, fmt.Sprintf("cannot take the address of bit-field '%s'", n.Name))
	case st.registerVar(n) != "" && !st.nestedRegister(n):
		*errs = append(*errs, fmt.Sprintf("address of register variable '%s' requested", st.registerVar(n)))
	}
}

func isIntegerType(t TypeKind) bool {
	return !isFPType(t) && !isAddressType(t) && t != TypeStruct && t != TypeVoid
}

// checkOperands checks the operands l and r of the binary operator op. Struct
// and void operands are left to checkValues.
func checkOperands(op string, l, r *Node, errs *[]string) {
	lt, rt := decay(typeOf(l)).Kind, decay(typeOf(r)).Kind
	for _, t := range []TypeKind{lt, rt} {
		if t == TypeStruct || t == TypeVoid {
			return
		}
	}
	lp, rp := isPtrType(lt), isPtrType(rt)
	ok := true
	switch op {
	case "%", "<<", ">>", "&", "|", "^":
		ok = isIntegerType(lt) && isIntegerType(rt)
	case "*", "/":
		ok = !lp && !rp
	case "+":
		ok = !(lp && rp) && !(lp && isFPType(rt)) && !(rp && isFPType(lt))
	case "-":
		ok = !rp && !(lp && isFPType(rt)) || lp && rp
	case "<", "<=", ">", ">=", "==", "!=":
		ok = !(lp && isFPType(rt)) && !(rp && isFPType(lt))
	}
	if !ok {
		*errs = append(*errs, fmt.Sprintf("invalid operands of %s: %s and %s", op, typeClass(lt), typeClass(rt)))
	}
}

// checkUnary checks the operand n of the unary operator op.
func checkUnary(op string, n *Node, errs *[]string) {
	t := decay(typeOf(n)).Kind
	if op != "!" && isNullptrT(typeOf(n)) {
		checkNullptrOperand(n, "unary "+op, errs)
	} else if op != "!" && isPtrType(t) || op == "~" && isFPType(t) {
		*errs = append(*errs, fmt.Sprintf("invalid operand of unary %s: %s", op, typeClass(t)))
	}
}

// checkInteger checks that the value of n, described by what, is an integer.
// Struct and void values are left to checkValues.
func checkInteger(n *Node, what string, errs *[]string) {
	if isComplex(n) {
		*errs = append(*errs, what+" is a complex value, not an integer")
		return
	}
	if t := decay(typeOf(n)).Kind; isPtrType(t) || isFPType(t) {
		*errs = append(*errs, fmt.Sprintf("%s is %s, not an integer", what, typeClass(t)))
	}
}

// arraySizeOp is the Op of the conversion of the bound of a variable length
// array to size_t.
const arraySizeOp = "array size"

// checkNotBitField checks the operand n of sizeof or _Alignof (C11 6.5.3.4p1).
func checkNotBitField(n *Node, op string, errs *[]string) {
	if n.Kind == KindFieldAccess && n.BitWidth > 0 {
		*errs = append(*errs, fmt.Sprintf("'%s' applied to bit-field '%s'", op, n.Name))
	}
}

// namedObject returns the operand that n is as gcc reads it: "*&x" is x.
func namedObject(n *Node) *Node {
	for n.Kind == KindDeref && n.Children[0].Kind == KindAddrOf {
		n = n.Children[0].Children[0]
	}
	return n
}

// objectAlign returns GNU C's __alignof__ of the expression n, whose type has
// the alignment natural. For a variable or a member it is the alignment of
// that object, as its declaration has it (_Alignas, the aligned and packed
// attributes); for any other expression, that of its type.
func (st *symTable) objectAlign(n *Node, natural int) int {
	switch n.Kind {
	case KindVar:
		if e := st.lookup(n.Name); e != nil && e.declaredAlign() > 0 {
			return e.declaredAlign()
		}
	case KindDeref:
		if p := n.Children[0]; p.Kind == KindAddrOf {
			return st.objectAlign(p.Children[0], natural) // *&x is x
		}
	case KindFieldAccess:
		base := typeOf(n.Children[0])
		if n.Op == "->" {
			base = decay(base).Pointee
		}
		if base == nil || base.Kind != TypeStruct {
			break
		}
		if sd := st.structDefs[base.Tag]; sd != nil {
			if f := sd.FindFieldDeep(n.Name, st.structDefs); f != nil {
				if f.IsPacked {
					return max(f.Align, 1)
				}
				return max(f.Align, natural) // aligned only raises it
			}
		}
	}
	return natural
}

// checkMemberOperand checks that the left operand of the member operator op,
// "." or "->", whose type is ct, is a structure for "." and a pointer for "->"
// (C11 6.5.2.3p1-2). That it is or points to a structure is checked later.
func checkMemberOperand(op string, ct *CType, errs *[]string) {
	isPtr := isPtrType(decay(ct).Kind)
	switch {
	case isNullptrT(ct):
		*errs = append(*errs, "left operand of '"+op+"' is a nullptr_t")
	case op == "." && isPtr:
		*errs = append(*errs, "left operand of '.' is a pointer; '->' is meant")
	case op == "->" && !isPtr:
		*errs = append(*errs, "left operand of '->' is not a pointer")
	}
}

// typeClass describes a scalar type in a message.
func typeClass(t TypeKind) string {
	switch {
	case isFPType(t):
		return "a floating-point value"
	case isPtrType(t):
		return "a pointer"
	}
	return "an integer"
}

// checkCast checks a cast of n to the type to.
func (st *symTable) checkCast(n *Node, to *CType, errs *[]string) {
	from := decay(typeOf(n))
	if to.Kind != TypeVoid && to.Kind != TypeStruct && from.Kind != TypeStruct && st.nullptrConversion(unqualified(to), unqualified(from), n, "cast", errs) || st.checkComplexCast(n, to, errs) {
		return
	}
	switch {
	case to.Kind == TypeIntArray:
		*errs = append(*errs, "cast specifies an array type")
	case to.Kind == TypeVoid && to.Enum != "":
		*errs = append(*errs, "conversion to incomplete type")
	case to.Kind == TypeStruct && (from.Kind != TypeStruct || from.Tag != to.Tag):
		if sd := st.structDefs[to.Tag]; sd != nil && sd.IsUnion && sd.SizeVar != "" {
			*errs = append(*errs, fmt.Sprintf("a cast to %s, whose size is known only at run time, is not supported", sd.title()))
		} else if sd != nil && sd.IsUnion {
			*errs = append(*errs, "cast to union type from type not present in union")
		} else {
			*errs = append(*errs, "cast to a struct type")
		}
	case isPtrType(to.Kind) && isFPType(from.Kind), isFPType(to.Kind) && isPtrType(from.Kind):
		*errs = append(*errs, fmt.Sprintf("cast of %s to %s", typeClass(from.Kind), typeClass(to.Kind)))
	}
}

// unionCastOp is the Op of the compound literal that a cast to a union is.
const unionCastOp = "union cast"

// unionCast makes the GNU cast of a value to a union type, n, the compound
// literal that initializes the first member of the union with the type of the
// value; unlike other compound literals it is not an lvalue. It reports
// whether n is such a cast.
func (st *symTable) unionCast(n *Node, errs *[]string) bool {
	v, to := n.Children[0], typeOf(n)
	from := unqualified(decay(typeOf(v)))
	sd := st.structDefs[to.Tag]
	if to.Kind != TypeStruct || sd == nil || !sd.IsUnion || from.Kind == TypeStruct && from.Tag == to.Tag {
		return false
	}
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.Name == "" || f.IsBitField || sd.SizeVar != "" || !compatible(unqualified(fieldCType(f)), from) {
			continue
		}
		entry := &Node{Pos: n.Pos, Kind: KindInitEntry, Op: ".", Name: f.Name, Children: []*Node{v}}
		n.Kind, n.Op = KindCompoundLit, unionCastOp
		n.Children = []*Node{{Pos: n.Pos, Kind: KindInitList, Children: []*Node{entry}}}
		n.Init = planInitChecked(n, n.Children[0], false, st, errs, v)
		return true
	}
	return false
}

// stride checks the pointer operand p of pointer arithmetic (what) and
// returns the type it points to, which has a size (C11 6.5.6p2). GNU C counts
// in bytes for void and for functions, which gcc reports with -Wpointer-arith.
func (st *symTable) stride(p *Node, what string, errs *[]string) *CType {
	if checkNullptrOperand(p, what, errs) {
		return leafCType(TypeInt)
	}
	pointee := st.pointee(p, errs) // reports an incomplete type
	switch ct := decay(typeOf(p)); {
	case ct.Kind == TypeFuncPtr || pointee.IsFuncType:
		st.report(errs, ifPedantic, "pointer to a function used in %s", what)
	case ct.Pointee != nil && pointee.Kind == TypeVoid && pointee.Enum == "":
		st.report(errs, ifPedantic, "pointer of type 'void *' used in %s", what)
	}
	return pointee
}

// funcAlign is the alignment that GNU C gives a function: an instruction's.
const funcAlign = 4

// designatesFunction reports whether the checked expression n is a function
// designator. Its type is a function type, which a Node shows as a pointer.
func (st *symTable) designatesFunction(n *Node) bool {
	if n.Kind != KindDeref {
		return isFuncName(n, st)
	}
	p := n.Children[0]
	return p.Type == TypeFuncPtr || p.Type == TypePtr && p.Pointee != nil && p.Pointee.IsFuncType
}

// unsizedOperand reports whether the operand n of sizeof or _Alignof (op) is a
// function. ISO C gives no size to a function or to void (C11 6.5.3.4p1); GNU
// C gives both the size 1.
func (st *symTable) unsizedOperand(op string, n *Node, errs *[]string) bool {
	switch ct := typeOf(n); {
	case st.designatesFunction(n):
		if op == "sizeof" || !isFuncName(n, st) { // gcc: __alignof__ of a declared function is its alignment
			st.report(errs, ifPedantic, "invalid application of '%s' to a function type", op)
		}
		return true
	case ct.Kind == TypeVoid && ct.Enum == "":
		st.report(errs, ifPedantic, "invalid application of '%s' to a void type", op)
	}
	return false
}

// sizeNode is sizeof or _Alignof (kind) of the type tn.
func (l *lexer) sizeNode(tn *TypeName, kind NodeKind) *Node {
	op, size := "sizeof", 1
	if kind == KindAlignof {
		op, size = "_Alignof", funcAlign
	}
	switch {
	case tn.CT.IsFuncType:
		l.pedantic(fmt.Sprintf("invalid application of '%s' to a function type", op))
		return &Node{Kind: KindNum, Val: size, Type: TypeUnsignedLong}
	case tn.CT.Kind == TypeVoid && tn.CT.Enum == "":
		l.pedantic(fmt.Sprintf("invalid application of '%s' to a void type", op))
	}
	return l.sizedType(tn, op).node(kind)
}

// literalType checks the type name of a compound literal, which names an
// object type or an array of unknown size (C11 6.5.2.5p1).
func (l *lexer) literalType(tn *TypeName) *TypeName {
	l.strictHere(tn.unproto)
	if tn.CT.IsFuncType {
		l.Error("compound literal has function type")
	}
	if tn.storage != nil && tn.storage.constexpr {
		tn.CT = qualified(tn.CT, qualConst)
	}
	if tn.CT.Kind == TypeStruct && sizeVarOf(tn.CT, l.sym.structDefs) != "" {
		l.Error("compound literal has variable size")
	}
	for ct := tn.CT; ct.Kind == TypeIntArray && ct.Pointee != nil; ct = ct.Pointee {
		if sizeVarOf(ct, l.sym.structDefs) != "" {
			// A pointer to a variable length array has a size; see withSizes.
			l.Error("compound literal has variable size")
			break
		}
	}
	return tn
}

// literalSizes makes the compound literal lit, of the type tn, compute the
// sizes of the variable length arrays that tn points to, as withSizes does
// for a cast. A compound literal is an lvalue, and "(sizes, lit)" would be
// none: it becomes "*(sizes, &lit)".
func (l *lexer) literalSizes(tn *TypeName, lit *Node) *Node {
	l.storeLiteral(tn, lit)
	if len(tn.sizes) == 0 {
		return lit
	}
	addr := &Node{Pos: lit.Pos, Kind: KindAddrOf, Children: []*Node{lit}}
	return &Node{Pos: lit.Pos, Kind: KindDeref, Children: []*Node{l.withSizes(tn, addr)}}
}

// castType checks the type name of a cast, which names a scalar type or void
// (C11 6.5.4p2). checkCast sees a function type as a pointer to it.
func (l *lexer) castType(tn *TypeName) *TypeName {
	if tn.CT.IsFuncType {
		l.Error("cast specifies a function type")
	}
	return tn
}
