package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// neon.go: the intrinsics of Arm's headers. They are functions known to the
// compiler: after one of the headers a call of a name that the program has not
// declared is looked up in the table of neontable.go. semcheck gives the call
// the type of the function, checks its constant arguments and that the
// function around it may use the instructions; irgen makes an IRSimd of it.

// neonOp is the Op of a checked call of an intrinsic.
const neonOp = "neon"

// ── the table ─────────────────────────────────────────────────────────────────

// neonRow is a line of the table.
type neonRow struct {
	text    string // the instructions
	feature string
}

// neonFunc is an intrinsic.
type neonFunc struct {
	row    *neonRow
	name   string
	elem   neonShape // T of the form
	result neonShape
	params []neonShape
	typ    *FuncType
}

// neonShape is a type in a signature: count vectors of n elements, a scalar if
// n is 0, a pointer to one, or a constant argument.
type neonShape struct {
	class     byte // s u p f, b for bf16, 0 for void
	bits      int
	n, count  int
	ptr       string // "p" or "cp"
	constant  bool
	lane      bool // the constant numbers an element
	low, high int
}

func (s neonShape) short() string {
	if s.class == 'b' {
		return "bf16"
	}
	return string(s.class) + strconv.Itoa(s.bits)
}

// isInt reports whether s is an integer, which travels in a general register.
func (s neonShape) isInt() bool {
	return s.ptr == "" && s.n == 0 && (s.class == 's' || s.class == 'u' || s.class == 'p')
}

func (s neonShape) isGeneral() bool { return s.ptr != "" || s.isInt() }

// ctype returns the C type.
func (s neonShape) ctype() *CType {
	if s.class == 0 {
		return leafCType(TypeVoid)
	}
	if s.constant {
		return leafCType(TypeInt)
	}
	for _, e := range neonElems {
		if e.short != s.short() {
			continue
		}
		ct := leafCType(e.kind)
		switch {
		case s.count > 1:
			ct = structCType(fmt.Sprintf("%sx%dx%d_t", e.vector, s.n, s.count))
		case s.n > 0:
			ct = structCType(fmt.Sprintf("%s%sx%d_t", ownVectorPrefix, e.vector, s.n))
		}
		switch s.ptr {
		case "cp":
			return ptrCType(constType(ct))
		case "p":
			return ptrCType(ct)
		}
		return ct
	}
	panic("neon: no type " + s.short())
}

// neonTypeLists are the names for lists of element types.
var neonTypeLists = map[string]string{
	"i": "s8 s16 s32 s64 u8 u16 u32 u64", "i3": "s8 s16 s32 u8 u16 u32", "i64": "s64 u64",
	"s": "s8 s16 s32 s64", "u": "u8 u16 u32 u64", "p": "p8 p16 p64",
	"hs": "s16 s32 u16 u32", "hh": "s16 u16", "is4": "s32 s64 u32 u64", "iw": "s16 s32 s64 u16 u32 u64",
	"f": "f32 f64", "F": "f16 f32 f64",
	"all":   "s8 s16 s32 s64 u8 u16 u32 u64 p8 p16 p64 f16 f32 f64",
	"allb":  "s8 s16 s32 s64 u8 u16 u32 u64 p8 p16 p64 f16 bf16 f32 f64",
	"allbs": "s8 s16 s32 s64 u8 u16 u32 u64 p8 p16 f16 bf16 f32 f64",
	"allnh": "s8 s16 s32 s64 u8 u16 u32 u64 p8 p16 p64 bf16 f32 f64",
	"all32": "s8 s16 s32 u8 u16 u32 p8 p16 f16 bf16 f32", "all64": "s64 u64 p64 f64",
}

func neonTypeList(s string) (types []string) {
	for _, t := range strings.Fields(s) {
		if list, ok := neonTypeLists[t]; ok {
			types = append(types, strings.Fields(list)...)
		} else {
			types = append(types, t)
		}
	}
	return types
}

// neonScalar parses an element type: "s8", "bf16".
func neonScalar(name string) neonShape {
	digits := strings.TrimLeft(name, "abcdefghijklmnopqrstuvwxyz")
	bits, err := strconv.Atoi(digits)
	if err != nil {
		panic("neontable: type " + name)
	}
	return neonShape{class: name[0], bits: bits, count: 1}
}

// form gives a vector or a scalar of T for a form of the table.
func (s neonShape) form(form byte) neonShape {
	switch form {
	case 'D':
		s.n = 64 / s.bits
	case 'Q', 'H':
		s.n = 128 / s.bits
	}
	return s
}

