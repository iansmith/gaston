// arm64targetasm.go — the assembler of AArch64 as target.go wants it (asmArch),
// in terms of the code that there is.
package main

import (
	"debug/elf"
	"encoding/binary"
	"slices"
)

type arm64Asm struct{}

// arm64Insn is an instruction of asmtable.go.
type arm64Insn struct{ asmInst }

func (arm64Asm) instruction(s *asmScanner, at int, name string) (asmInsn, *asmError) {
	inst, err := s.instruction(at, name)
	return &arm64Insn{inst}, err
}

func (i *arm64Insn) pending() (bool, *asmError) {
	pending := i.asmInst.pending()
	if pending && asmTable()[i.name] == nil {
		return true, asmErrorf(i.pos, "unknown instruction '%s'", i.name)
	}
	return pending, nil
}

func (*arm64Insn) sizes() []int { return []int{4} }

func (i *arm64Insn) encode(int) ([]byte, []asmFix, *asmError) {
	word, fix, err := encodeAsm(i.asmInst)
	if err != nil {
		return nil, nil, err
	}
	code := binary.LittleEndian.AppendUint32(nil, word)
	if fix == nil {
		return code, nil, nil
	}
	return code, []asmFix{{0, fix.typ, fix.val}}, nil
}

// arm64Directives are those of asmdirective.go and asmcfi.go that another
// target does not have, or has in its own way.
var arm64Directives = []string{
	".word", ".xword", ".inst", ".ltorg", ".pool", ".unreq", ".arch", ".cpu", ".arch_extension", ".variant_pcs",
	".tlsdesccall", ".tlsdescldr", ".tlsdescadd", ".cfi_negate_ra_state", ".cfi_b_key_frame",
}

func (arm64Asm) directives() map[string]asmDirective {
	m := map[string]asmDirective{}
	for _, name := range arm64Directives {
		m[name] = asmDirectives[name]
	}
	return m
}

func (arm64Asm) dataReloc(size int, pcrel bool) (uint32, bool) {
	types := map[int]elf.R_AARCH64{2: elf.R_AARCH64_ABS16, 4: elf.R_AARCH64_ABS32, 8: elf.R_AARCH64_ABS64}
	if pcrel {
		types = map[int]elf.R_AARCH64{2: elf.R_AARCH64_PREL16, 4: elf.R_AARCH64_PREL32, 8: elf.R_AARCH64_PREL64}
	}
	typ, ok := types[size]
	return uint32(typ), ok
}

func (arm64Asm) relocNamed(name string) (uint32, bool) {
	for t := elf.R_AARCH64(1); t < 1100; t++ {
		if t.String() == name {
			return uint32(t), true
		}
	}
	return 0, name == "R_AARCH64_NONE"
}

func (arm64Asm) nops(from uint64, n int) []byte { return asmNops(from, n) }

var arm64CFI = cfiFacts{
	codeAlign: 4, dataAlign: -8, column: 30, cfaReg: 31,
	register: func(s *asmScanner, word string) (int64, bool) {
		if r, ok := s.register(word); !ok {
			return 0, false
		} else if r.kind == opndReg {
			return int64(r.reg), true
		} else {
			return int64(64 + r.reg), true
		}
	},
}

func (arm64Asm) cfi() *cfiFacts { return &arm64CFI }

func (arm64Asm) operands() asmOperandRules { return arm64Operands{} }

type arm64Operands struct{}

func (arm64Operands) constraint(text string, isOutput bool, output func(string) int) (asmConstraint, string) {
	return parseConstraint(text, isOutput, output)
}
func (arm64Operands) fits(letter rune, v int64) bool { return asmImmediateFits(letter, v) }
func (arm64Operands) text(p asmPlace, modifier byte) (string, bool) {
	return p.text(modifier)
}
func (arm64Operands) register(name string) (int, bool) { return boundRegister(name) }
func (arm64Operands) bindable(reg int) bool {
	return slices.Contains(asmRegs, reg) || reg == 18 || reg == 30
}
func (arm64Operands) choice() (general, vector []int) { return asmRegs, asmVecs }
func (arm64Operands) preserved(reg int) bool          { return calleeSaved(reg) }
