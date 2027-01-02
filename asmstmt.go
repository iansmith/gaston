package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// asmstmt.go — asm statements with a template. When the types of the operands
// are known (checkAsm) each operand in a register gets one. When the code is
// generated (genAsm) the operands are written into the template as text, and
// the text is assembled. If that makes instructions and nothing else, they are
// the code; otherwise the text goes to the assembler of the file (asmunit.go).
// As under gcc, what is wrong with the template or the place of an operand is
// an error only if something reaches the statement.
//
// gaston keeps every value in memory between two operations, so a statement is
// its inputs loaded into their registers, the instructions with nothing
// between them, and its outputs stored. No two operands share a register
// unless a constraint ties them, so an early clobber says nothing new, and
// a register that the statement clobbers holds nothing.

// asmStmt is the asm statement of a KindAsm. The children of the node are the
// operands as asmOperand makes them, the outputs first.
type asmStmt struct {
	template string
	basic    bool // without operands: "%" is not special
	outputs  int
	labels   int // of an asm goto: the last children (asmgoto.go)
	clobbers []*Node

	// Set by checkAsm.
	failed string // why it cannot be compiled
	pieces []asmPiece
	place  []asmPlace
	saved  []int // the registers to preserve that it changes
}

type asmPlaceKind int

const (
	asmUnused asmPlaceKind = iota // evaluated, and not named by the template
	asmInReg
	asmInVec     // in a SIMD&FP register
	asmInMemory  // reg holds the address
	asmImmediate // written into the instruction
	asmSymbolic  // the address of a symbol, written into the instruction
	asmJump      // a label of an asm goto
)

// asmPlace is where an operand is during the statement.
type asmPlace struct {
	kind asmPlaceKind
	reg  int
	// among are the registers that the constraint allows, nil for any.
	among []int
	imm   int64    // also the distance from the symbol
	addr  constVal // of asmSymbolic
	sym   string   // its name in the object, set by genAsm
	tied  bool     // an input in the register of an output
	bits  TypeKind // the type that moves the value of an aggregate, or of a tied input of another kind; 0 for its own
}

// noInlineAsm is the option -fno-inline-asm, with which cmd/muslbuild compiles
// musl: there an asm is a function that gaston provides (muslprims.go), and one
// that reached the compiler would mean that a file was not replaced.
var noInlineAsm bool

const asmUnsupported = "inline asm is not supported"

// asmMessage is the error e of an asm with the given template.
func asmMessage(template string, e *asmError) string {
	before := template[:min(e.pos, len(template))]
	return fmt.Sprintf("asm: %s (line %d, column %d of the template)", e.msg,
		strings.Count(before, "\n")+1, len(before)-strings.LastIndexByte(before, '\n'))
}

// asmNode is an asm statement with the given parts; without operands and
// clobbers it is a basic asm.
func asmNode(l *lexer, pos srcPos, template string, basic bool, outputs, inputs, clobbers []*Node) *Node {
	if l.checkGoto(nil); template == "" {
		if n := emptyAsmNode(l, outputs, inputs); n != nil {
			return n
		}
	}
	return newAsmNode(pos, template, basic, outputs, inputs, clobbers)
}

func newAsmNode(pos srcPos, template string, basic bool, outputs, inputs, clobbers []*Node) *Node {
	return &Node{Kind: KindAsm, Pos: pos, Children: slices.Concat(outputs, inputs),
		Asm: &asmStmt{template: template, basic: basic, outputs: len(outputs), clobbers: clobbers}}
}

// ── constraints ─────────────────────────────────────────────────────────────

// asmAlt is one alternative of a constraint: the places it allows.
type asmAlt struct {
	reg, mem bool
	among    []int // the registers that it can be with reg, in this order; nil for any
	vec      int   // so many of the SIMD&FP registers, from the first
	// imms are the letters of immediate operands, which asmOperandRules.fits
	// knows. With "i" or "S" the address of a symbol is one too.
	imms string
	// A constant that the letter inReg of imms takes is written as a register
	// with the modifiers regAs. Where the template names the operand in another
	// way, or without one, it gets a register if reg allows that.
	inReg rune
	regAs string
	tie   int    // the output whose register it is, or -1
	other string // a letter that gaston does not know
}

// ── the template ────────────────────────────────────────────────────────────

