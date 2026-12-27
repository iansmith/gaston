package main

// evalwarn.go: the warnings that GCC gives for what an expression would
// compute, and the places where it gives none because nothing is computed:
// the operand of sizeof, _Alignof and typeof, the controlling expression of
// _Generic, and the operand that a constant condition excludes, which is an
// arm of ?: or the right operand of && or ||. Elsewhere an expression counts
// as evaluated, also in a statement that cannot be reached: "if (0) x / 0;".

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// unevaluatedExpr checks an operand that is not evaluated.
func (st *symTable) unevaluatedExpr(n *Node, errs *[]string) TypeKind {
	st.unevaluated++
	defer func() { st.unevaluated-- }()
	return checkExpr(n, st, errs)
}

// checkArm checks the operand n, which is evaluated only when the truth of
// cond, an operand that has been checked, is want.
func (st *symTable) checkArm(n, cond *Node, want bool, errs *[]string) TypeKind {
	if truth, known := st.constantTruth(cond); known && truth != want || !known && st.mayFold(cond) {
		return st.unevaluatedExpr(n, errs)
	}
	return checkExpr(n, st, errs)
}

// mayFold reports whether n, whose value gaston does not know, may have one
// in GCC all the same: a call with constant arguments, like strlen(""), which
// GCC folds for the functions it knows. Both arms are left alone then.
func (st *symTable) mayFold(n *Node) bool {
	if _, ok := st.evalConst(n); ok {
		return true
	}
	switch n.Kind {
	case KindCall, KindUnary, KindBinOp, KindTernary, KindLogAnd, KindLogOr, KindCast:
		for _, c := range n.Children {
			if !st.mayFold(c) {
				return false
			}
		}
		return true
	}
	return n.Kind == KindCondValue
}

// constantTruth reports whether the condition n is true, if that is known
// when compiling. GCC decides it for an integer constant expression and for a
// few more forms; an operand that it warns in and gaston does not is a warning
// less, the other way round would be one that GCC does not have. So whatever
// has a constant value here decides.
func (st *symTable) constantTruth(n *Node) (truth, known bool) {
	if _, scalar := scalarSize(decay(typeOf(n)).Kind); !scalar {
		return false, false // an error that has been reported
	}
	if n.Kind == KindUnary && n.Op == "!" {
		truth, known = st.constantTruth(n.Children[0])
		return !truth, known
	}
	v, ok := st.evalConst(n)
	switch {
	case !ok || v.weak:
		return false, false
	case v.isAddr():
		return true, true
	case v.cplx:
		return false, false
	case v.isFP:
		return !v.fval.isZero(), true
	}
	return v.ival != 0 || v.hi != 0, true
}

// zeroConstant reports whether n, an operand that has been checked, is an
// integer constant of the value zero as GCC's warnings see one: an expression
// of an integer type that folds to zero. A comma operator and a compound
// literal do not fold there, and neither does the value of a const object.
func (st *symTable) zeroConstant(n *Node) bool {
	v, ok := st.foldedInteger(n)
	return ok && v.ival == 0 && v.hi == 0
}

// foldedInteger returns the value of n, an operand that has been checked, if
// it is an integer constant as GCC's warnings see one.
func (st *symTable) foldedInteger(n *Node) (constVal, bool) {
	if !isIntegerType(decay(typeOf(n)).Kind) || isComplex(n) || !foldsInGCC(n, false) {
		return constVal{}, false
	}
	v, ok := st.evalConst(n)
	return v, ok && !v.isAddr() && !v.isFP && !v.cplx
}

// foldsInGCC reports whether n has only operators that GCC folds where it
// builds an operation; with comma, where it converts a value, which is
// later and takes "(0, 300)" for 300.
func foldsInGCC(n *Node, comma bool) bool {
	if n == nil {
		return true
	}
	switch n.Kind {
	case KindCommaExpr:
		if !comma {
			return false
		}
	case KindCompoundLit, KindStmtExpr, KindAssign, KindCompoundAssign, KindCall, KindIndirectCall:
		return false
	}
	for _, c := range n.Children {
		if !foldsInGCC(c, comma) {
			return false
		}
	}
	return true
}

