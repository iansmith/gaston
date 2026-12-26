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
	qualAtomic
)

// qualifierNames is in the order of the bits.
var qualifierNames = []string{"const", "volatile", "restrict", "_Atomic"}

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
	if ct.Atomic {
		q |= qualAtomic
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
		c.Atomic = q&qualAtomic != 0
	}
	return c.copied()
}

// unqualified returns ct without qualifiers. Those of what it points to stay.
func unqualified(ct *CType) *CType {
	if ct.quals() == 0 && (ct.Kind != TypeIntArray || ct.Pointee == nil) {
		return ct
	}
	c := *ct
	c.Const, c.Volatile, c.Restrict, c.Atomic = false, false, false, false
	if ct.Kind == TypeIntArray {
		c.Pointee = unqualified(ct.Pointee)
	}
	return c.copied()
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
			if p.Kind == TypeFloat || p.Kind == TypeFP16 || isNarrowInt(p.Kind) && promoteKind(p.Kind) != p.Kind {
				return false
			}
		}
		return true
	}
	if f.Variadic != g.Variadic || len(f.Params) != len(g.Params) {
		return false
	}
	for i := range f.Params {
		if !compatible(inFuncType(f.Params[i]), inFuncType(g.Params[i])) {
			return false
		}
	}
	return true
}

// orVoid returns the return type ct as its function type has it.
func orVoid(ct *CType) *CType {
	if ct == nil {
		return nil
	}
	return inFuncType(ct)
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
	if sev == ifPedantic && st.extension > 0 && st.extensionSilences(msg) {
		return
	}
	if sev == unlessLoose && (permissive || warnOpts.lenient(st.warningClass(msg))) || sev == ifPedantic && !pedanticErrorAt(st.pos, st.warningClass(msg)) {
		st.warn(msg)
		return
	}
	if sev == ifPedantic && warnOpts.inhibit {
		return // GCC's -w goes before its -pedantic-errors
	}
	*errs = append(*errs, msg)
}

