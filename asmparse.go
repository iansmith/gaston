package main

import (
	"slices"
	"strconv"
	"strings"
)

// asmparse.go — AArch64 assembler text, as the GNU assembler reads it: a source
// is split into statements, and an instruction into its mnemonic and operands.
// Which operands an instruction takes is in asmtable.go, what a statement does
// in asmfile.go.

// asmInst is one instruction. Names and registers are in lower case.
type asmInst struct {
	pos  int // of the mnemonic
	name string
	ops  []asmOpnd
}

type asmOpndKind int

const (
	opndReg     asmOpndKind = iota // x0, w0, sp, wsp, xzr, wzr
	opndImm                        // #n or n, and with symbols: #:lo12:x, label
	opndMem                        // [base], [base, #n], [base, index, ext #n], with "!"
	opndShift                      // lsl #n, uxtw, sxtw #n
	opndName                       // a word: eq, ish, cntvct_el0
	opndFP                         // b0, h0, s0, d0, q0: name is the letter
	opndVec                        // v0.4s, v0.s[1]: name is the arrangement
	opndList                       // {v0.4s-v3.4s}, {v0.s}[1]
	opndFloat                      // #1.5
	opndLiteral                    // =x
)

type asmOpnd struct {
	pos  int
	kind asmOpndKind

	reg  int  // the register, the base of opndMem, the first of opndList: 0 to 31
	wide bool // opndReg: 64 bits
	sp   bool // opndReg, base of opndMem: number 31 is the stack pointer, not zero

	imm    int64  // opndImm, the offset of opndMem, the amount of opndShift
	hasImm bool   // opndMem, opndShift: the amount is written
	name   string // opndShift, opndName, opndFP, opndVec, opndList
	fp     float64

	expr *asmExpr // opndImm, opndMem, opndShift, opndLiteral: imm is not known yet
	rel  string   // the relocation operator before expr
	val  asmValue // of expr, once known

	count   int // opndList: how many registers
	lane    int // opndVec, opndList: the index
	hasLane bool

	index *asmOpnd // opndMem: the index register
	ext   *asmOpnd // opndMem: its shift
	pre   bool     // opndMem: "!"
}

// pending reports whether an operand has a value that is not known yet.
func (inst *asmInst) pending() bool {
	return slices.ContainsFunc(inst.ops, func(op asmOpnd) bool { return op.expr != nil })
}

// resolve gives the operands their values. Those that are numbers become plain
// immediates.
func (inst *asmInst) resolve() *asmError {
	// A symbolic operand can be evaluated again in place. Only converting
	// an expression to a plain immediate discards its original expression,
	// which another layout pass would need.
	copied := false
	for i := range inst.ops {
		op := &inst.ops[i]
		if op.expr == nil {
			continue
		}
		v, state := op.expr.eval()
		if state != asmEvalDone {
			return asmErrorf(op.pos, "%s", op.expr.problem())
		}
		op.val = v
		if v.isNumber() && op.rel == "" {
			if !copied {
				inst.ops = slices.Clone(inst.ops)
				copied = true
				op = &inst.ops[i]
			}
			op.imm, op.expr = v.n, nil
		}
	}
	return nil
}

// ── instructions ────────────────────────────────────────────────────────────

// instruction reads the operands of the instruction name.
func (s *asmScanner) instruction(at int, name string) (asmInst, *asmError) {
	inst := asmInst{pos: at, name: name}
	if s.peek() == 0 {
		return inst, nil
	}
	for {
		op, err := s.operand(asmOperandForms()[asmOperandAt{name, len(inst.ops)}])
		if err != nil {
			return inst, err
		}
		inst.ops = append(inst.ops, op)
		if s.peek() == 0 {
			return inst, nil
		}
		if !s.accept(',') {
			return inst, s.unexpected()
		}
	}
}

