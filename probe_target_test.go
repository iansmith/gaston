package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// probe_target_test.go: the probe as target.go wants a target, but for its code
// generator (probe_code_test.go).

const probeMachineID = elf.Machine(0x7ab)

var probeTarget = &target{
	name:       "probe",
	title:      "Probe",
	machine:    probeMachineID,
	emulations: []string{"elf64probe"},
	codeAlign:  1,
	maxPage:    0x4000,
	mapping:    false,
	facts:      typeFacts{charSigned: !plainCharSigned, vectorModes: []int{32}},
	code:       probeCodeArch{},
	asm:        probeAsm{},
	link:       probeLink{},
	front:      probeFront{},
}

// ── relocations ───────────────────────────────────────────────────────────

const (
	rProbeNone uint32 = iota
	rProbe64
	rProbe32
	rProbePC64
	rProbePC32
	rProbePC8
	rProbePLT32
	rProbeGOTPC32
	rProbeTPOff32
	rProbeGOTTPOff
	rProbeTLSGD
	// Those of the loader.
	rProbeGlobDat
	rProbeJumpSlot
	rProbeRelative
	rProbeCopy
	rProbeTPOff64
	rProbeDTPMod64
	rProbeDTPOff64
	rProbeCount
)

var probeRelocNames = strings.Fields(`NONE 64 32 PC64 PC32 PC8 PLT32 GOTPC32 TPOFF32 GOTTPOFF TLSGD
	GLOB_DAT JUMP_SLOT RELATIVE COPY TPOFF64 DTPMOD64 DTPOFF64`)

type probeLink struct{ got *probeGOT }

// probeGOT says what .got.plt begins with: how long that is, and the words for the
// module and for the resolver, which the loader writes. base is
// pltShape.baseInPLT.
type probeGOT struct {
	header, module, resolver uint64
	base                     bool
}

func (l probeLink) gotShape() probeGOT {
	if l.got != nil {
		return *l.got
	}
	return probeGOT{header: 24, module: 8, resolver: 16, base: true}
}

func (probeLink) classify(rtype uint32) relocInfo {
	switch rtype {
	case rProbe64:
		return relocInfo{class: relocAbs, size: 8, align: 1, plain: true, code: true}
	case rProbe32: // no relocation of the loader has 32 bits
		return relocInfo{class: relocAbsPart, size: 4, align: 1, plain: true, code: true}
	case rProbePC64:
		return relocInfo{class: relocPC, size: 8, align: 1, plain: true, code: true}
	case rProbePC32:
		return relocInfo{class: relocPC, size: 4, align: 1, plain: true, near: true, code: true}
	case rProbePC8:
		return relocInfo{class: relocCall, size: 1, align: 1, near: true, code: true}
	case rProbePLT32:
		return relocInfo{class: relocCall, size: 4, align: 1, near: true, code: true}
	case rProbeGOTPC32:
		return relocInfo{class: relocGOT, size: 4, align: 1, code: true, slotAddend: true}
	case rProbeTPOff32:
		return relocInfo{class: relocTPLocal, size: 4, align: 1, code: true, thread: true}
	case rProbeGOTTPOff:
		return relocInfo{class: relocTPSlot, size: 4, align: 1, code: true, thread: true, slotAddend: true}
	case rProbeTLSGD:
		return relocInfo{class: relocTLSGD, size: 4, align: 1, code: true, thread: true, slotAddend: true}
	}
	return relocInfo{}
}

func (probeLink) relocName(rtype uint32) string {
	if rtype < rProbeCount {
		return "R_PROBE_" + probeRelocNames[rtype]
	}
	return strconv.Itoa(int(rtype))
}

func (l probeLink) canApply(text []byte, off uint64, use relocUse) (bool, int) {
	opcode := func(at uint64, op byte) bool { return at < uint64(len(text)) && text[at] == op }
	switch use.form {
	case formGiven:
		return l.classify(use.rtype).class != relocUnknown, 0
	case formDirect:
		return use.rtype == rProbeGOTPC32 && opcode(off-2, opLdg), 0
	case formNothing:
		return use.rtype == rProbePLT32 || use.rtype == rProbePC32 && opcode(off-2, opLea), 0
	}
	switch {
	case use.rtype == rProbeTPOff32:
		return use.form == formTPLocal, 0
	case use.rtype == rProbeGOTTPOff:
		return use.form == formTPLocal && opcode(off-2, opAddtp), 0
	case use.rtype == rProbeTLSGD: // with the call of __tls_get_addr behind it
		return opcode(off-2, opTlsgd) && opcode(off+4, opCall), 1
	}
	return false, 0
}

