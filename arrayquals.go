package main

// arrayquals.go: pointers to arrays whose elements have different qualifiers,
// "const int (*)[3]" and "int (*)[3]". Before C2X the qualifiers are those of
// the elements only, so that the two point to different types, which GCC lets
// pass; from C2X on they are the array's as well.

func init() {
	warningClasses = append([]struct{ text, class string }{
		{"pointers to arrays with different qualifiers", "pedantic"},
		{"pointer to array loses qualifier", "discarded-array-qualifiers"},
	}, warningClasses...)
}

// checkArrayQuals reports the use together of pointers to a and b, compatible
// types but for qualifiers, if they are arrays with different ones.
func (st *symTable) checkArrayQuals(a, b *CType, errs *[]string) {
	if cStd.version < c2x && a.Kind == TypeIntArray && b.Kind == TypeIntArray && elemQuals(a) != elemQuals(b) {
		st.report(errs, ifPedantic, "invalid use of pointers to arrays with different qualifiers in ISO C before C2X")
	}
}

// checkArrayAndVoid reports the qualifiers that a conditional expression of
// pointers to a and b, one of them void, loses before C2X: those of an array.
func (st *symTable) checkArrayAndVoid(a, b *CType, errs *[]string) {
	if a.Kind != TypeIntArray {
		a, b = b, a
	}
	if cStd.version < c2x && a.Kind == TypeIntArray && elemQuals(a)&^b.quals() != 0 {
		st.report(errs, ifPedantic, "pointer to array loses qualifier in conditional expression")
	}
}

// targetQuals returns the qualifiers that the target of one operand of ?: gives
// to that of the result, to.
func targetQuals(from, to *CType) qualifiers {
	if to.Kind == TypeIntArray || cStd.version >= c2x {
		return elemQuals(from)
	}
	return from.quals()
}