// neonSig parses the type tok of a signature, for the type t of the form.
func neonSig(tok string, t neonShape) neonShape {
	constant := func(low, high int, lane bool) neonShape {
		return neonShape{class: 's', bits: 32, count: 1, constant: true, low: low, high: high, lane: lane}
	}
	switch tok {
	case "-":
		return neonShape{}
	case "p", "cp":
		return neonShape{class: t.class, bits: t.bits, count: 1, ptr: tok}
	case "<":
		return constant(0, t.bits-1, false)
	case "<=":
		return constant(0, t.bits, false)
	case ">":
		return constant(1, t.bits, false)
	case ">n":
		return constant(1, t.bits/2, false)
	}
	if low, high, ok := strings.Cut(tok, ":"); ok {
		a, _ := strconv.Atoi(low)
		b, _ := strconv.Atoi(high)
		return constant(a, b, false)
	}
	if name, ok := strings.CutPrefix(tok, "="); ok {
		name, n, _ := strings.Cut(name, "x")
		s := neonScalar(name)
		s.n, _ = strconv.Atoi(n)
		return s
	}
	if rest, ok := strings.CutPrefix(tok, "l"); ok {
		rest, half := strings.CutSuffix(rest, "/2")
		if rest != "" {
			t = t.form(rest[0])
		}
		n := t.n
		if half {
			n /= 2
		}
		return constant(0, n-1, true)
	}
	s := t
	width := t.n * t.bits // 0 for a scalar
	switch tok[0] {
	case 'u', 's', 'f':
		s.class, tok = tok[0], tok[1:]
	case 'i':
		if tok = tok[1:]; s.class == 'p' {
			s.class = 'u'
		}
	}
	if last := tok[len(tok)-1]; last >= '2' && last <= '4' {
		s.count, tok = int(last-'0'), tok[:len(tok)-1]
	}
	switch tok[0] {
	case 'T':
	case 'W':
		s.bits *= 2
		width = min(width, 1) * 128
	case 'N':
		s.bits /= 2
		width = min(width, 1) * 64
	case 'M':
		s.bits /= 2
	case 'L':
		s.bits *= 2
	case 'Z':
		s.bits /= 4
	case 'D':
		width = 64
	case 'Q':
		width = 128
	case 'B':
		s.class, s.bits = 'b', 16
	case 'e':
		width = 0
		if tok == "eW" {
			s.bits *= 2
		}
	default:
		panic("neontable: " + tok)
	}
	switch strings.TrimPrefix(tok, "Z") {
	case "D":
		width = 64
	case "Q":
		width = 128
	}
	s.n = width / s.bits
	return s
}

// neonFuncs are the functions of the table, by name; acle of those of
// <arm_acle.h>.
type neonFuncs struct{ neon, acle map[string]*neonFunc }

var theNeonFuncs = sync.OnceValue(func() neonFuncs {
	all := neonFuncs{make(map[string]*neonFunc), make(map[string]*neonFunc)}
	addTo := func(funcs map[string]*neonFunc, name string, row *neonRow, t neonShape, sig []string) {
		if funcs[name] != nil {
			panic("neontable: two functions " + name)
		}
		f := &neonFunc{row: row, name: name, elem: t, result: neonSig(sig[0], t), typ: &FuncType{}}
		f.typ.Ret = f.result.ctype()
		for _, p := range sig[1:] {
			s := neonSig(p, t)
			f.params = append(f.params, s)
			f.typ.Params = append(f.typ.Params, s.ctype())
		}
		funcs[name] = f
	}
	read := func(table string, funcs map[string]*neonFunc) {
		for _, line := range strings.Split(strings.TrimSpace(table), "\n") {
			field := strings.Split(line, " | ")
			if len(field) < 5 {
				if line == "" {
					continue
				}
				panic("neontable: " + line)
			}
			feature := ""
			if len(field) > 5 {
				feature = field[5]
			}
			for _, name := range neonTypeList(field[2]) {
				t := neonScalar(name)
				row := &neonRow{text: field[4], feature: feature}
				if row.feature == "-" {
					row.feature = ""
				} else if name == "f16" && feature != "fp16" {
					row.feature = strings.TrimSpace(feature + " fp16")
				}
				for _, form := range []byte(field[1]) {
					addTo(funcs, neonName(field[0], form, t), row, t.form(form), strings.Fields(field[3]))
				}
			}
		}
	}
	read(neonTable, all.neon)
	read(acleTable, all.acle)
	// The same bits as another type.
	same := &neonRow{text: "=1"}
	for _, form := range "DQ" {
		types := neonTypeList("allb")
		if form == 'Q' {
			types = append(types, "p128")
		}
		for _, to := range types {
			for _, from := range types {
				if to != from {
					sig := []string{"=" + to, "=" + from}
					for i, name := range []string{to, from} {
						if name != "p128" {
							sig[i] += "x" + strconv.Itoa(neonScalar(name).form(byte(form)).n)
						}
					}
					addTo(all.neon, neonName("vreinterpret_"+to+"_"+from+"!", byte(form), neonShape{}), same, neonShape{}, sig)
				}
			}
		}
	}
	return all
})