func (l probeLink) apply(text []byte, off uint64, use relocUse, place, sym uint64) error {
	info := l.classify(use.rtype)
	if ok, _ := l.canApply(text, off, use); !ok {
		return fmt.Errorf("%s cannot be applied to % x in form %d", l.relocName(use.rtype), text[off-min(off, 2):off], use.form)
	}
	value := sym + uint64(use.addend)
	put := func(v uint64) error {
		if d := int64(v); info.size == 4 && d != int64(int32(d)) && !(use.rtype == rProbe32 && v>>32 == 0) || info.size == 1 && d != int64(int8(d)) {
			return relocRange(d)
		}
		copy(text[off:], binary.LittleEndian.AppendUint64(nil, v)[:info.size])
		return nil
	}
	// replace puts other instructions in the place of some.
	replace := func(from uint64, size int, insns ...probeInsn) error {
		var code []byte
		for _, i := range insns {
			code = append(code, i.encode()...)
		}
		copy(text[from:], append(code, probeNops(size-len(code))...))
		return nil
	}
	fits := func(v uint64) error {
		if d := int64(v); d != int64(int32(d)) {
			return relocRange(d)
		}
		return nil
	}
	switch {
	case use.form == formNothing && text[off-1] == opCall && use.rtype == rProbePLT32:
		return replace(off-1, 5)
	case use.form == formNothing && use.rtype == rProbePLT32:
		return put(0) // to the next instruction
	case use.form == formNothing:
		return replace(off-2, 6, probeInsn{op: opMovi, a: int(text[off-1])})
	case use.form == formTPLocal && use.rtype == rProbeGOTTPOff:
		if err := fits(sym); err != nil {
			return err
		}
		return replace(off-2, 6, probeInsn{op: opAddi, a: int(text[off-1]), n: int64(sym)})
	case use.form == formTPLocal && use.rtype == rProbeTLSGD:
		if err := fits(sym); err != nil {
			return err
		}
		return replace(off-2, 11, probeInsn{op: opRdtp}, probeInsn{op: opAddi, n: int64(sym)})
	case use.form == formTPSlot:
		d := sym - (place + 6) // the end of the second instruction, which is at off
		if err := fits(d); err != nil {
			return err
		}
		return replace(off-2, 11, probeInsn{op: opRdtp}, probeInsn{op: opAddtp, n: int64(d)})
	case use.form == formDirect:
		text[off-2] = opLea
	}
	if use.rtype != rProbe64 && use.rtype != rProbe32 && use.rtype != rProbeTPOff32 {
		value -= place
	}
	return put(value)
}

func (probeLink) dyn() *dynRelocs {
	return &dynRelocs{abs: rProbe64, globDat: rProbeGlobDat, jumpSlot: rProbeJumpSlot, relative: rProbeRelative, copy: rProbeCopy,
		tpOffset: rProbeTPOff64, dtpMod: rProbeDTPMod64, dtpOff: rProbeDTPOff64}
}

const (
	probePLTHeader = 10
	probePLTEntry  = 12
)

// The header pushes the word of .got.plt with the module, 1, and jumps to the
// address in the one with the resolver, 2.
// An entry jumps to the address in its slot, which leads at first to what is
// behind that jump: it pushes the number of the entry and jumps to the header.
func (l probeLink) plt() *pltShape {
	shape := l.gotShape()
	return &pltShape{
		header: probePLTHeader, entry: probePLTEntry, gotHeader: shape.header, baseInPLT: shape.base,
		lazy: func(plt uint64, i int) uint64 { return plt + probePLTHeader + probePLTEntry*uint64(i) + 5 },
		write: func(text []byte, plt, got uint64, n int) error {
			if n > 256 {
				return fmt.Errorf("the PLT has %d entries, more than pushi can number", n)
			}
			code := text[:0]
			add := func(op byte, to uint64) {
				d := int64(to - (plt + uint64(len(code)) + 5))
				code = append(code, probeInsn{op: op, n: d}.encode()...)
			}
			add(opPushm, got+shape.module)
			add(opJmpm, got+shape.resolver)
			for i := range n {
				add(opJmpm, got+shape.header+8*uint64(i))
				code = append(code, probeInsn{op: opPushi, n: int64(i)}.encode()...)
				add(opJmp, plt)
			}
			return nil
		},
	}
}

