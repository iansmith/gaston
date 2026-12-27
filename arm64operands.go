// arm64operands.go — what an asm statement of C may ask for on arm64:
// constraint letters, operand modifiers and registers.
package main

import (
	"fmt"
	"strconv"
	"strings"
)

// asmImmediateFits reports whether v satisfies the constraint letter.
func asmImmediateFits(letter rune, v int64) bool {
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
func (p asmPlace) text(modifier byte) (string, bool) {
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

// boundRegister is the number of the register that a variable is bound to.
func boundRegister(name string) (int, bool) {
	name = strings.TrimPrefix(name, "%")
	if reg, ok := asmRegister(name); ok {
		return reg.reg, reg.reg != 31
	}
	return vecRegister(name)
}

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

func parseConstraint(text string, isOutput bool, output func(name string) int) (c asmConstraint, err string) {
	rest := text
	if isOutput {
		switch {
		case strings.Contains(rest, "+"):
			c.readWrite = true
		case !strings.Contains(rest, "="):
			return c, fmt.Sprintf("asm output constraint \"%s\" lacks '='", text)
		}
	} else if strings.ContainsAny(rest, "=+&") {
		return c, fmt.Sprintf("asm input operand has output constraint \"%s\"", text)
	}
	for _, alt := range strings.Split(rest, ",") {
		a := asmAlt{tie: -1}
		for i := 0; i < len(alt); i++ {
			switch ch := alt[i]; {
			case strings.IndexByte("=+&%?!^ ", ch) >= 0: // not about the place
			case ch == '*': // about the choice of registers
				i++
			case ch == 'r':
				a.reg = true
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
			case ch == 'g':
				a.reg, a.mem, a.imms = true, true, a.imms+"i"
			case strings.IndexByte("moVQ", ch) >= 0:
				a.mem = true
			case ch == 'Z': // zero, as xzr or wzr
				a.imms += "Z"
				a.inReg, a.regAs = 'Z', "xw"
			case strings.IndexByte("inIJKLMN", ch) >= 0:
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
					return c, fmt.Sprintf("invalid asm constraint \"%s\"", text)
				}
				if a.tie = output(alt[i:end]); a.tie < 0 {
					return c, fmt.Sprintf("asm input constraint \"%s\" matches no write-only output operand", text)
				}
				i = end - 1
			default:
				a.other = string(ch)
			}
		}
		c.alts = append(c.alts, a)
	}
	return c, ""
}