// neonName returns the name of a function of the family for a form and T.
func neonName(family string, form byte, t neonShape) string {
	name, exact := strings.CutSuffix(family, "!")
	if !exact {
		if !strings.Contains(name, "$") && !strings.HasSuffix(name, t.short()) && !strings.Contains(name, "_f32_") && !strings.Contains(name, "_bf16_") {
			name += "_$"
		}
		with := func(class byte, num, den int) string {
			t.class, t.bits = class, t.bits*num/den
			return t.short()
		}
		s := t
		for _, r := range []struct {
			mark     string
			class    byte
			num, den int
		}{{"$f", 'f', 1, 1}, {"$u", 'u', 1, 1}, {"$s", 's', 1, 1}, {"$w", s.class, 2, 1}, {"$n", s.class, 1, 2}} {
			if strings.Contains(name, r.mark) {
				name = strings.ReplaceAll(name, r.mark, with(r.class, r.num, r.den))
				t = s
			}
		}
		name = strings.ReplaceAll(name, "$", s.short())
	}
	mark := ""
	switch form {
	case 'Q':
		mark = "q"
	case 'S':
		mark = map[int]string{8: "b", 16: "h", 32: "s", 64: "d"}[t.bits]
	}
	first, rest, ok := strings.Cut(name, "_")
	if ok {
		rest = "_" + rest
	}
	return first + mark + rest
}

// ── checking ──────────────────────────────────────────────────────────────────

// intrinsic returns the intrinsic that a call of the undeclared name means.
func (st *symTable) intrinsic(name string) *neonFunc {
	if st.vectors[neonMarker] {
		if f := theNeonFuncs().neon[name]; f != nil {
			return f
		}
	}
	if st.vectors[acleMarker] {
		return theNeonFuncs().acle[name]
	}
	return nil
}

// checkIntrinsic types a call of the intrinsic f, whose arguments have been
// checked.
func (st *symTable) checkIntrinsic(n *Node, f *neonFunc, errs *[]string) TypeKind {
	for _, ct := range append([]*CType{f.typ.Ret}, f.typ.Params...) {
		if vectorCT(ct) != nil {
			st.useVector(ct.Tag)
		}
	}
	st.checkCall(n, n.Name, f.typ, nil, errs)
	if len(n.Children) == len(f.params) {
		for i, p := range f.params {
			if p.constant {
				st.checkNeonConstant(n, f, i, errs)
			}
		}
	}
	n.Op = neonOp
	return st.setCallType(n, f.typ, errs)
}

// shiftsVariable reports whether gcc takes any number of bits, not only a
// constant in the range, for the intrinsic: those that it makes a shift
// operator of.
func (f *neonFunc) shiftsVariable() bool {
	return strings.HasPrefix(f.name, "vshl") && f.row.text == "shl 0 1 %2" || f.row.text == "?shr 0 1 %2"
}

// checkNeonConstant checks argument i, which the instruction holds.
func (st *symTable) checkNeonConstant(n *Node, f *neonFunc, i int, errs *[]string) {
	arg, p := n.Children[i], f.params[i]
	v, ok := st.evalConst(arg)
	inRange := ok && !v.isFP && !v.isAddr() && v.ival >= int64(p.low) && v.ival <= int64(p.high)
	switch {
	case ok && inRange:
		n.Children[i] = &Node{Kind: KindNum, Type: TypeInt, Val: int(v.ival), Pos: arg.Pos}
	case f.shiftsVariable():
	case !ok || v.isFP || v.isAddr():
		*errs = append(*errs, fmt.Sprintf("'%s': argument %d must be a constant immediate", n.Name, i+1))
	case p.lane:
		*errs = append(*errs, fmt.Sprintf("'%s': lane %d out of range %d - %d", n.Name, v.ival, p.low, p.high))
	default:
		*errs = append(*errs, fmt.Sprintf("'%s': constant %d out of range %d - %d", n.Name, v.ival, p.low, p.high))
	}
}