// Variant II: the segment ends at the thread pointer or, for its alignment, a
// little before it.
func (probeLink) tpOffset(vaddr, size, align uint64) uint64 {
	align = max(align, 1)
	return -(size + (-size-vaddr)&(align-1))
}

func (probeLink) loader() string { return "/lib/ld-musl-probe.so.1" }

func (probeLink) routines(set routineSet, needs routineNeeds) []linkRoutine {
	start := linkRoutine{name: muslEntry, inner: []string{noExit}}
	c := newProbeCode()
	c.label(muslEntry)
	switch set {
	case routinesDefault:
		start.refs, start.fallback = []string{"main", "exit"}, map[string]string{"exit": noExit}
		if needs.noStart {
			start.fallback["main"] = noExit
		}
		if needs.threads {
			c.refer(probeInsn{op: opMovi, a: 1}, rProbe32, 0, refVar, tpGlobalName)
			c.add(probeInsn{op: opWrtp, a: 1})
		}
		c.refer(probeInsn{op: opCall}, rProbePLT32, -4, refCall, "main")
		c.add(probeInsn{op: opMov, a: 1})
		c.refer(probeInsn{op: opCall}, rProbePLT32, -4, refCall, "exit")
		c.label(noExit)
		c.add(probeInsn{op: opSys})
	case routinesMusl:
		start.refs, start.inner = []string{muslStartC}, nil
		c.add(probeInsn{op: opMov, a: 1, b: probeSP})
		if needs.dynamic {
			c.refer(probeInsn{op: opLea, a: 2}, rProbePC32, -4, refVar, "_DYNAMIC")
		} else {
			c.add(probeInsn{op: opMovi8, a: 2})
		}
		c.refer(probeInsn{op: opCall}, rProbePLT32, -4, refCall, muslStartC)
	case routinesHelpers:
		// What a program ends with, and a function that the compiler could call.
		exit, triple := newProbeCode(), newProbeCode()
		exit.label("__probe_exit")
		exit.add(probeInsn{op: opSys})
		triple.label("__probe_triple")
		triple.add(probeInsn{op: opMov, a: 0, b: 1})
		triple.add(probeInsn{op: opAdd, a: 0, b: 1})
		triple.add(probeInsn{op: opAdd, a: 0, b: 1})
		triple.add(probeInsn{op: opRet})
		return []linkRoutine{{name: "__probe_exit", code: exit.result}, {name: "__probe_triple", code: triple.result}}
	default:
		return nil
	}
	start.code = c.result
	return []linkRoutine{start}
}

func (probeLink) repairOption(string, string) (repairMode, bool, error) { return 0, false, nil }
func (probeLink) room([]byte, uint64, []*objFile, repairMode) uint64    { return 0 }
func (probeLink) repair(text []byte, _ uint64, _ []*objFile, _ uint64, _ repairMode) (uint64, error) {
	return uint64(len(text)), nil
}

// ── the assembler ─────────────────────────────────────────────────────────

type probeAsm struct{}

// probeStmt is an instruction that has been read.
type probeStmt struct {
	probeInsn
	pos   int
	bad   *asmError // it is none of the probe
	expr  *asmExpr  // the value of the field, if it has a symbol
	val   asmValue
	rtype uint32
	form  []int
}

// probeOperators are what can stand behind a symbol, by instruction.
var probeOperators = map[byte]struct {
	name  string
	rtype uint32
}{opLdg: {"got", rProbeGOTPC32}, opAddi: {"tpoff", rProbeTPOff32}, opAddtp: {"gottpoff", rProbeGOTTPOff}, opTlsgd: {"tlsgd", rProbeTLSGD}}

func probeRegister(word string) (int, bool) {
	if len(word) == 2 && word[0]|0x20 == 'r' && word[1] >= '0' && word[1] <= '7' {
		return int(word[1] - '0'), true
	}
	return 0, false
}

