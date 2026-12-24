package main

import "math/bits"

// enumvalue.go: the values of enumeration constants. ISO C has them in int,
// and gives an enumeration constant that type; GCC takes any integer value. A
// constant that does not fit int has the type of its expression from its
// declaration to the "}" of the enum, and a constant without "=" has the type
// of the constant before it, or if the value is too large for that the type
// of twice the width. At the "}" all of them get the type that holds them all
// (enumSpec).

// enumValue is the value of an enumeration constant with its type inside the
// definition of its enum. val has the 64 bits of the value: whether they are
// a negative number is told by the type. The zero value is that of the first
// constant: 0, for which any type does.
type enumValue struct {
	val  int
	kind TypeKind
}

// huge reports whether v is a value that unsigned long holds and long does
// not.
func (v enumValue) huge() bool { return v.val < 0 && isUnsignedType(v.kind) }

// fits reports whether the integer type k holds the value.
func (v enumValue) fits(k TypeKind) bool {
	if v.huge() {
		return k == TypeUnsignedLong
	}
	return canonConst(int64(v.val), k) == int64(v.val) && (v.val >= 0 || !isUnsignedType(k))
}

// next returns the value of a constant without "=" that follows one with the
// value v, which enumConstant has given its type. TypeInt128 stands for the
// one value that is too large.
func (v enumValue) next() enumValue {
	n := enumValue{v.val + 1, v.kind}
	switch {
	case v.kind == TypeInt && !n.fits(TypeInt):
		n.kind = TypeLong
	case v.kind == TypeUnsignedInt && !n.fits(TypeUnsignedInt):
		n.kind = TypeUnsignedLong
	case isUnsignedType(v.kind) && n.val == 0:
		n.kind = TypeInt128
	case !isUnsignedType(v.kind) && v.val >= 0 && n.val < 0:
		n.kind = TypeUnsignedLong // to GCC an __int128 here, until the "}"
	}
	return n
}

// isTooLarge reports whether v follows ULONG_MAX.
func (v enumValue) isTooLarge() bool { return v == enumValue{0, TypeInt128} }

// enumConstant gives an enumeration constant of the value v its type, and
// reports a value that is not an int's.
func (l *lexer) enumConstant(v enumValue) enumValue {
	if v.isTooLarge() {
		l.Error("enumerator value outside the range of 'long unsigned int'")
	}
	if v.fits(TypeInt) {
		v.kind = TypeInt
	} else {
		l.gnuC(srcPos{}, wideEnumerator)
	}
	return v
}

// noteEnumBits records how many bits a bit-field of the type ct needs for each
// of the constants that define it, with a sign bit if one is negative.
func (l *lexer) noteEnumBits(ct *CType, constants []*Node) {
	if l.enumBits == nil {
		l.enumBits = make(map[string]int)
	}
	n := 0
	for _, c := range constants {
		v, sign := c.Val, 0
		if !isUnsignedType(ct.Kind) {
			sign = 1
			if v < 0 {
				v = ^v
			}
		}
		n = max(n, bits.Len64(uint64(v))+sign)
	}
	l.enumBits[ct.Enum] = n
}