// operand reads an operand. forms says what the instruction can have there.
func (s *asmScanner) operand(forms asmFormSet) (asmOpnd, *asmError) {
	c := s.peek()
	op := asmOpnd{pos: s.pos}
	switch {
	case c == '[':
		return s.memory()
	case c == '{':
		return s.list()
	case c == '=' && s.asm != nil:
		s.pos++
		op.kind = opndLiteral
		s.accept('#')
		var err *asmError
		at := s.pos
		if op.expr, err = s.expression(); err != nil {
			// A number of more than 64 bits, for a Q register.
			s.pos = at
			if c := s.peek(); c >= '0' && c <= '9' {
				if b, err := s.wideNumber(128); err == nil {
					op.expr, op.name = nil, string(b)
					return op, nil
				}
			}
		}
		return op, err
	case c == '#' || c == ':' || c == '(' || c == '-' || c == '+' || c == '~' || c == '\'' || c == '"' || c >= '0' && c <= '9':
		return s.value()
	case !isAsmWord(c):
		return op, s.unexpected()
	}
	raw := s.rawWord()
	word := strings.ToLower(raw)
	if s.forMacOS() && s.pos < len(s.src) && s.src[s.pos] == '@' {
		// A word with an operator of macOS behind it is a symbol, whatever
		// its name is: x0@PAGEOFF is of a symbol x0.
		s.pos = op.pos
		return s.value()
	}
	if forms&asmFormLabel == 0 {
		if reg, ok := s.register(raw); ok {
			reg.pos = op.pos
			if s.pos < len(s.src) && s.src[s.pos] == '[' && reg.kind == opndVec {
				err := s.laneOf(&reg)
				return reg, err
			}
			return reg, nil
		}
	}
	if asmShifts[word] {
		op.kind, op.name = opndShift, word
		if c := s.peek(); c != 0 && c != ',' && c != ']' {
			v, err := s.value()
			if err == nil && v.kind != opndImm || v.rel != "" {
				err = asmErrorf(op.pos, "a number is expected after '%s'", word)
			}
			op.hasImm, op.imm, op.expr = true, v.imm, v.expr
			return op, err
		}
		return op, nil
	}
	if s.asm == nil || forms&asmFormName != 0 {
		op.kind, op.name = opndName, word
		return op, nil
	}
	s.pos = op.pos
	return s.value()
}

// value reads an immediate operand, with or without "#": a number, an
// expression with symbols, or either after a relocation operator.
func (s *asmScanner) value() (asmOpnd, *asmError) {
	op := asmOpnd{pos: s.pos, kind: opndImm}
	s.accept('#')
	s.skip()
	at := s.pos
	if f, ok := s.float(); ok {
		op.kind, op.fp = opndFloat, f
		return op, nil
	}
	if s.accept(':') {
		op.rel = s.word()
		if !s.accept(':') {
			return op, s.unexpected()
		}
		if asmRelocOperators[op.rel] == nil {
			return op, asmErrorf(at, "unknown relocation operator ':%s:'", op.rel)
		}
		if s.forMacOS() {
			how := asmELFOperators[op.rel]
			if how == "" {
				how = "name@PAGE and name@PAGEOFF, or name@GOTPAGE and name@GOTPAGEOFF"
			}
			return op, asmErrorf(at, "':%s:' is how ELF takes an address; for macOS it is written %s", op.rel, how)
		}
	}
	e, err := s.expression()
	if err != nil {
		return op, err
	}
	if s.mod != "" {
		if asmMacOperators[s.mod] == nil {
			return op, asmErrorf(s.modAt, "'%s' cannot stand here", asmRelName(s.mod))
		}
		op.rel, s.mod = s.mod, ""
	}
	if e.op == "" && op.rel == "" {
		op.imm = e.n
	} else {
		op.expr = e
	}
	return op, nil
}

// float reads a number with a point or an exponent, if one follows.
func (s *asmScanner) float() (float64, bool) {
	i := s.pos
	if i < len(s.src) && (s.src[i] == '-' || s.src[i] == '+') {
		i++
	}
	digits, point := 0, false
	for ; i < len(s.src); i++ {
		c := s.src[i]
		if c >= '0' && c <= '9' {
			digits++
		} else if c == '.' && !point {
			point = true
		} else {
			break
		}
	}
	if digits == 0 {
		return 0, false
	}
	exponent := false
	if i+1 < len(s.src) && s.src[i]|0x20 == 'e' {
		j := i + 1
		if s.src[j] == '-' || s.src[j] == '+' {
			j++
		}
		for j < len(s.src) && s.src[j] >= '0' && s.src[j] <= '9' {
			j, exponent = j+1, true
		}
		if exponent {
			i = j
		}
	}
	if !point && !exponent || i < len(s.src) && isAsmWord(s.src[i]) {
		return 0, false
	}
	f, err := strconv.ParseFloat(s.src[s.pos:i], 64)
	if err != nil {
		return 0, false
	}
	s.pos = i
	return f, true
}

// laneOf reads the index of a vector element.
func (s *asmScanner) laneOf(op *asmOpnd) *asmError {
	s.pos++
	at := s.pos
	s.accept('#')
	n, err := s.constant()
	if err != nil {
		return err
	}
	if n < 0 || n > 15 {
		return asmErrorf(at, "there is no element %d", n)
	}
	op.lane, op.hasLane = int(n), true
	if !s.accept(']') {
		return s.unexpected()
	}
	return nil
}

