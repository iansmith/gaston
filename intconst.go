package main

import "strings"

// intconst.go: constants that are no integer constant expressions (C11
// 6.6p6). GCC computes more than ISO C lets a constant be made of, with
// floating-point operands, casts of pointers, calls of library functions,
// shifts by too much and what is made of a result that overflows, and takes the
// value where an integer constant expression is due; -pedantic tells of it,
// with a text for each such place (looseConst). _Alignas and, but for
// floating-point operands, the bound of an array want the real thing.
// lexer.lax has the reason for the expression that foldInt was called for last.

func init() {
	warningClasses = append([]struct{ text, class string }{
		{"not an integer constant expression", "pedantic"},
	}, warningClasses...)
}

const (
	variableSize = "variably modified '"
	looseIndex   = "array index in initializer is not an integer constant expression"
)

// strictIntConst reports whether the constant n, which has been checked, has
// the form of an integer constant expression. Its value is known; what was
// computed for it is not asked here.
func strictIntConst(n *Node) bool {
	if !isIntegerType(n.Type) {
		return false
	}
	switch n.Kind {
	case KindCast:
		from := n.Children[0]
		return from.Kind == KindFNum || strictIntConst(from)
	case KindCall:
		return strings.HasPrefix(n.Name, builtinPrefix)
	case KindUnary, KindBinOp, KindLogAnd, KindLogOr, KindTernary:
		for _, c := range n.Children {
			if c.Kind != KindCondValue && !strictIntConst(c) {
				return false
			}
		}
	case KindVar, KindFieldAccess, KindIndexExpr, KindIndirectCall, KindFuncPtrCall:
		// A constexpr object, or an operand that is not evaluated.
		return n.Kind != KindIndirectCall && n.Kind != KindFuncPtrCall
	}
	return true
}

// looseConst says msg of the integer constant that has just been read, if it
// is no integer constant expression. That is l.loose and not l.lax, for a range
// of designators has two constants, and an enumerator may have none.
func (l *lexer) looseConst(msg string) {
	if l.loose {
		l.pedantic(msg)
	}
	l.loose = false
}