// asmPiece is a part of the template: text, or an operand with a modifier.
type asmPiece struct {
	pos      int
	text     string
	operand  int // -1 for text
	modifier byte
}

// asmPieces splits the template of an extended asm. index returns the operand
// with a symbolic name, -1 if there is none; n is the number of operands.
// A modifier is one that some operand can have. "%=" is number, which no other
// statement of the file has. Of alternatives in braces, where the target has
// them, it is the first; as with gcc, what is not taken is not looked at.
func asmPieces(template, number string, n int, index func(name string) int) ([]asmPiece, *asmError) {
	var out []asmPiece
	special, open := "%", -1 // the place of the brace
	if tgt.syntax.alternatives {
		special = "%{|}"
	}
	for pos := 0; pos < len(template); {
		next := strings.IndexAny(template[pos:], special)
		if c := template[pos]; next == 0 && c != '%' {
			switch {
			case c == '{' && open >= 0:
				return nil, asmErrorf(pos, "alternatives in alternatives")
			case c == '{':
				open = pos
			case open < 0:
				out = append(out, asmPiece{pos: pos, text: template[pos : pos+1], operand: -1})
			case c == '|':
				for pos < len(template) && template[pos] != '}' {
					if template[pos] == '%' {
						pos++
					}
					pos++
				}
				if pos >= len(template) {
					return nil, asmErrorf(open, "the alternatives have no end")
				}
				open = -1
			default:
				open = -1
			}
			pos++
			continue
		}
		if next != 0 {
			end := len(template)
			if next > 0 {
				end = pos + next
			}
			out = append(out, asmPiece{pos: pos, text: template[pos:end], operand: -1})
			pos = end
			continue
		}
		p, start := asmPiece{pos: pos, operand: -1}, pos
		pos++
		rest := template[pos:]
		if rest != "" && (rest[0] == '=' || strings.IndexByte(special, rest[0]) >= 0) {
			if p.text = rest[:1]; p.text == "=" {
				p.text = number
			}
			out = append(out, p)
			pos++
			continue
		}
		if rest != "" && (rest[0] >= 'a' && rest[0] <= 'z' || rest[0] >= 'A' && rest[0] <= 'Z') {
			p.modifier = rest[0]
			rest = rest[1:]
			pos++
		}
		digits := len(rest) - len(strings.TrimLeft(rest, "0123456789"))
		switch {
		case digits > 0:
			v, err := strconv.Atoi(rest[:digits])
			if err != nil || v >= n {
				return nil, asmErrorf(start, "there is no operand '%s'", template[start:pos+digits])
			}
			p.operand = v
			pos += digits
		case strings.HasPrefix(rest, "[") && strings.Contains(rest, "]"):
			end := strings.IndexByte(rest, ']')
			if p.operand = index(rest[1:end]); p.operand < 0 {
				return nil, asmErrorf(start, "there is no operand named '%s'", rest[1:end])
			}
			pos += end + 1
		default:
			return nil, asmErrorf(start, "'%s' is not an operand", template[start:min(pos+1, len(template))])
		}
		if p.modifier != 0 && !isAsmModifier(p.modifier) {
			return nil, asmErrorf(start, "operand modifier '%c'", p.modifier)
		}
		out = append(out, p)
	}
	if open >= 0 {
		return nil, asmErrorf(open, "the alternatives have no end")
	}
	return out, nil
}

// isAsmModifier reports whether there is a kind of operand that the target
// writes with the modifier.
func isAsmModifier(modifier byte) bool {
	for kind := asmInReg; kind <= asmJump; kind++ {
		if _, ok := tgt.asm.operands().text(asmPlace{kind: kind}, modifier); ok {
			return true
		}
	}
	return false
}

// asmName is a symbol as the text of an asm has it: for macOS with the
// underscore that the symbol of a C name begins with there.
func asmName(name string) string {
	if targetSystem.format == formatMachO {
		name = machoName(name)
	}
	for i := range len(name) {
		if !isAsmWord(name[i]) {
			return strconv.Quote(name)
		}
	}
	return name
}