func (probeAsm) instruction(s *asmScanner, at int, name string) (asmInsn, *asmError) {
	st := &probeStmt{pos: at}
	found := false
	for op, o := range probeOps { // the longest form of the name
		if o.name == name && (!found || probeFormSize[o.form] > probeFormSize[probeOps[st.op].form]) {
			st.op, found = op, true
		}
	}
	if !found {
		// Not an error yet: that there may be no instruction here comes first.
		st.bad = asmErrorf(at, "unknown instruction '%s'", name)
		return st, nil
	}
	first := true
	comma := func() *asmError {
		if !first && !s.accept(',') {
			return s.unexpected()
		}
		first = false
		return nil
	}
	reg := func(to *int) *asmError {
		if err := comma(); err != nil {
			return err
		}
		return st.register(s, to)
	}
	// value reads the field: a number, or a symbol with the operator of the instruction.
	value := func(plain uint32) *asmError {
		if err := comma(); err != nil {
			return err
		}
		at := s.pos
		e, err := s.expression()
		if err != nil {
			return err
		}
		if op, ok := probeOperators[st.op]; ok && s.peek() == '@' {
			s.pos++
			if word := s.rawWord(); word != op.name {
				return asmErrorf(at, "'@%s' cannot stand here", word)
			}
			st.rtype, st.expr = op.rtype, e
			return nil
		} else if plain == 0 && e.op != "" {
			return asmErrorf(at, "a number is expected")
		}
		if st.rtype = plain; e.op == "" {
			st.n = e.n
			return nil
		}
		st.expr = e
		return nil
	}
	var err *asmError
	steps := func(fs ...func() *asmError) {
		for _, f := range fs {
			if err == nil {
				err = f()
			}
		}
	}
	a, b := func() *asmError { return reg(&st.a) }, func() *asmError { return reg(&st.b) }
	number := func() *asmError { return value(0) }
	relative := rProbePC32
	if st.op >= opCall && st.op <= opJnz {
		relative = rProbePLT32
	}
	distance := func() *asmError { return value(relative) }
	form := probeOps[st.op].form
	switch form {
	case pfByte:
		steps(number)
	case pfReg:
		steps(a)
	case pfRegs:
		steps(a, b)
	case pfExt:
		steps(a, b, number)
	case pfImm:
		plain := uint32(0)
		if st.op == opMovi {
			plain = rProbe32
		}
		steps(a, func() *asmError { return value(plain) })
	case pfMem:
		steps(a, comma, func() *asmError {
			if !s.accept('[') {
				return s.unexpected()
			}
			if err := st.register(s, &st.b); err != nil {
				return err
			}
			if s.peek() == '+' || s.peek() == '-' {
				var err *asmError
				if st.n, err = s.constant(); err != nil {
					return err
				}
			}
			if !s.accept(']') {
				return s.unexpected()
			}
			return nil
		})
	case pfRel:
		steps(distance)
	case pfRegRel:
		steps(a, distance)
	}
	steps(s.end)
	// The forms. The length of a movi is settled here: one with a symbol has the
	// long form, and one with a small number the short one.
	st.form = []int{probeFormSize[form]}
	if st.op == opMovi && st.expr == nil && st.n == int64(int8(st.n)) {
		st.op, st.form = opMovi8, []int{3}
	} else if st.op == opJmp || st.op == opJz || st.op == opJnz {
		st.form = []int{st.form[0] - 3, st.form[0]}
	}
	return st, err
}

func (*probeStmt) register(s *asmScanner, to *int) *asmError {
	s.skip()
	at := s.pos
	r, ok := probeRegister(s.rawWord())
	if !ok {
		return asmErrorf(at, "a register is expected")
	}
	*to = r
	return nil
}

func (i *probeStmt) pending() (bool, *asmError) { return i.expr != nil || i.bad != nil, i.bad }

func (i *probeStmt) resolve() *asmError {
	if i.expr == nil {
		return nil
	}
	v, state := i.expr.eval()
	if state != asmEvalDone {
		return asmErrorf(i.pos, "%s", i.expr.problem())
	}
	i.val = v
	return nil
}

func (i *probeStmt) sizes() []int { return i.form }

func (i *probeStmt) encode(size int) ([]byte, []asmFix, *asmError) {
	insn, rtype := i.probeInsn, i.rtype
	if len(i.form) > 1 && size == i.form[0] {
		insn.op, rtype = insn.op+1, rProbePC8
	}
	form := probeOps[insn.op].form
	if form == pfByte && insn.n>>8 != 0 || insn.n != int64(int32(insn.n)) {
		return nil, nil, asmErrorf(i.pos, "%d does not fit", insn.n)
	}
	code := insn.encode()
	if i.expr == nil {
		return code, nil, nil // a distance too, which is from the end
	}
	width := 4
	if rtype == rProbePC8 {
		width = 1
	}
	val := i.val
	if form >= pfRel && rtype != rProbeTPOff32 {
		val.n -= int64(width)
	}
	return code, []asmFix{{"", len(code) - width, rtype, val}}, nil
}