// ── code ──────────────────────────────────────────────────────────────────────

// genIntrinsic generates the call n of an intrinsic.
func (g *irGen) genIntrinsic(n *Node) IRAddr {
	f := theNeonFuncs().neon[n.Name]
	if f == nil {
		f = theNeonFuncs().acle[n.Name]
	}
	if !armFeaturesOf(g.target).allows(f) {
		g.pos = n.Pos
		panic(layoutError{err: fmt.Errorf("inlining failed in call to 'always_inline' '%s': target specific option mismatch", n.Name)})
	}
	slots := g.collectCallArgs(n.Children, f.typ)
	constants := make([]int, len(slots))
	var args []simdArg
	for i, s := range slots {
		if !f.params[i].constant {
			args = append(args, simdArg{addr: s.addr, typ: s.typ, tag: s.structTag})
			continue
		}
		if s.addr.Kind != AddrConst {
			return g.genVariableShift(f, slots)
		}
		constants[i] = s.addr.IVal
		if p := f.params[i]; constants[i] < p.low || constants[i] > p.high {
			return g.genVariableShift(f, slots)
		}
	}
	text, ret := f.code(constants), f.typ.Ret
	switch {
	case ret.Kind == TypeStruct:
		defineVector(g.prog.StructDefs, ret.Tag)
		slot := g.allocStructSlot(ret.Tag)
		g.simd(text, TypeStruct, ret.Tag, slot, args...)
		return slot
	case ret.Kind == TypeVoid:
		g.simd(text, TypeVoid, "", IRAddr{}, args...)
		return constAddr(0)
	}
	dst := g.callResult(ret.Kind)
	g.simd(text, ret.Kind, "", dst, args...)
	return dst
}

// genVariableShift generates a shift by a number of bits that is no constant.
func (g *irGen) genVariableShift(f *neonFunc, slots []callArgSlot) IRAddr {
	op := ">>"
	if strings.HasPrefix(f.name, "vshl") {
		op = "<<"
	}
	x, by, ct := slots[0].addr, slots[1].addr, f.typ.Ret
	if v := vectorCT(ct); v != nil {
		return g.vectorArith(op, ct.Tag, v.elem, x, g.splat(ct.Tag, g.convert(by, TypeInt, v.elem.Kind)))
	}
	return g.genArith(op, ct.Kind, x, by)
}

// neonOperand is an operand in the text of the table: "{", a number or a free
// register, "+" a register behind it, how it is written, "}", and "[" an
// element "]".
var neonOperand = regexp.MustCompile(`^(\{?)([0-9]|t[23]?)(?:\+([0-9]))?(b|<|:\w+)?(?:\*([0-9]))?(\}?)(?:\[(#?)([0-9]+)\])?$`)