// assembleAlone returns the instructions of a text that is these and nothing
// else: ok is false if it has labels that others may see, relocations or other
// sections, or does not assemble on its own.
func assembleAlone(t *asmText) (code string, ok bool) {
	text, _, bad := t.write()
	if bad != nil {
		return "", false
	}
	src, bad := newAsmSource("", text, targetSystem.format)
	if bad != nil {
		return "", false
	}
	a := newAssembler(targetSystem.format)
	a.run(src)
	left := len(a.pushed) > 0 || a.sec != a.sections[0]
	a.finish()
	if left || len(a.diags) > 0 || len(a.sections) > 3 || a.sections[1].size+a.sections[2].size > 0 ||
		len(a.order)+len(a.numeric)+len(a.macros)+len(a.aliases)+len(a.groups)+len(a.files) > 0 {
		return "", false
	}
	sec := a.sections[0]
	if len(sec.out.relas) > 0 || sec.align > tgt.codeAlign || sec.size%tgt.codeAlign != 0 || slices.ContainsFunc(sec.marks, func(m asmMark) bool { return m.kind != 'x' }) {
		return "", false
	}
	return string(sec.out.data), true
}

// ── registers ───────────────────────────────────────────────────────────────

// readsPlatformRegister reports whether n declares a variable in the register of
// the static chain without a value. The variable has what is in the register, which is how a function gets
// the static chain that it was called with. In any other register is what the
// generated code last had there.
func readsPlatformRegister(n *Node) bool {
	reg, ok := tgt.asm.operands().register(n.AsmLabel)
	_, chain := tgt.asm.operands().special()
	return n.IsRegister && ok && reg == chain && !isFPType(n.Type) && intBits(n.Type) <= 64
}

// platformRegister generates the read of that register.
func (g *irGen) platformRegister() IRAddr {
	t := g.newTemp()
	_, chain := tgt.asm.operands().special()
	g.emit(Quad{Op: IRRegStore, Dst: t, Src2: constAddr(chain)})
	return t
}

// registerOf is the register that the variable e is bound to, "" if none.
func (st *symTable) registerOf(e *Node) string {
	if e.Kind != KindVar {
		return ""
	}
	if s := st.lookup(e.Name); s != nil && s.register && !s.isGlobal {
		return s.boundTo
	}
	return ""
}

// asmClobbers returns the registers among the clobbers.
func asmClobbers(clobbers []*Node, errs *[]string) map[int]bool {
	regs := make(map[int]bool)
	rules := tgt.asm.operands()
	frame, _ := rules.special()
	for _, c := range clobbers {
		name := strings.TrimPrefix(c.Name, "%")
		if name == "cc" || name == "memory" {
			continue // every value is in memory, and nothing expects flags
		}
		if reg, ok := rules.register(c.Name); ok {
			if reg == frame {
				*errs = append(*errs, fmt.Sprintf("asm clobbers '%s', the frame pointer", name))
			}
			regs[reg] = true
			continue
		}
		*errs = append(*errs, fmt.Sprintf("unknown register name '%s' in asm", c.Name))
	}
	return regs
}

// ── semantic check ──────────────────────────────────────────────────────────