// list reads a list of vector registers.
func (s *asmScanner) list() (asmOpnd, *asmError) {
	op := asmOpnd{pos: s.pos, kind: opndList}
	s.pos++
	for {
		at := s.pos
		v, ok := s.register(s.rawWord())
		if !ok || v.kind != opndVec {
			return op, asmErrorf(at, "a vector register is expected")
		}
		if op.count == 0 {
			op.reg, op.name = v.reg, v.name
		}
		if v.name != op.name || v.reg != (op.reg+op.count)%32 {
			return op, asmErrorf(at, "the registers of a list follow each other and have one type")
		}
		op.count++
		if s.accept('-') {
			at := s.pos
			last, ok := s.register(s.rawWord())
			if !ok || last.kind != opndVec || last.name != op.name || op.count != 1 {
				return op, asmErrorf(at, "a vector register is expected")
			}
			op.count = (last.reg-op.reg+32)%32 + 1
		}
		if s.accept('}') {
			break
		}
		if !s.accept(',') {
			return op, s.unexpected()
		}
	}
	if op.count > 4 {
		return op, asmErrorf(op.pos, "a list has at most 4 registers")
	}
	if s.peek() == '[' {
		return op, s.laneOf(&op)
	}
	return op, nil
}

// memory reads an operand in brackets.
func (s *asmScanner) memory() (asmOpnd, *asmError) {
	op := asmOpnd{pos: s.pos, kind: opndMem}
	s.pos++
	at := s.pos
	base, ok := s.register(s.rawWord())
	if !ok || base.kind != opndReg || !base.wide {
		return op, asmErrorf(at, "the base of an address is a 64-bit register")
	}
	op.reg, op.sp = base.reg, base.sp
	if s.accept(',') {
		next, err := s.operand(0)
		switch {
		case err != nil:
			return op, err
		case next.kind == opndImm:
			op.imm, op.hasImm, op.expr, op.rel = next.imm, true, next.expr, next.rel
		case next.kind == opndReg:
			op.index = &next
			if s.accept(',') {
				ext, err := s.operand(0)
				if err != nil {
					return op, err
				}
				if ext.kind != opndShift || ext.expr != nil {
					return op, asmErrorf(ext.pos, "a shift or an extension is expected")
				}
				op.ext = &ext
			}
		default:
			return op, asmErrorf(next.pos, "an offset or an index register is expected")
		}
	}
	if !s.accept(']') {
		return op, s.unexpected()
	}
	op.pre = s.accept('!')
	return op, nil
}

// register returns the register that a word denotes, by its name or by one that
// .req gave it.
func (s *asmScanner) register(word string) (asmOpnd, bool) {
	name, arrangement, dotted := strings.Cut(word, ".")
	if s.asm != nil {
		if to, ok := s.asm.aliases[name]; ok {
			name = to
		} else if to, ok := s.asm.aliases[word]; ok {
			name, dotted = to, false
		}
	}
	name = strings.ToLower(name)
	if name2, arr, ok := strings.Cut(name, "."); ok && !dotted { // an alias of v0.4s
		name, arrangement, dotted = name2, arr, true
	}
	if !dotted {
		if op, ok := asmRegister(name); ok {
			return op, true
		}
	}
	if len(name) < 2 || strings.IndexByte("bhsdqv", name[0]) < 0 {
		return asmOpnd{}, false
	}
	n, ok := asmRegNumber(name[1:])
	if !ok || n > 31 || dotted != (name[0] == 'v') {
		return asmOpnd{}, false
	}
	if dotted {
		arrangement = strings.ToLower(arrangement)
		return asmOpnd{kind: opndVec, reg: n, name: arrangement}, asmArrangements[arrangement]
	}
	return asmOpnd{kind: opndFP, reg: n, name: name[:1]}, true
}

var asmArrangements = map[string]bool{
	"8b": true, "16b": true, "2h": true, "4h": true, "8h": true, "2s": true, "4s": true, "1d": true, "2d": true, "1q": true,
	"4b": true, "b": true, "h": true, "s": true, "d": true, "q": true,
}

// asmRegNumber reads the number of a register: no sign and no zero before it.
func asmRegNumber(digits string) (int, bool) {
	if digits == "" || len(digits) > 2 || digits[0] == '0' && len(digits) > 1 {
		return 0, false
	}
	n := 0
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// asmShifts are the words that shift or extend a register operand.
var asmShifts = map[string]bool{
	"lsl": true, "lsr": true, "asr": true, "ror": true,
	"uxtb": true, "uxth": true, "uxtw": true, "uxtx": true,
	"sxtb": true, "sxth": true, "sxtw": true, "sxtx": true, "msl": true,
}

// asmRegister returns the general register that name denotes.
func asmRegister(name string) (asmOpnd, bool) {
	op := asmOpnd{kind: opndReg, wide: true}
	switch name {
	case "sp":
		op.reg, op.sp = 31, true
	case "wsp":
		op.reg, op.sp, op.wide = 31, true, false
	case "xzr":
		op.reg = 31
	case "wzr":
		op.reg, op.wide = 31, false
	case "lr":
		op.reg = 30
	case "fp":
		op.reg = 29
	case "ip0":
		op.reg = 16
	case "ip1":
		op.reg = 17
	default:
		if name == "" || name[0] != 'x' && name[0] != 'w' {
			return op, false
		}
		n, ok := asmRegNumber(name[1:])
		op.reg, op.wide = n, name[0] == 'x'
		return op, ok && n <= 30
	}
	return op, true
}
