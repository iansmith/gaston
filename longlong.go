package main

import (
	"fmt"
	"strings"
)

// longlong.go: long long is a type of its own, though it is represented as
// long (CType.Alt). Expressions keep the difference (see arithType.alt), which
// _Generic, typeof and the compatibility of pointer types can tell.

// intSuffix consumes the suffix of an integer constant (C11 6.4.4.1p1): "u",
// "l" or "ll" in either case, or "u" with one of the others in either order.
func (l *lexer) intSuffix() (unsigned, long, longLong bool) {
	start := l.pos
	for l.pos < len(l.src) && strings.IndexByte("uUlL", l.src[l.pos]) >= 0 {
		l.pos++
	}
	suffix := l.src[start:l.pos]
	switch strings.ToLower(suffix) {
	case "":
	case "u":
		unsigned = true
	case "l":
		long = true
	case "ul", "lu":
		unsigned, long = true, true
	case "ll", "ull", "llu":
		if !strings.Contains(suffix, "ll") && !strings.Contains(suffix, "LL") {
			l.Error(fmt.Sprintf("invalid suffix \"%s\" on integer constant", suffix))
		}
		unsigned, long, longLong = len(suffix) == 3, true, true
	default:
		l.Error(fmt.Sprintf("invalid suffix \"%s\" on integer constant", suffix))
	}
	return
}

// numNode is the integer constant v of type kind, or of the long long type
// that kind represents.
func numNode(v int, kind TypeKind, longLong bool) *Node {
	if kind == TypeInt128 {
		return wideConstant(v) // a decimal constant beyond long, see bigconst.go
	}
	n := &Node{Kind: KindNum, Val: v, Type: kind}
	if longLong {
		n.CT = &CType{Kind: kind, Alt: true}
	}
	return n
}