// checkAsm checks the operands of the asm statement n, gives them their places
// and assembles the template.
func (st *symTable) checkAsm(n *Node, errs *[]string) {
	stmt := *n.Asm
	n.Asm = &stmt
	before := len(*errs)
	fail := func(format string, args ...any) { *errs = append(*errs, fmt.Sprintf(format, args...)) }
	index := func(name string) int {
		return slices.IndexFunc(n.Children, func(o *Node) bool { return o.Op != "" && o.Op == name })
	}
	for i, o := range n.Children {
		if o.Op != "" && index(o.Op) != i {
			fail("two asm operands are named '%s'", o.Op)
		}
	}
	clobbered := asmClobbers(stmt.clobbers, errs)
	_, platformReg := tgt.asm.operands().special()
	if clobbered[platformReg] && targetSystem.x18Reserved {
		// clang says as much, and takes the statement.
		st.warn("asm clobbers 'x18', which macOS keeps for itself: the system may change it at any time, and expects that no program does")
	}

	// output is the operand that a matching constraint names.
	output := func(name string) int {
		i, err := strconv.Atoi(name)
		if err != nil {
			i = index(strings.Trim(name, "[]"))
		}
		if i < 0 || i >= stmt.outputs || strings.Contains(n.Children[i].Name, "+") {
			return -1
		}
		return i
	}
	operands := n.Children[:len(n.Children)-stmt.labels]
	constraints := make([][]asmAlt, len(operands))
	for i, o := range operands {
		checkExpr(o.Children[0], st, errs)
		if i < stmt.outputs {
			if e := o.Children[0]; e.Type == TypeIntArray && st.isLvalue(e) {
				st.checkWritable(e, "asm output", errs) // in memory
			} else {
				st.checkStore(e, "asm output", errs)
			}
		}
		var err string
		if constraints[i], err = parseConstraint(o.Name, i < stmt.outputs, output); err != "" {
			fail("%s", err)
		} else if len(constraints[i]) != len(constraints[0]) {
			fail("the operand constraints of an asm differ in the number of alternatives")
		}
	}
	if len(*errs) > before {
		return
	}

	var bad *asmError
	st.asms++
	if stmt.pieces, bad = stmt.split(n, strconv.Itoa(st.asms), index); bad != nil {
		stmt.failed = asmMessage(stmt.template, bad)
		return
	}
	// How the template names each operand.
	named, modifiers := make([]bool, len(n.Children)), make([]string, len(n.Children)) // the labels do not matter
	for _, p := range stmt.pieces {
		if p.operand >= 0 {
			named[p.operand] = true
			modifiers[p.operand] += string(rune(p.modifier)) // 0 for none
		}
	}

	// The first alternative that all operands can have.
	var why string
	alternatives := 1
	if len(constraints) > 0 {
		alternatives = len(constraints[0])
	}
	for k := range alternatives {
		stmt.place = make([]asmPlace, len(operands))
		reason := ""
		for i, o := range operands {
			if stmt.place[i], reason = st.asmPlaceOf(o, constraints[i][k], i < stmt.outputs, modifiers[i]); reason != "" {
				break
			}
			stmt.place[i].among = constraints[i][k].among
			if tie := constraints[i][k].tie; tie >= 0 && stmt.place[i].tied {
				if reason = st.asmTie(o, operands[tie], &stmt, i, tie); reason != "" {
					break
				}
			}
		}
		if reason == "" {
			why = ""
			break
		}
		if why == "" {
			why = reason
		}
	}
	if why != "" {
		stmt.failed = why
		return
	}

	// Registers: first those that variables are bound to.
	bound := make([]bool, len(operands))
	taken := map[int]string{}
	for i := range stmt.place {
		p := &stmt.place[i]
		name := st.registerOf(n.Children[i].Children[0])
		if name == "" || p.tied || p.kind != asmInReg && p.kind != asmInVec {
			continue
		}
		reg, _ := tgt.asm.operands().register(name)
		switch {
		case (reg >= vectorBase) != (p.kind == asmInVec):
			stmt.failed = fmt.Sprintf("impossible constraint \"%s\" in asm: the variable is in register '%s'", n.Children[i].Name, name)
		case taken[reg] == "" && clobbered[reg]:
			stmt.failed = fmt.Sprintf("the register '%s' of a variable is among the clobbers of the asm", name)
		case reg < vectorBase && !tgt.asm.operands().bindable(reg):
			stmt.failed = fmt.Sprintf("a variable in register '%s' as an operand of an asm is not supported", name)
		case p.kind == asmInReg && p.among != nil && !slices.Contains(p.among, reg):
			stmt.failed = fmt.Sprintf("impossible constraint \"%s\" in asm: the variable is in register '%s'", n.Children[i].Name, name)
		}
		if stmt.failed != "" {
			return
		}
		if reg == platformReg && targetSystem.x18Reserved {
			st.warn("an asm operand is in 'x18', which macOS keeps for itself: the system may change it at any time, and expects that no program does")
		}
		taken[reg], clobbered[reg], bound[i] = name, true, true
		p.reg = reg % vectorBase
	}
	// Then those that have few to choose from, using augmenting-path matching
	// so overlapping narrow classes never starve one another.
	var narrow []int
	for i := range stmt.place {
		p := &stmt.place[i]
		if !bound[i] && !p.tied && p.kind == asmInReg && p.among != nil {
			narrow = append(narrow, i)
		}
	}
	owner := map[int]int{} // reg -> index in narrow
	var assign func(ni int, seen map[int]bool) bool
	assign = func(ni int, seen map[int]bool) bool {
		for _, reg := range stmt.place[narrow[ni]].among {
			if clobbered[reg] || seen[reg] {
				continue
			}
			seen[reg] = true
			if prev, used := owner[reg]; !used || assign(prev, seen) {
				owner[reg] = ni
				return true
			}
		}
		return false
	}
	for ni := range narrow {
		if !assign(ni, map[int]bool{}) {
			stmt.failed = "asm operand has impossible constraints: there are not enough registers"
			return
		}
	}
	for reg, ni := range owner {
		i := narrow[ni]
		stmt.place[i].reg, bound[i], clobbered[reg] = reg, true, true
	}
	general, vector := tgt.asm.operands().choice()
	next := 0
	for i := range stmt.place {
		p := &stmt.place[i]
		if bound[i] {
			continue
		}
		if p.kind == asmInMemory && !named[i] {
			p.kind = asmUnused
		}
		if !p.tied && p.kind == asmInVec {
			i := slices.IndexFunc(vector, func(reg int) bool { return reg < p.reg && !clobbered[vectorBase+reg] })
			if i < 0 {
				stmt.failed = "asm operand has impossible constraints: there are not enough registers"
				return
			}
			p.reg = vector[i]
			clobbered[vectorBase+p.reg] = true
			continue
		}
		if p.tied || p.kind != asmInReg && p.kind != asmInMemory {
			continue
		}
		for next < len(general) && clobbered[general[next]] {
			next++
		}
		if next == len(general) {
			stmt.failed = "asm operand has impossible constraints: there are not enough registers"
			return
		}
		p.reg = general[next]
		clobbered[p.reg] = true
	}
	for i, o := range operands {
		if p := &stmt.place[i]; p.tied {
			p.kind, p.reg = stmt.place[p.reg].kind, stmt.place[p.reg].reg
		} else if p.kind == asmInMemory {
			// From here on the operand is its address.
			addr := &Node{Kind: KindAddrOf, Pos: o.Pos, Children: []*Node{o.Children[0]}}
			checkExpr(addr, st, errs)
			o.Children[0] = addr
		}
	}
	for reg := range vectorBase + 32 {
		if clobbered[reg] && tgt.asm.operands().preserved(reg) {
			stmt.saved = append(stmt.saved, reg)
		}
	}
}