// warnDivision gives GCC's warning for a division or remainder whose divisor
// is an integer constant zero, whatever the dividend is.
func (st *symTable) warnDivision(op string, divisor *Node) {
	if st.unevaluated == 0 && (op == "/" || op == "%") && st.zeroConstant(divisor) {
		st.warn("division by zero")
	}
}

// warnShift gives GCC's warnings for a shift whose count is an integer
// constant that is negative or not less than the width of the left operand
// after the integer promotions. A bit-field of more than 32 bits has its own
// width there.
func (st *symTable) warnShift(op string, left, count *Node) {
	if st.unevaluated != 0 || op != "<<" && op != ">>" || !isIntegerType(decay(typeOf(left)).Kind) || isComplex(left) {
		return
	}
	v, ok := st.foldedInteger(count)
	if !ok {
		return
	}
	which := map[string]string{"<<": "left", ">>": "right"}[op]
	t := promoted(left)
	width := t.bits
	if width == 0 {
		width = intBits(t.kind)
	}
	kind := decay(typeOf(count)).Kind
	wide := intBits(kind) > 64
	switch {
	case !isUnsignedType(kind) && (wide && v.hi < 0 || !wide && v.ival < 0):
		st.warn(which + " shift count is negative")
	case wide && v.hi != 0 || uint64(v.ival) >= uint64(width):
		st.warn(which + " shift count >= width of type")
	}
}

// pedantic reports whether -pedantic is in force for what is being checked.
func (st *symTable) pedantic() bool { return st.extension == 0 && warnOpts.enabled("pedantic") }

// warnConversion gives GCC's -Woverflow warning for a constant that is
// converted as if by assignment to the integer type to, or to a bit-field of
// that type and of bits bits, and does not arrive as it was. GCC takes some
// changes for meant: -1 for an unsigned type (a value of the signed type of
// that width), 0xff for a signed char (one of the unsigned type), any value
// for _Bool. -pedantic takes 0xff for a signed char no more, only a constant
// of the width of the type. A floating constant is cut off towards zero and must fit then.
func (st *symTable) warnConversion(to *CType, bits int, from *Node) {
	to = unqualified(to)
	fromCT := unqualified(decay(typeOf(from)))
	if st.unevaluated != 0 || !isIntegerType(to.Kind) || to.Kind == TypeBool || isComplexCT(to) || isComplex(from) || !foldsInGCC(from, true) {
		return
	}
	if st.hasOverflow(from) {
		return // GCC has said that an operation in it overflows, and says no more
	}
	width, unsigned := intBits(to.Kind), isUnsignedType(to.Kind)
	if bits > 0 {
		width = bits
	}
	one := big.NewInt(1)
	lo, hi := new(big.Int), new(big.Int).Lsh(one, uint(width)) // the range [lo, hi) of to
	if !unsigned {
		hi.Rsh(hi, 1)
		lo.Neg(hi)
	}
	within := func(x, lo, hi *big.Int) bool { return x.Cmp(lo) >= 0 && x.Cmp(hi) < 0 }
	switch {
	case isIntegerType(fromCT.Kind):
		v, ok := st.evalConst(from)
		if !ok || v.isAddr() || v.isFP || v.cplx {
			return
		}
		x := intValue(v, fromCT.Kind)
		if within(x, lo, hi) {
			return
		}
		full, half := new(big.Int).Lsh(one, uint(width)), new(big.Int).Lsh(one, uint(width-1))
		what := "overflow in conversion"
		switch {
		case unsigned && isUnsignedType(fromCT.Kind):
			what = "conversion"
		case unsigned && within(x, new(big.Int).Neg(half), half):
			return // a value of the signed type
		case unsigned:
			what = "unsigned conversion"
		case within(x, new(big.Int), full) && !(st.pedantic() && (fromCT.Enum != "" || intBits(fromCT.Kind) != width)):
			return // a value of the unsigned type; -pedantic lets only a constant of its width pass, 0x80000000 for an int
		}
		r := new(big.Int).Mod(x, full) // not negative
		if !unsigned && r.Cmp(half) >= 0 {
			r.Sub(r, full)
		}
		st.warnValue(from, fmt.Sprintf("%s from '%s' to '%s' changes value from '%s' to '%s'", what, gccArithName(fromCT, 0), gccArithName(to, bits), gccInteger(x), gccInteger(r)))
	case fromCT.Kind == TypeDouble && !fromCT.Alt || fromCT.Kind == TypeFloat:
		v, ok := st.evalConst(from)
		if !ok || !v.isFP || v.cplx || !v.fval.isFinite() || bits > 0 {
			return
		}
		x, _ := v.fval.big().Int(nil)
		if within(x, lo, hi) {
			return
		}
		r := new(big.Int).Sub(hi, one)
		if x.Sign() < 0 {
			r = lo
		}
		st.warnValue(from, fmt.Sprintf("overflow in conversion from '%s' to '%s' changes value from '%s' to '%s'", gccArithName(fromCT, 0), gccArithName(to, 0), gccReal(v.fval.float64(), fromCT.Kind), r))
	}
}

