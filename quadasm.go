package main

import (
	"fmt"
	"strings"
)

// quadasm.go — a small assembler for the routines that the linker supplies in
// assembler text (quadrt.go). The instructions on general registers are those
// of inline asm (asmtable.go); this adds labels, branches and the few
// instructions on FP registers that a routine needs to take its arguments and
// give its result.

// asmRef is a branch to a symbol outside the text: at is its index in the words.
type asmRef struct {
	at   int
	name string
	link bool // bl, not b
}

// asmBlock is an assembled text.
type asmBlock struct {
	words []uint32
	refs  []asmRef
}

// emit appends the block to the code of cb.
func (b *asmBlock) emit(cb *codeBuilder) {
	next := 0
	for i, w := range b.words {
		if next < len(b.refs) && b.refs[next].at == i {
			if ref := b.refs[next]; ref.link {
				cb.emitBL(ref.name)
			} else {
				cb.emitB(ref.name)
			}
			next++
			continue
		}
		cb.emit(w)
	}
}

// asmFixup is a branch to a label of the text, whose distance in words goes
// into the bits from shift on, bits wide.
type asmFixup struct {
	at, shift, bits int
	label           string
}

// assemble translates text, one instruction or label to a line. Labels begin
// with ".L"; a branch, not a conditional one, to any other name is one to a symbol. An error in the
// text, which is part of this program, is a panic.
func assemble(text string) *asmBlock {
	out := &asmBlock{}
	labels := map[string]int{}
	var fixups []asmFixup
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fail := func(why any) { panic(fmt.Sprintf("assemble: %q: %v", line, why)) }
		if label, ok := strings.CutSuffix(line, ":"); ok {
			if _, twice := labels[label]; twice || !strings.HasPrefix(label, ".L") {
				fail("bad label")
			}
			labels[label] = len(out.words)
			continue
		}
		name, rest, _ := strings.Cut(line, " ")
		ops := strings.Split(strings.ReplaceAll(rest, " ", ""), ",")
		at := len(out.words)
		register := func(i int) asmOpnd {
			r, ok := asmRegister(ops[i])
			if !ok {
				fail("operand " + ops[i])
			}
			return r
		}
		branch := func(word uint32, target string, shift, bits int) {
			switch {
			case strings.HasPrefix(target, ".L"):
				fixups = append(fixups, asmFixup{at, shift, bits, target})
			case bits != 26:
				fail("a conditional branch to a symbol")
			default:
				out.refs = append(out.refs, asmRef{at, target, name == "bl"})
			}
			out.words = append(out.words, word)
		}
		cond, conditional := strings.CutPrefix(name, "b.")
		switch {
		case name == "b":
			branch(0x14000000, ops[0], 0, 26)
		case name == "bl":
			branch(0x94000000, ops[0], 0, 26)
		case conditional:
			c, ok := asmConds[cond]
			if !ok {
				fail("condition")
			}
			branch(0x54000000|uint32(c), ops[0], 5, 19)
		case name == "cbz" || name == "cbnz":
			r := register(0)
			word := 0x34000000 | reg(r.reg)
			if name == "cbnz" {
				word |= 1 << 24
			}
			if r.wide {
				word |= 1 << 31
			}
			branch(word, ops[1], 5, 19)
		case name == "tbz" || name == "tbnz":
			bit, ok := asmNumber(strings.TrimPrefix(ops[1], "#"))
			if !ok || bit > 63 {
				fail("bit")
			}
			word := 0x36000000 | reg(register(0).reg) | uint32(bit>>5)<<31 | uint32(bit&31)<<19
			if name == "tbnz" {
				word |= 1 << 24
			}
			branch(word, ops[2], 5, 14)
		case line == "ret":
			out.words = append(out.words, encRET())
		case name == "msr":
			sys := map[string]int{"fpcr": sysFPCR, "fpsr": sysFPSR}[ops[0]]
			if sys == 0 {
				fail("system register")
			}
			out.words = append(out.words, encMSR(sys, register(1).reg))
		default:
			if word, ok := assembleFP(name, ops); ok {
				out.words = append(out.words, word)
				break
			}
			insts, err := parseAsmText(line)
			if err != nil {
				fail(err)
			}
			word, err := encodeAsm(insts[0])
			if err != nil {
				fail(err)
			}
			out.words = append(out.words, word)
		}
	}
	for _, f := range fixups {
		target, ok := labels[f.label]
		if !ok {
			panic("assemble: no label " + f.label)
		}
		out.words[f.at] |= sfield("branch offset", target-f.at, 1, f.bits) << f.shift
	}
	return out
}

// assembleFP encodes the instructions on FP registers; ok is false for every
// other one.
func assembleFP(name string, ops []string) (word uint32, ok bool) {
	number := func(op, before, after string) (int, bool) {
		n, front := strings.CutPrefix(op, before)
		n, back := strings.CutSuffix(n, after)
		v, isNumber := asmNumber(n)
		return int(v), front && back && isNumber && v < 32
	}
	switch name {
	case "fmov", "umov":
		for _, form := range []struct {
			name, before, after string // of the FP register
			from                uint32 // general register, FP register
			to                  uint32 // FP register, general register; 0: none
		}{
			{"fmov", "d", "", 0x9E660000, 0x9E670000},
			{"fmov", "s", "", 0x1E260000, 0x1E270000},
			{"fmov", "v", ".d[1]", 0x9EAE0000, 0x9EAF0000},
			{"umov", "v", ".h[0]", 0x0E023C00, 0},
		} {
			if name != form.name || len(ops) != 2 {
				continue
			}
			if v, isFP := number(ops[1], form.before, form.after); isFP {
				if r, isReg := asmRegister(ops[0]); isReg {
					return form.from | reg(v)<<5 | reg(r.reg), true
				}
			}
			if v, isFP := number(ops[0], form.before, form.after); isFP && form.to != 0 {
				if r, isReg := asmRegister(ops[1]); isReg {
					return form.to | reg(r.reg)<<5 | reg(v), true
				}
			}
		}
	case "ldr", "str":
		q, isQ := number(ops[0], "q", "")
		if !isQ || len(ops) < 2 || ops[1] != "[sp" && ops[1] != "[sp]" {
			return 0, false
		}
		off := int64(0)
		if len(ops) == 3 {
			if off, ok = asmNumber(strings.TrimSuffix(strings.TrimPrefix(ops[2], "#"), "]")); !ok {
				return 0, false
			}
		}
		if name == "ldr" {
			return encLDRQuoff(q, regSP, int(off)), true
		}
		return encSTRQuoff(q, regSP, int(off)), true
	}
	return 0, false
}