// split splits the template of n; index returns the child with a name. In a
// basic asm "%" is not special.
//
// An operand that is read and written counts twice: a number after those of
// the inputs is the operand as an input. The labels come after that.
func (stmt *asmStmt) split(n *Node, number string, index func(name string) int) ([]asmPiece, *asmError) {
	if stmt.basic {
		return []asmPiece{{text: stmt.template, operand: -1}}, nil
	}
	operands := len(n.Children) - stmt.labels
	var again []int
	for i, o := range n.Children[:stmt.outputs] {
		if strings.Contains(o.Name, "+") {
			again = append(again, i)
		}
	}
	pieces, err := asmPieces(stmt.template, number, len(n.Children)+len(again), func(name string) int {
		i := index(name)
		if i >= operands {
			i += len(again)
		}
		return i
	})
	for i := range pieces {
		switch p := &pieces[i]; {
		case p.operand >= operands+len(again):
			p.operand -= len(again)
		case p.operand >= operands:
			p.operand = again[p.operand-operands]
		}
	}
	return pieces, err
}

// asmPlaceOf returns the place that the alternative alt gives to operand o, or
// why it gives none. modifiers are those with which the template names the
// operand.
func (st *symTable) asmPlaceOf(o *Node, alt asmAlt, isOutput bool, modifiers string) (asmPlace, string) {
	e := o.Children[0]
	if alt.tie >= 0 {
		return asmPlace{kind: asmInReg, reg: alt.tie, tied: true}, ""
	}
	v, constant := st.evalConst(e)
	if constant && !isOutput && v.isAddr() && v.code == "" && !alt.reg && !alt.mem && strings.ContainsAny(alt.imms, "iS") {
		return asmPlace{kind: asmSymbolic, imm: v.ival, addr: v}, ""
	}
	if constant && !isOutput && isIntegerType(e.Type) && !is128(e.Type) && !v.isAddr() {
		n := v.ival
		if size, _ := scalarSize(e.Type); size == 4 {
			n = int64(int32(n))
		}
		for _, letter := range alt.imms {
			if tgt.asm.operands().fits(letter, n) && !(letter == alt.inReg && alt.reg && strings.Trim(modifiers, alt.regAs) != "") {
				return asmPlace{kind: asmImmediate, imm: n}, ""
			}
		}
	}
	kind := decay(typeOf(e)).Kind
	isBits := e.Kind == KindFieldAccess && e.BitWidth > 0
	size, _ := scalarSize(kind)
	number := isIntegerType(kind) || isFPType(kind)
	aggregate := isAsmAggregate(e, isOutput)
	switch {
	case alt.vec > 0 && asmVectorKind(e) != 0:
		return asmPlace{kind: asmInVec, reg: alt.vec}, ""
	case aggregate && (alt.reg || alt.vec > 0):
		p, reason := st.asmAggregatePlace(o, alt)
		if reason != "" && alt.mem && st.isLvalue(e) {
			return asmPlace{kind: asmInMemory}, ""
		}
		return p, reason
	case alt.reg && (isPtrType(kind) || isIntegerType(kind) && size <= 8):
		return asmPlace{kind: asmInReg}, ""
	case alt.vec > 0 && (number || isPtrType(kind)):
		return asmPlace{kind: asmInVec, reg: alt.vec}, "" // checkAsm chooses the register
	case alt.reg && number && size <= 8:
		return asmPlace{kind: asmInReg}, ""
	case alt.mem && st.isLvalue(e) && !isBits:
		return asmPlace{kind: asmInMemory}, ""
	case alt.mem:
		return asmPlace{}, fmt.Sprintf("asm operand with the constraint \"%s\" is not in memory", o.Name)
	case alt.reg, alt.vec > 0:
		return asmPlace{}, fmt.Sprintf("%s in a register of an asm is not supported", typeClass(kind))
	case alt.other != "":
		return asmPlace{}, fmt.Sprintf("asm constraint '%s' of \"%s\" is not supported", alt.other, o.Name)
	}
	return asmPlace{}, fmt.Sprintf("impossible constraint \"%s\" in asm: the operand is not a constant that fits", o.Name)
}

