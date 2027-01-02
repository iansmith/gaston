// arm64operands.go — what an asm statement of C may ask for on arm64:
// constraint letters, operand modifiers and registers.
package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type arm64Operands struct{}

// fits reports whether v satisfies the constraint letter.
func (arm64Operands) fits(letter rune, v int64) bool {
	add := func(v int64) bool { return v&^0xFFF == 0 || v&^0xFFF000 == 0 }
	mov := func(wide bool) bool {
		_, err := asmRow{enc: movImm}.encode(asmArgs{ops: []asmOpnd{{}, {imm: v}}, wide: wide})
		return err == nil
	}
	switch letter {
	case 'i', 'n':
		return true
	case 'I':
		return add(v)
	case 'J':
		return v <= 0 && add(-v)
	case 'K':
		_, ok := bitmask(v, 32)
		return ok
	case 'L':
		_, ok := bitmask(v, 64)
		return ok
	case 'M':
		return mov(false)
	case 'N':
		return mov(true)
	case 'Z':
		return v == 0
	}
	return false
}

// asmModifiers are the operand modifiers.
const asmModifiers = "lxwcabhsdq"

// text writes the operand in place p as the instruction has it.
func (arm64Operands) text(p asmPlace, modifier byte) (string, bool) {
	narrow := modifier == 'w'
	switch {
	case modifier != 0 && strings.IndexByte(asmModifiers, modifier) < 0:
		return "", false
	case p.kind == asmJump && (modifier == 0 || strings.IndexByte("lxwca", modifier) >= 0):
		return p.sym, true
	case p.kind == asmJump || modifier == 'l':
		return "", false
	case p.kind == asmInMemory && modifier == 0:
		return fmt.Sprintf("[x%d]", p.reg), true
	case p.kind == asmImmediate && p.imm == 0 && narrow:
		return "wzr", true
	case p.kind == asmImmediate && p.imm == 0 && modifier == 'x':
		return "xzr", true
	case p.kind == asmSymbolic && (modifier == 0 || modifier == 'c' || modifier == 'a'):
		if p.imm != 0 {
			return fmt.Sprintf("%s%+d", asmName(p.sym), p.imm), true
		}
		return asmName(p.sym), true
	case p.kind == asmSymbolic:
		return "", false
	case p.kind == asmImmediate:
		return strconv.FormatInt(p.imm, 10), true
	case p.kind == asmInVec && modifier == 0:
		return fmt.Sprintf("v%d", p.reg), true
	case p.kind == asmInVec && strings.IndexByte("bhsdq", modifier) >= 0:
		return fmt.Sprintf("%c%d", modifier, p.reg), true
	case p.kind == asmInReg && narrow:
		return fmt.Sprintf("w%d", p.reg), true
	case p.kind == asmInReg && modifier == 'a':
		return fmt.Sprintf("[x%d]", p.reg), true
	case p.kind == asmInReg && (modifier == 0 || modifier == 'x'):
		return fmt.Sprintf("x%d", p.reg), true
	}
	return "", false
}

// asmRegs are the registers for operands, in the order they are given: first
// those that a function may change, but X9 to X11, X16 and X17, which the code
// that loads and stores the operands uses, and X18, which is the platform's.
// The others are saved around the statement.
var asmRegs = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 12, 13, 14, 15, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28}

// asmVecs are the SIMD&FP registers for operands, first those that no
// instruction with an element is short of.
var asmVecs = []int{16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 0, 1, 2, 3, 4, 5, 6, 7}

// register is the number of the register that a variable is bound to.
func (arm64Operands) register(name string) (int, bool) {
	name = strings.TrimPrefix(name, "%")
	if reg, ok := asmRegister(name); ok {
		return reg.reg, reg.reg != 31
	}
	return vecRegister(name)
}

func (arm64Operands) reserved(name string) bool {
	reg, ok := asmRegister(name)
	return ok && reg.reg == 31
}

func (arm64Operands) special() (frame, chain int) { return regFP, platformReg }

func (arm64Operands) bindable(reg int) bool {
	return slices.Contains(asmRegs, reg) || reg == platformReg || reg == regLR
}

func (arm64Operands) choice() (general, vector []int) { return asmRegs, asmVecs }

func (arm64Operands) preserved(reg int) bool { return calleeSaved(reg) }

// platformReg is X18, the platform's register, which the generated code neither
// uses nor changes.
const platformReg = 18

// vecRegister is the number of a SIMD&FP register, named in any width.
func vecRegister(name string) (int, bool) {
	if len(name) > 1 && strings.IndexByte("vqdshb", name[0]) >= 0 {
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 0 && n < 32 && strconv.Itoa(n) == name[1:] {
			return vectorBase + n, true
		}
	}
	return 0, false
}

// calleeSaved reports whether a function keeps the register for its caller: of
// V8 to V15 the lower halves.
func calleeSaved(reg int) bool {
	return reg >= 19 && reg <= 28 || reg >= vectorBase+8 && reg <= vectorBase+15
}

// constraintLetter adds the places allowed by one machine letter.
func (arm64Operands) constraintLetter(a *asmAlt, ch byte) {
	switch {
	case ch == 'w':
		a.vec = 32
	case ch == 'x':
		a.vec = 16
	case ch == 'y':
		a.vec = 8
	case ch == 'X':
		a.reg, a.vec, a.mem, a.imms = true, 32, true, a.imms+"iS"
	case ch == 'S' || ch == 's':
		a.imms += "S"
	case ch == 'Q':
		a.mem = true
	case ch == 'Z': // zero, as xzr or wzr
		a.imms += "Z"
		a.inReg, a.regAs = 'Z', "xw"
	case strings.IndexByte("IJKLMN", ch) >= 0:
		a.imms += string(ch)
	default:
		a.other = string(ch)
	}
}