// gccArithName spells an arithmetic type as GCC's diagnostics do; a bit-field
// of bits bits has the narrowest type that holds it there, and its width.
func gccArithName(ct *CType, bits int) string {
	if bits > 0 {
		name := "long int"
		switch {
		case bits <= 8:
			name = "signed char"
		case bits <= 16:
			name = "short int"
		case bits <= 32:
			name = "int"
		}
		if isUnsignedType(ct.Kind) {
			name = map[string]string{"signed char": "unsigned char", "short int": "short unsigned int", "int": "unsigned int", "long int": "long unsigned int"}[name]
		}
		return name + ":" + strconv.Itoa(bits)
	}
	switch {
	case ct.Enum != "":
		return "enum " + writtenTag(ct.Enum)
	case ct.Alt && ct.Kind == TypeLong:
		return "long long int"
	case ct.Alt && ct.Kind == TypeUnsignedLong:
		return "long long unsigned int"
	case ct.Alt && ct.Kind == TypeDouble:
		return "long double"
	}
	return map[TypeKind]string{
		TypeBool: "_Bool", TypeChar: "char", TypeSignedChar: "signed char", TypeUnsignedChar: "unsigned char",
		TypeShort: "short int", TypeUnsignedShort: "short unsigned int", TypeInt: "int", TypeUnsignedInt: "unsigned int",
		TypeLong: "long int", TypeUnsignedLong: "long unsigned int", TypeInt128: "__int128", TypeUint128: "__int128 unsigned",
		TypeFloat: "float", TypeDouble: "double", TypeLongDouble: "long double", TypeQuad: "long double",
		TypeFP16: "__fp16", TypeFloat16: "_Float16", TypeBF16: "__bf16",
	}[ct.Kind]
}