// asmTie checks the input in, operand i, which is to be where the output out,
// operand tie, is.
func (st *symTable) asmTie(in, out *Node, stmt *asmStmt, i, tie int) string {
	limit := 8
	switch stmt.place[tie].kind {
	case asmInVec:
		limit = 16
	case asmInReg:
	default:
		return fmt.Sprintf("asm input constraint \"%s\" matches an output that is not in a register", in.Name)
	}
	if limit < 16 || asmVectorKind(in.Children[0]) == 0 {
		kind := out.Children[0].Type
		bits, ok := st.asmTied(in.Children[0], limit, isIntegerType(kind) || isPtrType(kind))
		if !ok {
			return "asm operands tied by a matching constraint have different kinds of types"
		}
		if limit < 16 || in.Children[0].Type == TypeStruct {
			stmt.place[i].bits = bits
		}
	}
	for _, p := range stmt.place[:i] {
		if p.tied && p.reg == tie {
			return fmt.Sprintf("asm output operand %d is matched by two inputs", tie)
		}
	}
	return ""
}

// ── code ────────────────────────────────────────────────────────────────────

// genAsm emits an asm statement. All operands are evaluated before the first
// register is loaded, and all registers are stored before the first output is
// assigned: what assigns it may use registers.
func (g *irGen) genAsm(n *Node) {
	stmt := n.Asm
	fail := func(msg string) { g.asmErrs = append(g.asmErrs, n.Pos.prefix()+msg+n.Pos.usedIn()) }
	if stmt.failed != "" {
		fail(stmt.failed)
		return
	}
	text := &asmText{pos: n.Pos, template: stmt.template, pieces: stmt.pieces, place: slices.Clone(stmt.place)}
	for i := range text.place {
		if p := &text.place[i]; p.kind == asmSymbolic {
			p.sym = g.constSymbol(p.addr)
			g.genExpr(n.Children[i].Children[0]) // it is used: a function may be there on demand
		}
	}
	operands := n.Children[:len(n.Children)-stmt.labels]
	stubs, targets := g.asmStubLabels(stmt.labels)
	text.place = append(text.place, targets...)
	code, plain := "", false
	if stmt.labels == 0 {
		code, plain = assembleAlone(text)
	}
	quad := Quad{Op: IRAsm, Extra: code}
	if !plain || len(g.prog.FileAsm) > 0 || g.asmShared {
		g.asmShared = true // it may define what changes the next one
		g.prog.Asms = append(g.prog.Asms, text)
		quad = Quad{Op: IRAsm, Src2: constAddr(len(g.prog.Asms)), Extra: strings.Join(stubs, " ")}
	}
	load := func(reg int, from IRAddr) { g.emit(Quad{Op: IRRegLoad, Src1: from, Src2: constAddr(reg)}) }
	store := func(reg int) IRAddr {
		t := g.newTemp()
		g.emit(Quad{Op: IRRegStore, Dst: t, Src2: constAddr(reg)})
		return t
	}
	// A value for a SIMD&FP register goes through memory, as does one that has
	// another kind of register than its type: buf[i] is the address.
	buf := make([]IRAddr, len(operands))
	kinds := make([]TypeKind, len(operands))
	buffer := func() IRAddr {
		name := fmt.Sprintf("#asm%d", g.tempN)
		g.tempN++
		return g.aggregatePtr(g.addLocal(name, leafCType(TypeInt128), 0))
	}
	// bits is an integer type of the size of a floating-point one.
	bits := func(kind TypeKind) TypeKind {
		switch size, _ := scalarSize(kind); size {
		case 1:
			return TypeUnsignedChar
		case 2:
			return TypeUnsignedShort
		case 4:
			return TypeUnsignedInt
		}
		return TypeUnsignedLong
	}
	put := func(i int, val IRAddr) { // the value of operand i into its buffer
		if v := vectorNode(n.Children[i].Children[0]); v != nil {
			g.emit(Quad{Op: IRStructCopy, Dst: buf[i], Src1: val, Src2: constAddr(v.size())})
		} else if e := n.Children[i].Children[0]; isAsmAggregate(e, i < stmt.outputs) {
			size, _ := scalarSize(kinds[i])
			g.emit(Quad{Op: IRStructCopy, Dst: buf[i], Src1: val, Src2: constAddr(size)})
		} else {
			g.storeMem(buf[i], 0, kinds[i], val)
		}
	}
	vec := func(op IROpCode, i int) {
		g.emit(Quad{Op: op, Src1: buf[i], Src2: constAddr(stmt.place[i].reg), TypeHint: kinds[i]})
	}
	lvals := make([]lval, stmt.outputs)
	vals := make([]IRAddr, len(operands))
	for i, o := range operands {
		e := o.Children[0]
		p := stmt.place[i]
		if kinds[i] = decay(typeOf(e)).Kind; asmVectorKind(e) != 0 {
			kinds[i] = asmVectorKind(e)
		}
		if p.bits != 0 {
			kinds[i] = p.bits
		}
		if p.kind == asmInVec || p.kind == asmInReg && (p.bits != 0 || isFPType(kinds[i])) {
			buf[i] = buffer()
		}
		switch {
		case i >= stmt.outputs || p.kind == asmInMemory:
			if p.kind == asmInVec || p.kind == asmInReg && buf[i].Kind != AddrNone {
				put(i, g.genExpr(e))
			} else if p.kind == asmInReg || p.kind == asmInMemory {
				vals[i] = g.snapshot(g.genExpr(e), TypeLong)
			} else if p.kind == asmUnused {
				g.genLVal(e)
			}
		case p.kind == asmInReg || p.kind == asmInVec:
			lvals[i] = g.genLVal(e)
			if lvals[i].base.Kind != AddrNone {
				lvals[i].base = g.snapshot(lvals[i].base, TypeLong) // another output may be the pointer
			}
			if strings.Contains(o.Name, "+") {
				if v := g.loadLVal(lvals[i]); buf[i].Kind != AddrNone {
					put(i, v)
				} else {
					vals[i] = g.snapshot(v, TypeLong)
				}
			}
		default:
			g.genLVal(e)
		}
	}
	loaded := func(i int) bool { return i >= stmt.outputs || strings.Contains(n.Children[i].Name, "+") }
	for i, p := range stmt.place {
		if p.kind == asmInReg && buf[i].Kind != AddrNone && loaded(i) {
			vals[i] = g.loadMem(buf[i], 0, bits(kinds[i]))
		}
	}
	saved := make([]IRAddr, len(stmt.saved))
	savedVec := func(op IROpCode, i int) {
		g.emit(Quad{Op: op, Src1: saved[i], Src2: constAddr(stmt.saved[i] - vectorBase), TypeHint: TypeDouble})
	}
	for i, reg := range stmt.saved {
		if reg >= vectorBase {
			saved[i] = buffer()
		}
	}
	for i, reg := range stmt.saved {
		if reg >= vectorBase {
			savedVec(IRVecStore, i)
		} else {
			saved[i] = store(reg)
		}
	}
	for i, p := range stmt.place {
		if p.kind == asmInVec && loaded(i) {
			vec(IRVecLoad, i)
		} else if vals[i].Kind != AddrNone {
			load(p.reg, vals[i])
		}
	}
	g.emit(quad)
	// finish is what follows the instructions, on every way out of them.
	finish := func() {
		for i, p := range stmt.place[:stmt.outputs] {
			if p.kind == asmInVec {
				vec(IRVecStore, i)
			} else if p.kind == asmInReg {
				vals[i] = store(p.reg)
			}
		}
		for i, reg := range stmt.saved {
			if reg >= vectorBase {
				savedVec(IRVecLoad, i)
			} else {
				load(reg, saved[i])
			}
		}
		for i, p := range stmt.place[:stmt.outputs] {
			if p.kind != asmInReg && p.kind != asmInVec {
				continue
			}
			if buf[i].Kind != AddrNone {
				if p.kind == asmInReg {
					g.storeMem(buf[i], 0, bits(kinds[i]), vals[i])
				}
				if vals[i] = buf[i]; !isAsmAggregate(n.Children[i].Children[0], true) {
					vals[i] = g.loadMem(buf[i], 0, kinds[i])
				}
			}
			g.storeAsmOutput(lvals[i], vals[i])
		}
	}
	finish()
	if len(stubs) == 0 {
		return
	}
	done := g.newLabel()
	g.emitJump(done)
	for i, label := range n.Children[len(operands):] {
		g.emitLabel(stubs[i])
		finish()
		if !g.genNonlocalGoto(label.Name) {
			g.jumpTo(label.Name)
		}
	}
	g.emitLabel(done)
}