// code returns the instructions of the intrinsic, with the operands where the
// calling convention has them and the constants in place.
func (f *neonFunc) code(constants []int) string {
	// The registers of the operands; those of the integers are general ones.
	vregs, xregs := 0, 0
	vreg, xreg := make([]int, len(f.params)+1), make([]int, len(f.params)+1)
	for i, p := range f.params {
		switch {
		case p.constant:
		case p.isGeneral():
			if p.bits == 128 && p.ptr == "" {
				xregs += xregs & 1
				xreg[i+1] = xregs
				xregs += 2
			} else {
				xreg[i+1] = xregs
				xregs++
			}
		default:
			vreg[i+1] = vregs
			vregs += p.count
		}
	}
	var out, before []string
	moved := make([]bool, len(f.params)+1)
	shape := func(k int) neonShape {
		if k == 0 {
			return f.result
		}
		return f.params[k-1]
	}
	// inVector returns the vector register with operand k.
	inVector := func(k int) int {
		if s := shape(k); k > 0 && s.isInt() && !moved[k] {
			moved[k] = true
			vreg[k] = vregs
			vregs++
			switch s.bits {
			case 128:
				before = append(before, fmt.Sprintf("fmov d%d, x%d", vreg[k], xreg[k]), fmt.Sprintf("mov v%d.d[1], x%d", vreg[k], xreg[k]+1))
			case 64:
				before = append(before, fmt.Sprintf("fmov d%d, x%d", vreg[k], xreg[k]))
			default:
				before = append(before, fmt.Sprintf("fmov s%d, w%d", vreg[k], xreg[k]))
			}
		}
		return vreg[k]
	}
	free := func(name string) int { return map[string]int{"t": 16, "t2": 17, "t3": 18}[name] }

	operand := func(mnemonic, tok string) string {
		if rest, ok := strings.CutPrefix(tok, "%"); ok {
			rest, bytes := strings.CutSuffix(rest, "*")
			k, _ := strconv.Atoi(rest)
			v := constants[k-1]
			if bytes {
				v *= f.elem.bits / 8
			}
			return "#" + strconv.Itoa(v)
		}
		if len(tok) == 3 && tok[0] == '[' {
			return fmt.Sprintf("[x%d]", xreg[tok[1]-'0'])
		}
		m := neonOperand.FindStringSubmatch(tok)
		if m == nil {
			return tok
		}
		list, name, next, as, times, fixed, elem := m[1] != "", m[2], m[3], m[4], m[5], m[7] != "", m[8]
		var s neonShape
		k, reg := 0, 0
		if name[0] == 't' {
			s, reg = f.elem, free(name)
		} else {
			k = int(name[0] - '0')
			s = shape(k)
			if as == ":w" || as == ":x" {
				return as[1:] + strconv.Itoa(xreg[k])
			}
			reg = inVector(k)
		}
		if next != "" {
			reg += int(next[0] - '0')
		}
		letter := map[int]string{8: "b", 16: "h", 32: "s", 64: "d", 128: "q"}[s.bits]
		arr := letter // how the register is written
		switch {
		case as == "b":
			arr = strconv.Itoa(s.n*s.bits/8) + "b"
		case as == "<":
			arr = strconv.Itoa(s.n/2) + letter
		case as != "":
			arr = as[1:]
		case s.n > 1 && elem == "", s.n == 1 && (list && elem == "" || strings.HasSuffix(mnemonic, "addlp") || strings.HasSuffix(mnemonic, "adalp")):
			arr = strconv.Itoa(s.n) + letter
		}
		if list {
			count := s.count
			if times != "" {
				count = int(times[0] - '0')
			} else if as != "" {
				count = 1
			}
			var regs []string
			for i := range count {
				regs = append(regs, fmt.Sprintf("v%d.%s", reg+i, arr))
			}
			tok = "{" + strings.Join(regs, ", ") + "}"
		} else if elem == "" && !isDigit(arr[0]) {
			return arr + strconv.Itoa(reg)
		} else {
			tok = fmt.Sprintf("v%d.%s", reg, arr)
		}
		if elem != "" {
			i, _ := strconv.Atoi(elem)
			if !fixed {
				i = constants[i-1]
			}
			tok += "[" + strconv.Itoa(i) + "]"
		}
		return tok
	}

	text := f.row.text
	if p := f.params; strings.HasPrefix(text, "?shll") && len(p) == 2 && constants[1] == p[0].bits {
		text = strings.TrimPrefix(text, "?s") // SHLL is for just this number of bits
		text = "s" + text
	}
	sign := "s"
	if f.elem.class == 'u' {
		sign = "u"
	}
	result, general := 0, false
	for _, line := range strings.Split(strings.ReplaceAll(text, "?", sign), "; ") {
		switch {
		case line == "=x":
			general = true
			continue
		case line[0] == '=':
			if line[1] == 't' {
				result = free(line[1:])
			} else {
				result = inVector(int(line[1] - '0'))
			}
			continue
		}
		mnemonic, rest, _ := strings.Cut(line, " ")
		ops := strings.Fields(rest)
		for i, tok := range ops {
			ops[i] = operand(mnemonic, tok)
		}
		out = append(out, strings.TrimSpace(mnemonic+" "+strings.Join(ops, ", ")))
	}
	switch s := f.result; {
	case s.class == 0 || general:
	case s.isInt() && s.bits == 128:
		out = append(out, fmt.Sprintf("fmov x0, d%d", result), fmt.Sprintf("mov x1, v%d.d[1]", result))
	case s.isInt() && s.bits == 64:
		out = append(out, fmt.Sprintf("fmov x0, d%d", result))
	case s.isInt():
		out = append(out, fmt.Sprintf("fmov w0, s%d", result))
	case result != 0:
		out = append(out, fmt.Sprintf("mov v0.16b, v%d.16b", result))
	}
	return strings.Join(append(before, out...), ";")
}