// checkConversion checks that the value of the expression from, which has been
// checked, converts to the type to as if by assignment (C11 6.5.16.1p1). what
// names the operation in messages: "assignment", "initialization", ... Values
// of struct type and void are left to checkValues.
func (st *symTable) checkConversion(to *CType, from *Node, what string, errs *[]string) {
	st.warnConversion(to, st.intoBits, from)
	st.intoBits = 0
	to, val := unqualified(to), unqualified(decay(typeOf(from)))
	toPtr, fromPtr := isPtrType(to.Kind), isPtrType(val.Kind)
	switch {
	case val.Kind == TypeVoid || to.Kind == TypeVoid || val.Kind == TypeStruct || to.Kind == TypeStruct:
		// checkValues reports these.
	case st.nullptrConversion(to, val, from, what, errs):
	case toPtr && fromPtr:
		st.checkPointers(to, val, from, what, errs)
	case toPtr:
		if isFPType(val.Kind) {
			st.report(errs, always, "%s of a floating-point value to pointer type", what)
		} else if val.Kind == TypeBool { // also of the constant (_Bool)0
			st.report(errs, always, "%s of a _Bool to pointer type", what)
		} else if !st.isNullPointerConst(from) {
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
	if tp == nil || vp == nil || st.isNullPointerConst(from) {
		return
	}
	lost := elemQuals(vp) &^ elemQuals(tp) &^ (qualRestrict | qualAtomic)
	st.arrayQuals = vp.Kind == TypeIntArray
	defer func() { st.arrayQuals = false }()
	isVoid := func(ct *CType) bool { return ct.Kind == TypeVoid && ct.Enum == "" }
	switch {
	case isVoid(tp) || isVoid(vp):
		if tp.IsFuncType || vp.IsFuncType {
			st.report(errs, ifPedantic, "%s between function pointer and 'void *'", what)
			return
		}
	case stripArrays(tp).Atomic != stripArrays(vp).Atomic:
		// An atomic type is another type, not a qualified version of one.
		st.report(errs, unlessLoose, "%s of incompatible pointer types: one target is _Atomic", what)
		return
	case compatible(unqualified(tp), unqualified(vp)), tp.IsFuncType && vp.IsFuncType && st.agree(tp.Fn, vp.Fn):
		st.checkArrayQuals(tp, vp, errs)
	case sameButSign(tp, vp):
		if tp.Enum != "" || vp.Enum != "" {
			st.report(errs, enumOtherSign, "%s of incompatible pointer types", what)
			return
		}
		st.report(errs, ifPedantic, "%s of pointers that differ in signedness", what)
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

// enumOtherSign is the severity of a conversion between a pointer to an
// enumerated type and a pointer to the integer type of its size that has
// the other signedness, "enum e *" from "int *" where enum e is compatible
// with unsigned int. To GCC the two differ as any two types do, not in
// signedness (-Wincompatible-pointer-types, not -Wpointer-sign): an error
// since GCC 14, as here, and in GCC 13 a warning, which is ifPedantic.
const enumOtherSign = unlessLoose

// sameButSign reports whether a and b are the signed and the unsigned version
// of an integer type; for char, any two of the three. An enumerated type
// counts as the integer type of its size that is not compatible with it.
func sameButSign(a, b *CType) bool {
	isInt := func(ct *CType) bool {
		_, scalar := scalarSize(ct.Kind)
		return scalar && !isFPType(ct.Kind) && !isPtrType(ct.Kind) && ct.Kind != TypeBool && ct.Kind != TypeVoid
	}
	return isInt(a) && isInt(b) && a.Alt == b.Alt && intBits(a.Kind) == intBits(b.Kind) &&
		(a.Enum == "" || b.Enum == "")
}

// checkPointerOperands checks the operands l and r of a comparison, of a
// subtraction or, with op "?:", the second and third operands of a conditional
// expression, where at least one of them is a pointer (C11 6.5.6p3, 6.5.8p2,
// 6.5.9p2, 6.5.15p3).
func (st *symTable) checkPointerOperands(op string, l, r *Node, errs *[]string) {
	lt, rt := unqualified(decay(typeOf(l))), unqualified(decay(typeOf(r)))
	lp, rp := isPtrType(lt.Kind), isPtrType(rt.Kind)
	equality := op == "==" || op == "!=" || op == "?:"
	if !lp || !rp {
		val, other := r, rt
		if rp {
			val, other = l, lt
		}
		switch {
		case op == "?:" && isFPType(other.Kind):
			st.report(errs, always, "type mismatch in conditional expression")
		case !isIntegerType(other.Kind) || equality && st.isNullPointerConst(val):
			// checkOperands and checkValues report what is not an integer.
		case op == "?:":
			st.report(errs, unlessLoose, "pointer/integer type mismatch in conditional expression")
		case op != "-" && st.isNullPointerConst(val):
			st.report(errs, ifPedantic, "ordered comparison of pointer with integer zero")
		case op != "-":
			st.report(errs, ifPedantic, "comparison between pointer and integer")
		}
		return
	}
	lv, rv := pointeeOf(lt), pointeeOf(rt)
	if lv == nil || rv == nil || equality && (st.isNullPointerConst(l) || st.isNullPointerConst(r)) {
		return
	}
	isVoid := func(ct *CType) bool { return ct.Kind == TypeVoid && ct.Enum == "" && !ct.IsFuncType }
	switch {
	case compatible(unqualified(lv), unqualified(rv)):
		st.checkArrayQuals(lv, rv, errs)
	case op == "-":
		st.report(errs, always, "invalid operands of -: pointers to incompatible types")
	case equality && (isVoid(lv) || isVoid(rv)):
		if lv.IsFuncType || rv.IsFuncType {
			st.report(errs, ifPedantic, "operands of %s are 'void *' and a pointer to another type", op)
		} else if op == "?:" {
			st.checkArrayAndVoid(lv, rv, errs)
		}
	case op == "?:":
		st.report(errs, unlessLoose, "pointer type mismatch in conditional expression")
	default:
		// The addresses are compared whatever they point to. GCC 13 and 14
		// warn, with no option of that name before GCC 14.
		st.report(errs, ifPedantic, "comparison of distinct pointer types lacks a cast")
	}
}