func (probeAsm) predefined() []string { return nil }

func (probeAsm) directives() map[string]asmDirective {
	return map[string]asmDirective{
		".word": integers(2), // as on x86-64
		".insn": func(a *assembler, s *asmScanner) *asmError { // the bytes of an instruction
			a.mark('x')
			for {
				n, err := s.constant()
				if err != nil {
					return err
				}
				a.emit([]byte{byte(n)})
				if !s.accept(',') {
					return s.end()
				}
			}
		},
	}
}

func (probeAsm) dataReloc(size int, pcrel bool) (uint32, bool) {
	r, ok := map[int][2]uint32{8: {rProbe64, rProbePC64}, 4: {rProbe32, rProbePC32}}[size]
	if pcrel {
		return r[1], ok
	}
	return r[0], ok
}

func (probeAsm) relocNamed(name string) (uint32, bool) {
	i := slices.Index(probeRelocNames, strings.TrimPrefix(name, "R_PROBE_"))
	return uint32(max(i, 0)), i >= 0 && strings.HasPrefix(name, "R_PROBE_")
}

func (probeAsm) nops(_ uint64, n int) []byte { return probeNops(n) }

// A call pushes the address where the function returns to: the CFA is above it.
func (probeAsm) cfi() *cfiFacts {
	return &cfiFacts{codeAlign: 1, dataAlign: -8, column: 8, cfaReg: probeSP, cfaOffset: 8, start: []byte{0x80 | 8, 1},
		register: func(_ *asmScanner, word string) (int64, bool) {
			r, ok := probeRegister(word)
			return int64(r), ok
		}}
}

func (probeAsm) operands() asmOperandRules { return probeOperands{} }

// probeOperands: "r" is any register, "a" is r0, "k" a number that a short movi
// has. The modifier "u" writes the number of a register alone,
// and "l", as everywhere, the label of an asm goto.
type probeOperands struct{}

func (probeOperands) constraint(text string, isOutput bool, output func(string) int) (asmConstraint, string) {
	c := asmConstraint{readWrite: strings.Contains(text, "+")}
	if isOutput != strings.ContainsAny(text, "+=") {
		return c, fmt.Sprintf("the constraint \"%s\" is not for this side", text)
	}
	alt := asmAlt{tie: -1}
	for _, ch := range strings.TrimLeft(text, "+=&") {
		switch {
		case ch == 'r':
			alt.reg = true
		case ch == 'a':
			alt.reg, alt.among = true, []int{0}
		case ch == 'm':
			alt.mem = true
		case ch == 'i' || ch == 'k':
			alt.imms += string(ch)
		case ch >= '0' && ch <= '9':
			if alt.tie = output(string(ch)); alt.tie < 0 {
				return c, fmt.Sprintf("the constraint \"%s\" matches no output", text)
			}
		default:
			alt.other = string(ch)
		}
	}
	c.alts = []asmAlt{alt}
	return c, ""
}

func (probeOperands) fits(letter rune, v int64) bool {
	return letter == 'i' || letter == 'k' && v == int64(int8(v))
}

func (probeOperands) text(p asmPlace, modifier byte) (string, bool) {
	switch {
	case p.kind == asmInReg && modifier == 'u':
		return strconv.Itoa(p.reg), true
	case p.kind == asmJump && (modifier == 'l' || modifier == 0):
		return p.sym, true
	case modifier != 0:
		return "", false
	case p.kind == asmInReg:
		return fmt.Sprintf("r%d", p.reg), true
	case p.kind == asmInMemory:
		return fmt.Sprintf("[r%d]", p.reg), true
	case p.kind == asmImmediate:
		return strconv.FormatInt(p.imm, 10), true
	case p.kind == asmSymbolic:
		return fmt.Sprintf("%s%+d", asmName(p.sym), p.imm), true
	}
	return "", false
}

func (probeOperands) register(name string) (int, bool) {
	r, ok := probeRegister(strings.TrimPrefix(name, "%"))
	return r, ok && r != probeSP
}
func (probeOperands) reserved(name string) bool       { return name == "r7" }
func (probeOperands) special() (frame, chain int)     { return probeFP, 5 }
func (probeOperands) bindable(reg int) bool           { return reg < 5 }
func (probeOperands) choice() (general, vector []int) { return []int{3, 2, 1, 4, 0}, nil }
func (probeOperands) preserved(int) bool              { return false }

