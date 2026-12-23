// compat.go — which types are the same, and which values convert to which type
// without a cast.
package main

import "fmt"

// qualifiers are the type qualifiers of a type, as bits.
type qualifiers int

const (
	qualConst qualifiers = 1 << iota
	qualVolatile
	qualRestrict
)

// qualifierNames is in the order of the bits.
var qualifierNames = []string{"const", "volatile", "restrict"}

func (ct *CType) quals() (q qualifiers) {
	if ct.Const {
		q |= qualConst
	}
	if ct.Volatile {
		q |= qualVolatile
	}
	if ct.Restrict {
		q |= qualRestrict
	}
	return q
}

// qualified returns ct with the qualifiers q added. Those of an array belong to
// its elements; a function type has none.
func qualified(ct *CType, q qualifiers) *CType {
	if ct.quals()|q == ct.quals() || ct.IsFuncType {
		return ct
	}
	c := *ct
	if ct.Kind == TypeIntArray {
		c.Pointee = qualified(ct.Pointee, q)
	} else {
		q |= ct.quals()
		c.Const, c.Volatile, c.Restrict = q&qualConst != 0, q&qualVolatile != 0, q&qualRestrict != 0
	}
	return &c
}

// unqualified returns ct without qualifiers. Those of what it points to stay.
func unqualified(ct *CType) *CType {
	if ct.quals() == 0 && (ct.Kind != TypeIntArray || ct.Pointee == nil) {
		return ct
	}
	c := *ct
	c.Const, c.Volatile, c.Restrict = false, false, false
	if ct.Kind == TypeIntArray {
		c.Pointee = unqualified(ct.Pointee)
	}
	return &c
}

// elemQuals returns the qualifiers of ct, for an array those of its elements.
func elemQuals(ct *CType) qualifiers { return stripArrays(ct).quals() }

// compatible reports whether a and b are compatible types (C11 6.2.7). A type
// that is not known, nil or an unresolved typeof, is compatible with any.
func compatible(a, b *CType) bool {
	if a == nil || b == nil || a == b || a.Kind == TypeTypeof || b.Kind == TypeTypeof {
		return true
	}
	if a.quals() != b.quals() || a.Alt != b.Alt || a.IsFuncType != b.IsFuncType {
		return false
	}
	if a.IsFuncType {
		return compatibleFuncs(a.Fn, b.Fn)
	}
	if a.Enum != "" && b.Enum != "" && a.Enum != b.Enum {
		return false // each is only compatible with its integer type
	}
	if isPtrType(a.Kind) && isPtrType(b.Kind) {
		return compatible(pointeeOf(a), pointeeOf(b))
	}
	if a.Kind != b.Kind || a.Tag != b.Tag {
		return false
	}
	if a.Kind == TypeIntArray {
		return (a.Len < 0 || b.Len < 0 || a.Len == b.Len) && compatible(a.Pointee, b.Pointee)
	}
	return true
}

// pointeeOf returns what a pointer type points to, nil if that is unknown.
func pointeeOf(ct *CType) *CType {
	if ct.Kind == TypeCharPtr {
		return charPtee
	}
	return ct.Pointee
}

// compatibleFuncs compares two signatures (C11 6.7.6.3p15).
func compatibleFuncs(f, g *FuncType) bool {
	if f == nil || g == nil {
		return true
	}
	if !compatible(orVoid(f.Ret), orVoid(g.Ret)) {
		return false
	}
	if f.NoProto && g.NoProto {
		return true
	}
	if g.NoProto {
		f, g = g, f
	}
	if f.NoProto {
		// Arguments get the default promotions, so g must take them so.
		if g.Variadic {
			return false
		}
		for _, p := range g.Params {
			if p.Kind == TypeFloat || isNarrowInt(p.Kind) && promoteKind(p.Kind) != p.Kind {
				return false
			}
		}
		return true
	}
	if f.Variadic != g.Variadic || len(f.Params) != len(g.Params) {
		return false
	}
	for i := range f.Params {
		if !compatible(unqualified(f.Params[i]), unqualified(g.Params[i])) {
			return false
		}
	}
	return true
}

// orVoid returns the unqualified return type ct.
func orVoid(ct *CType) *CType {
	if ct == nil {
		return nil
	}
	return unqualified(ct)
}