// gccReal prints a floating constant of type t as GCC's diagnostics do: all
// the digits that tell its value from the next, without the zeros at the
// end, and the suffix of a float.
func gccReal(f float64, t TypeKind) string {
	digits, suffix := 16, ""
	if t == TypeFloat {
		digits, suffix = 8, "f"
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', digits, 64), "e")
	mant = strings.TrimRight(mant, "0")
	if strings.HasSuffix(mant, ".") {
		mant += "0"
	}
	n, _ := strconv.Atoi(exp[1:])
	return mant + "e" + exp[:1] + strconv.Itoa(n) + suffix
}

// gccInteger prints an integer constant as GCC's diagnostics do: one of more
// than 64 bits in hexadecimal.
func gccInteger(x *big.Int) string {
	if x.IsInt64() || x.IsUint64() {
		return x.String()
	}
	if x.Sign() < 0 {
		return "-0x" + new(big.Int).Neg(x).Text(16)
	}
	return "0x" + x.Text(16)
}

// warnValue gives a warning about the value n where GCC gives those of a
// conversion: at the value, and for a macro of a system header where the
// program uses the macro, so that only a use in a system header is silent.
func (st *symTable) warnValue(n *Node, msg string) {
	outer := st.pos
	if n.Pos.line > 0 {
		st.pos = n.Pos
	}
	if _, ok := systemHeaders.line(st.pos.file); ok && st.pos.call != nil {
		st.pos = st.pos.call.pos
	}
	st.warn(msg)
	st.pos = outer
}

// warnOverflow gives GCC's warning for an operation on integer constants
// whose result does not fit its signed type: n is "l op r" for + - * / %, or
// "-l". An operand in which an operation has overflowed already gets no
// second warning, and neither does what is computed from it.
func (st *symTable) warnOverflow(n *Node) {
	if st.unevaluated != 0 {
		return
	}
	var operands [2]*big.Int
	for i, c := range n.Children {
		v, ok := st.foldedInteger(c)
		if !ok {
			return
		}
		operands[i] = intValue(v, decay(typeOf(c)).Kind)
	}
	for _, c := range n.Children {
		if st.hasOverflow(c) {
			return
		}
	}
	x, y := operands[0], operands[1]
	result := new(big.Int)
	var t arithType
	switch {
	case n.Kind == KindUnary && n.Op == "-":
		t = promoted(n.Children[0])
		result.Neg(x)
	case n.Kind != KindBinOp:
		return
	case n.Op == "+":
		result.Add(x, y)
	case n.Op == "-":
		result.Sub(x, y)
	case n.Op == "*":
		result.Mul(x, y)
	case (n.Op == "/" || n.Op == "%") && y.Sign() != 0:
		result.Quo(x, y) // a remainder overflows where its quotient does
	default:
		return
	}
	if n.Kind == KindBinOp {
		t = binOpType(n.Op, n.Children[0], n.Children[1])
	}
	bits := intBits(t.kind)
	if isUnsignedType(t.kind) || t.bits != 0 || bits == 0 {
		return
	}
	half := new(big.Int).Lsh(big.NewInt(1), uint(bits-1))
	if result.Cmp(new(big.Int).Neg(half)) >= 0 && result.Cmp(half) < 0 {
		return
	}
	if st.overflowed == nil {
		st.overflowed = map[*Node]bool{}
	}
	st.overflowed[n] = true
	if n.Op == "%" {
		result.SetInt64(0)
	}
	full := new(big.Int).Lsh(half, 1)
	if result.Mod(result, full); result.Cmp(half) >= 0 {
		result.Sub(result, full)
	}
	name, wrapped := gccArithName(&CType{Kind: t.kind, Alt: t.alt}, 0), gccInteger(result)
	if n.Kind == KindUnary {
		st.warn(fmt.Sprintf("integer overflow in expression '%s' of type '%s' results in '%s'", wrapped, name, wrapped))
		return
	}
	st.warn(fmt.Sprintf("integer overflow in expression of type '%s' results in '%s'", name, wrapped))
}

// hasOverflow reports whether an operation in the constant n has overflowed.
func (st *symTable) hasOverflow(n *Node) bool {
	if n == nil || len(st.overflowed) == 0 {
		return false
	}
	if st.overflowed[n] {
		return true
	}
	for _, c := range n.Children {
		if st.hasOverflow(c) {
			return true
		}
	}
	return false
}

// carriesOverflow reports whether the value of the constant n is computed from
// the result of an operation in it that has overflowed: what GCC calls an
// overflow in a constant expression. An operator that gives a truth value ends
// that. The conversion of a floating constant to an integer type overflows
// where the type has no such value, which GCC does not call an overflow until
// a constant is needed.
func (st *symTable) carriesOverflow(n *Node) bool {
	switch {
	case st.overflowed[n]:
		return true
	case n.Kind == KindBinOp && !isComparison(n.Op):
		l, r := n.Children[0], n.Children[1]
		return !isAddressType(decay(typeOf(l)).Kind) && !isAddressType(decay(typeOf(r)).Kind) && (st.carriesOverflow(l) || st.carriesOverflow(r))
	case n.Kind == KindUnary && n.Op != "!":
		return st.carriesOverflow(n.Children[0])
	case n.Kind == KindCast && n.Type != TypeBool:
		from := n.Children[0]
		if v, ok := st.evalConst(from); ok && v.isFP && !v.cplx && isIntegerType(n.Type) {
			return !fitsInteger(v.fval, n.Type)
		}
		return st.carriesOverflow(from)
	case n.Kind == KindTernary && len(n.Children) == 3:
		if v, ok := st.evalConst(n.Children[0]); ok && !v.weak {
			if v.isTrue() {
				return st.carriesOverflow(n.Children[1])
			}
			return st.carriesOverflow(n.Children[2])
		}
	}
	return false
}

// fitsInteger reports whether the integer type t has the value of f without
// its fraction.
func fitsInteger(f quad, t TypeKind) bool {
	if !f.isFinite() {
		return false
	}
	bits := uint(intBits(t))
	lo, hi := new(big.Int), new(big.Int).Lsh(big.NewInt(1), bits)
	if !isUnsignedType(t) {
		hi.Rsh(hi, 1)
		lo.Neg(hi)
	}
	x, _ := f.big().Int(nil)
	return x.Cmp(lo) >= 0 && x.Cmp(hi) < 0
}

// reportLoose gives the pedantic warnings for the constant n: what, if it is no
// constant expression, which loose tells unless it is for an operation in n
// that overflows, and that its value is the result of such an operation.
func (st *symTable) reportLoose(n *Node, loose bool, what string, errs *[]string) {
	if !st.pedantic() {
		return
	}
	carries := st.carriesOverflow(n)
	if loose || !carries && st.shownOverflow(n) {
		st.report(errs, ifPedantic, "%s", what)
	}
	if carries {
		st.report(errs, ifPedantic, constantOverflow)
	}
}

// shownOverflow reports whether GCC, with -pedantic, says of the constant n in
// a static initializer that it is no constant expression because of an
// operation that overflows. It does when that is an operand of a comparison,
// "&&" or "||" or of a cast to _Bool, not of "!" or as the condition of "?:".
func (st *symTable) shownOverflow(n *Node) bool {
	switch {
	case n.Kind == KindBinOp && isComparison(n.Op), n.Kind == KindLogAnd, n.Kind == KindLogOr, n.Kind == KindCast && n.Type == TypeBool:
		return st.hasOverflow(n)
	case n.Kind == KindBinOp, n.Kind == KindUnary, n.Kind == KindTernary, n.Kind == KindCast && isIntegerType(n.Type):
		return slices.ContainsFunc(n.Children, st.shownOverflow)
	}
	return false
}

// warnSizeofParam gives GCC's warning for sizeof of a parameter that is
// declared as an array: the size is that of a pointer. Whether the sizeof is
// evaluated makes no difference to this one.
func (st *symTable) warnSizeofParam(operand *Node) {
	n := namedObject(operand)
	if n.Kind != KindVar {
		return
	}
	e := st.lookup(n.Name)
	if e == nil || !e.array || e.ct == nil {
		return
	}
	st.warn(fmt.Sprintf("'sizeof' on array function parameter '%s' will return size of '%s'", writtenName(n.Name), st.gccTypeText(e.ct, "")))
}

// gccTypeText spells the type ct as GCC's diagnostics do, around the
// declarator decl of what is derived from it: "int *", "char * const*",
// "int (*)[4]", "void (**)(int,  char *)". The bound of a variable length
// array, which GCC prints as an expression, is "*" here, and a type that was
// named by a typedef has its own name and not that one.
func (st *symTable) gccTypeText(ct *CType, decl string) string {
	if ct == nil { // a function that returns nothing, a pointer to void
		if decl != "" {
			decl = " " + decl
		}
		return strings.ReplaceAll(strings.Replace("void"+decl, " "+direct, "", 1), direct, "")
	}
	quals := ""
	if ct.Const {
		quals += " const"
	}
	if ct.Volatile {
		quals += " volatile"
	}
	if ct.Restrict {
		quals += " restrict"
	}
	switch {
	case ct.IsFuncType:
		params := ""
		if ct.Fn != nil && !ct.Fn.NoProto {
			for _, p := range ct.Fn.Params {
				if params != "" {
					// GCC's printer has a second space after a
					// parameter that ends in a word.
					params += ", "
					if last := params[len(params)-3]; last != '*' && last != ')' && last != ']' {
						params += " "
					}
				}
				params += st.gccTypeText(p, "")
			}
			switch {
			case params == "":
				params = "void"
			case ct.Fn.Variadic:
				params += ", ..."
			}
		}
		var ret *CType
		if ct.Fn != nil {
			ret = ct.Fn.Ret
		}
		if decl == "" {
			decl = direct
		}
		return st.gccTypeText(ret, decl+"("+params+")")
	case isPtrType(ct.Kind):
		to := pointeeOf(ct)
		if strings.HasPrefix(decl, "(") {
			decl = " " + decl
		}
		decl = "*" + quals + decl
		if to != nil && (to.Kind == TypeIntArray || to.IsFuncType) {
			decl = "(" + decl + ")"
		}
		return st.gccTypeText(to, decl)
	case ct.Kind == TypeIntArray:
		bound := ""
		switch {
		case ct.SizeVar != "":
			bound = "*"
		case ct.Len >= 0:
			bound = strconv.Itoa(ct.Len)
		}
		if decl == "" {
			decl = direct
		}
		return st.gccTypeText(ct.Pointee, decl+"["+bound+"]")
	}
	name := ""
	switch {
	case vectorCT(ct) != nil:
		name = vectorName(ct.Tag)
	case isComplexCT(ct):
		name = "_Complex " + gccArithName(complexPart(ct.Tag), 0)
	case ct.Kind == TypeVoid && ct.Enum == "":
		name = "void"
	case ct.Kind == TypeStruct:
		name = "struct " + writtenTag(ct.Tag)
		if sd := st.structDefs[ct.Tag]; sd != nil && sd.IsUnion {
			name = "union " + writtenTag(ct.Tag)
		}
	default:
		name = gccArithName(ct, 0)
	}
	if ct.Atomic {
		name = "_Atomic " + name
	}
	name = strings.TrimPrefix(quals+" ", " ") + name
	if decl != "" {
		name += " " + decl
	}
	return strings.ReplaceAll(strings.Replace(name, " "+direct, "", 1), direct, "")
}

// direct marks, while gccTypeText builds a type's text, where the
// declarator of a function or array type itself begins: GCC has no space in
// front of it, "int(void)" and "int[3]", and has one in "int (*)(void)".
const direct = "\x00"

// enumIntMismatch tells whether a and b, which are compatible, differ in
// that one has an enumerated type where the other has the integer type that
// the enumeration is compatible with: 0 if they do not, else 1 or 2 for the
// one of them that has the enumeration where they first differ.
func enumIntMismatch(a, b *CType) int {
	switch {
	case a == nil || b == nil:
		return 0
	case a.IsFuncType || b.IsFuncType:
		f, g := a.Fn, b.Fn
		if !a.IsFuncType || !b.IsFuncType || f == nil || g == nil {
			return 0
		}
		if which := enumIntMismatch(f.Ret, g.Ret); which != 0 {
			return which
		}
		if f.NoProto || g.NoProto || len(f.Params) != len(g.Params) {
			return 0
		}
		for i := range f.Params {
			if which := enumIntMismatch(f.Params[i], g.Params[i]); which != 0 {
				return which
			}
		}
		return 0
	case isPtrType(a.Kind) && isPtrType(b.Kind):
		return enumIntMismatch(pointeeOf(a), pointeeOf(b))
	case a.Kind == TypeIntArray && b.Kind == TypeIntArray:
		return enumIntMismatch(a.Pointee, b.Pointee)
	case !isIntegerType(a.Kind) || !isIntegerType(b.Kind) || (a.Enum != "") == (b.Enum != ""):
		return 0
	case a.Enum != "":
		return 1
	}
	return 2
}

// warnEnumInt gives GCC's -Wenum-int-mismatch warning for a declaration of
// name with the type now, which is compatible with the type was of the
// declaration before it. GCC compares with the composite type of the
// earlier declarations, which has the enumeration wherever one of them had
// it: st.enumTypes keeps the type that stands for it here. It has no
// warning for an old-style function definition.
func (st *symTable) warnEnumInt(name string, was, now *CType) {
	if kept := st.enumTypes[name]; kept != nil {
		was = kept
	}
	which := enumIntMismatch(was, now)
	if which == 0 || st.oldDef {
		return
	}
	if st.enumTypes == nil {
		st.enumTypes = make(map[string]*CType)
	}
	st.enumTypes[name] = was
	if which == 2 {
		st.enumTypes[name] = now
	}
	st.warn(fmt.Sprintf("conflicting types for '%s' due to enum/integer mismatch; have '%s'", writtenName(name), st.gccTypeText(now, "")))
}