// ── the front end ─────────────────────────────────────────────────────────

// probeFeatures is what a function is compiled for.
type probeFeatures struct{ turbo bool }

func (f probeFeatures) change(s string) (targetFeatures, []string) {
	switch s {
	case "turbo", "no-turbo":
		return probeFeatures{s == "turbo"}, nil
	}
	return f, []string{fmt.Sprintf("the probe has no '%s'", s)}
}

func (f probeFeatures) macros() string {
	if f.turbo {
		return "#undef __probe_turbo__\n#define __probe_turbo__ 1\n"
	}
	return "#undef __probe_turbo__\n"
}

func (f probeFeatures) text() string { return strconv.FormatBool(f.turbo) }
func (probeFeatures) half() bool     { return false }

var probeOption probeFeatures

type probeFront struct{}

func (probeFront) reset() { probeOption = probeFeatures{} }

func (probeFront) machineOption(_ *options, arg, rest string) error {
	if f, err := probeOption.change(rest); err == nil {
		probeOption = f.(probeFeatures)
		return nil
	}
	return fmt.Errorf("unrecognized command-line option '%s'", arg)
}

func (probeFront) macros() string {
	return "#define __probe__ 1\n#define __CALL_ABI_PROBE 7\n" + probeOption.macros()
}

// A pragma and an attribute of its own.
func (probeFront) pragmas() []string { return []string{"probe"} }
func (probeFront) attributes() map[string][2]int {
	return map[string][2]int{"probe_bank": {1, 2}}
}

func (probeFront) features() targetFeatures { return probeOption }
func (probeFront) headers() (texts, missing map[string]string) {
	return map[string]string{"probeintrin.h": "#define PROBE_TWICE(x) __builtin_probe_twice(x)\n"}, nil
}

func (probeFront) featuresOf(text string) (targetFeatures, bool) {
	turbo, err := strconv.ParseBool(text)
	return probeFeatures{turbo}, err == nil
}

// A function pushes the frame pointer below the address that the call pushed.
func (probeFront) frameRecord() (caller, ret int) { return 0, 8 }

// A va_list is a pointer.
func (probeFront) vaList() (*CType, *StructDef) { return ptrCType(leafCType(TypeVoid)), nil }

// Two limits, unlike those of AAPCS64: every struct is passed by the address of a
// copy, and only one that has no more than 4 bytes is a result by value.
func (probeFront) argByRef(string, map[string]*StructDef) bool { return true }
func (probeFront) resultByRef(tag string, defs map[string]*StructDef) bool {
	size, _, err := layoutOf(structCType(tag), defs)
	return err != nil || size > 4
}

func (probeFront) builtins() targetBuiltins { return probeBuiltins{} }

// probeBuiltins has __builtin_probe_twice and __probe_twice, which add an int to
// itself, and the type __probe_word.
type probeBuiltins struct{}

const (
	probeTwice = "__builtin_probe_twice"
	plainTwice = "__probe_twice"
)

func (probeBuiltins) declare(l *lexer)                { l.typedefs["__probe_word"] = leafCType(TypeShort) }
func (probeBuiltins) vector(string) *vecType          { return nil }
func (probeBuiltins) typeUsed(*lexer, string, *CType) {}
func (probeBuiltins) parsed(*lexer)                   {}

func (probeBuiltins) check(st *symTable, n *Node, errs *[]string) (TypeKind, bool) {
	if n.Name != probeTwice && n.Name != plainTwice {
		return 0, false
	}
	for _, arg := range n.Children {
		checkExpr(arg, st, errs)
	}
	if len(n.Children) != 1 {
		*errs = append(*errs, n.Name+" has one argument")
	}
	n.Type = TypeInt
	return TypeInt, true
}

func (probeBuiltins) gen(g *irGen, n *Node) (IRAddr, bool) {
	if n.Name != probeTwice && n.Name != plainTwice {
		return IRAddr{}, false
	}
	v, t := g.genExpr(n.Children[0]), g.newTemp()
	g.emit(Quad{Op: IRAdd, Dst: t, Src1: v, Src2: v, TypeHint: TypeInt})
	return t, true
}
