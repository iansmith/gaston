package main

import "fmt"

// valueChecker rejects struct and void values where a scalar is needed, and the
// reverse. It walks the tree after semcheck has given every expression a type.
type valueChecker struct {
	fn   *Node // the function being checked
	st   *symTable
	errs *[]string
}

func checkValues(prog *Node, st *symTable, errs *[]string) {
	c := &valueChecker{st: st, errs: errs}
	for _, d := range prog.Children {
		if d.Kind == KindFunDecl && !d.IsExtern {
			c.fn = d
			c.walk(d.Children[len(d.Children)-1])
		}
	}
}

// checkUnevaluated does for an operand that is not evaluated what checkValues
// does for the program. semcheck drops such an operand once it has its type
// (sizeof, _Alignof, typeof, _Generic), so that checkValues never sees it.
func (st *symTable) checkUnevaluated(n *Node, errs *[]string) {
	(&valueChecker{fn: st.currentFunc, st: st, errs: errs}).walk(n)
	st.warnNodiscard(n)
}

func valueClass(t TypeKind) string {
	switch t {
	case TypeStruct:
		return "a struct or union"
	case TypeVoid:
		return "void"
	}
	return "a scalar"
}

func (c *valueChecker) errorf(format string, args ...any) {
	where := ""
	if c.fn != nil {
		where = fmt.Sprintf("in function '%s': ", c.fn.Name)
	}
	*c.errs = append(*c.errs, where+fmt.Sprintf(format, args...))
}

// scalar requires the value of n to be a number or an address.
func (c *valueChecker) scalar(n *Node, what string) {
	if n != nil && (n.Type == TypeStruct && !isComplex(n) || n.Type == TypeVoid) {
		c.errorf("%s is %s, not a scalar", what, valueClass(n.Type))
	}
}

// converts requires that the value of n can be assigned to the type (t, tag).
func (c *valueChecker) converts(n *Node, t TypeKind, tag, what string) {
	switch {
	case n.Type == TypeVoid || (t == TypeStruct) != (n.Type == TypeStruct):
		c.errorf("%s: %s cannot be converted to %s", what, valueClass(n.Type), valueClass(t))
	case t == TypeStruct && n.StructTag != tag:
		c.errorf("%s: value of a different struct type", what)
	}
}

func (c *valueChecker) args(callee *FuncType, args []*Node) {
	for i, a := range args {
		what := fmt.Sprintf("argument %d", i+1)
		if callee != nil && i < len(callee.Params) && callee.Params[i].Kind != TypeVoid {
			c.converts(a, callee.Params[i].Kind, callee.Params[i].Tag, what)
		} else if a.Type == TypeVoid {
			c.errorf("%s is void", what)
		}
	}
}

func (c *valueChecker) walk(n *Node) {
	if n == nil {
		return
	}
	defer c.st.leave(c.st.enter(n.Pos, c.errs), c.errs)
	switch n.Kind {
	case KindStructDef, KindFunDecl, KindEnumDef, KindExternNote:
		return
	case KindVarDecl:
		if n.Type != TypeStruct && n.Type != TypeIntArray && !n.IsConst && len(n.Children) > 0 {
			if v := n.Children[0]; v.Kind != KindInitList {
				c.converts(v, n.Type, n.StructTag, fmt.Sprintf("initializer of '%s'", n.Name))
			}
		}
	case KindAssign:
		c.converts(n.Children[1], n.Children[0].Type, n.Children[0].StructTag, "assignment")
	case KindCompoundAssign, KindBinOp, KindLogAnd, KindLogOr, KindUnary, KindPostInc, KindPostDec, KindPreInc, KindPreDec, KindDeref:
		for _, operand := range n.Children {
			if vectorNode(operand) != nil && n.Kind != KindLogAnd && n.Kind != KindLogOr && n.Kind != KindDeref {
				continue // vectorBinOp and vectorUnary have checked it
			}
			c.scalar(operand, "operand of "+operatorName(n))
		}
	case KindIndexExpr:
		c.scalar(n.Children[1], "array subscript")
	case KindCast:
		if n.Type != TypeVoid && n.Type != TypeStruct && vectorNode(n.Children[0]) == nil {
			c.scalar(n.Children[0], "operand of a cast")
		}
	case KindTernary:
		c.scalar(n.Children[0], "condition")
		a, b := n.Children[1].Type, n.Children[2].Type
		if (a == TypeStruct) != (b == TypeStruct) && a != TypeVoid && b != TypeVoid {
			c.errorf("operands of ?: are %s and %s", valueClass(a), valueClass(b))
		}
	case KindSelection, KindIteration, KindSwitch:
		c.scalar(n.Children[0], "controlling expression")
	case KindDoWhile, KindFor:
		c.scalar(n.Children[1], "controlling expression")
	case KindCall, KindFuncPtrCall:
		c.args(n.Callee, n.Children)
	case KindIndirectCall:
		c.args(n.Callee, n.Children[1:])
	case KindReturn:
		if c.fn != nil && c.fn.Type != TypeVoid && len(n.Children) > 0 {
			c.converts(n.Children[0], c.fn.Type, c.fn.StructTag, "return value")
		}
	}
	for _, child := range n.Children {
		c.walk(child)
	}
}

func operatorName(n *Node) string {
	switch n.Kind {
	case KindLogAnd:
		return "&&"
	case KindLogOr:
		return "||"
	case KindPostInc, KindPreInc:
		return "++"
	case KindPostDec, KindPreDec:
		return "--"
	case KindDeref:
		return "unary *"
	case KindCompoundAssign:
		return n.Op + "="
	}
	return n.Op
}