// severity says with which options a diagnostic is an error, after GCC.
type severity int

const (
	always      severity = iota // no option changes it
	unlessLoose                 // a warning with -fpermissive
	ifPedantic                  // a warning without -pedantic-errors
)

// report adds an error to errs, or a warning, as sev says.
func (st *symTable) report(errs *[]string, sev severity, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if sev == unlessLoose && permissive || sev == ifPedantic && !pedanticErrors {
		st.warn(msg)
		return
	}
	*errs = append(*errs, msg)
}

// checkConversion checks that the value of the expression from, which has been
// checked, converts to the type to as if by assignment (C11 6.5.16.1p1). what
// names the operation in messages: "assignment", "initialization", ... Values
// of struct type and void are left to checkValues.
func (st *symTable) checkConversion(to *CType, from *Node, what string, errs *[]string) {
	to, val := unqualified(to), unqualified(decay(typeOf(from)))
	toPtr, fromPtr := isPtrType(to.Kind), isPtrType(val.Kind)
	switch {
	case val.Kind == TypeVoid || to.Kind == TypeVoid || val.Kind == TypeStruct || to.Kind == TypeStruct:
		// checkValues reports these.
	case toPtr && fromPtr:
		st.checkPointers(to, val, from, what, errs)
	case toPtr:
		if isFPType(val.Kind) {
			st.report(errs, always, "%s of a floating-point value to pointer type", what)
		} else if !isNullPointerConst(from) {
			st.report(errs, unlessLoose, "%s of non-pointer to pointer type", what)
		}
	case fromPtr && to.Kind != TypeBool:
		if isFPType(to.Kind) {
			st.report(errs, always, "%s of a pointer to floating-point type", what)
		} else if to.Kind != TypeVoid {
			st.report(errs, unlessLoose, "%s of pointer to non-pointer type", what)
		}
	}
}

func (st *symTable) checkPointers(to, val *CType, from *Node, what string, errs *[]string) {
	tp, vp := pointeeOf(to), pointeeOf(val)
	if tp == nil || vp == nil || isNullPointerConst(from) {
		return
	}
	lost := elemQuals(vp) &^ elemQuals(tp) &^ qualRestrict
	isVoid := func(ct *CType) bool { return ct.Kind == TypeVoid && ct.Enum == "" }
	switch {
	case isVoid(tp) || isVoid(vp):
		if tp.IsFuncType || vp.IsFuncType {
			st.report(errs, ifPedantic, "%s between function pointer and 'void *'", what)
			return
		}
	case compatible(unqualified(tp), unqualified(vp)):
		if tp.Kind == TypeIntArray && elemQuals(tp) != elemQuals(vp) && lost == 0 {
			st.report(errs, ifPedantic, "%s of a pointer to an array with other qualifiers", what)
		}
	case sameButSign(tp, vp):
		sev := ifPedantic
		if what == "assignment" {
			sev = unlessLoose // rejected since before the other operations were checked
		}
		st.report(errs, sev, "%s of pointers that differ in signedness", what)
	case (tp.Kind == TypeIntArray) != (vp.Kind == TypeIntArray) && compatible(unqualified(stripArrays(tp)), unqualified(stripArrays(vp))):
		// "int a[3], *p = &a;" has the right address.
		st.report(errs, ifPedantic, "%s of incompatible pointer types: array and element", what)
	default:
		st.report(errs, unlessLoose, "%s of incompatible pointer types", what)
		return
	}
	for i, name := range qualifierNames {
		if lost&(1<<i) != 0 {
			st.report(errs, ifPedantic, "%s discards '%s' qualifier from pointer target type", what, name)
			break
		}
	}
}

// sameButSign reports whether a and b are the signed and the unsigned version
// of an integer type; for char, any two of the three.
func sameButSign(a, b *CType) bool {
	isInt := func(ct *CType) bool {
		_, scalar := scalarSize(ct.Kind)
		return scalar && !isFPType(ct.Kind) && !isPtrType(ct.Kind) && ct.Kind != TypeBool && ct.Kind != TypeVoid
	}
	return isInt(a) && isInt(b) && a.Alt == b.Alt && intBits(a.Kind) == intBits(b.Kind) &&
		(a.Enum == "" || b.Enum == "")
}