// parseConstraint reads alternatives, operand matching and generic letters.
func parseConstraint(text string, isOutput bool, output func(name string) int) (alts []asmAlt, err string) {
	if isOutput {
		if !strings.ContainsAny(text, "+=") {
			return nil, fmt.Sprintf("asm output constraint \"%s\" lacks '='", text)
		}
	} else if strings.ContainsAny(text, "=+&") {
		return nil, fmt.Sprintf("asm input operand has output constraint \"%s\"", text)
	}
	for _, alt := range strings.Split(text, ",") {
		a := asmAlt{tie: -1}
		anyReg := false
		for i := 0; i < len(alt); i++ {
			switch ch := alt[i]; {
			case strings.IndexByte("=+&%?!^ ", ch) >= 0: // not about the place
			case ch == '*': // about the choice of registers
				i++
			case ch == 'r':
				a.reg, anyReg = true, true
			case ch == 'g':
				a.reg, a.mem, a.imms, anyReg = true, true, a.imms+"i", true
			case strings.IndexByte("moV", ch) >= 0:
				a.mem = true
			case ch == 'i' || ch == 'n':
				a.imms += string(ch)
			case ch >= '0' && ch <= '9' || ch == '[':
				end := i + 1
				if ch == '[' {
					end = i + strings.IndexByte(alt[i:], ']') + 1
				} else {
					for end < len(alt) && alt[end] >= '0' && alt[end] <= '9' {
						end++
					}
				}
				if end <= i || isOutput {
					return nil, fmt.Sprintf("invalid asm constraint \"%s\"", text)
				}
				if a.tie = output(alt[i:end]); a.tie < 0 {
					return nil, fmt.Sprintf("asm input constraint \"%s\" matches no write-only output operand", text)
				}
				i = end - 1
			default:
				var sub asmAlt
				tgt.asm.operands().constraintLetter(&sub, ch)
				if sub.reg && sub.among == nil {
					anyReg = true
				}
				tgt.asm.operands().constraintLetter(&a, ch)
			}
		}
		if anyReg {
			a.among = nil
		}
		alts = append(alts, a)
	}
	return alts, ""
}
