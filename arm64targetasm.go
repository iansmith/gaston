// arm64targetasm.go — the assembler of AArch64 as target.go wants it (asmArch),
// in terms of the code that there is.
package main

import (
	"debug/elf"
	"encoding/binary"
	"strings"
)

type arm64Asm struct{}

var arm64Syntax = asmSyntax{
	slashes: true,
	options: []string{"--64", "-EL", "-mabi=lp64", "-mlittle-endian", "-march=", "-mcpu="}, // it has all instructions
}

// arm64Insn is an instruction of asmtable.go.
type arm64Insn struct {
	asmInst
	read []asmOpnd // the operands without what resolve has found
}

// instruction reads an instruction, or "alias .req register", which is none.
func (arm64Asm) instruction(s *asmScanner, at int, name string) (asmInsn, *asmError) {
	if name[0] == '{' {
		s.pos = at
		return nil, s.unexpected()
	}
	if strings.HasPrefix(strings.ToLower(s.src[s.pos:]), ".req") {
		alias := (&asmScanner{src: s.src, pos: at}).rawWord()
		s.rawWord()
		return nil, s.asm.req(s, alias)
	}
	if s.forMacOS() {
		if done, err := s.asm.vectorsUnsaid(s, at, name); done {
			return nil, err
		}
	}
	inst, err := s.instruction(at, name)
	if err != nil {
		if asmTable()[name] == nil {
			err = asmErrorf(at, "unknown instruction '%s'", name)
		}
		return nil, err
	}
	if err := s.asm.poolOperand(&inst); err != nil {
		return nil, err
	}
	return &arm64Insn{inst, inst.ops}, nil
}

// resolve can be called again when the places of symbols have changed.
func (i *arm64Insn) resolve() *asmError {
	i.ops = i.read
	return i.asmInst.resolve()
}

func (i *arm64Insn) pending() (bool, *asmError) {
	pending := i.asmInst.pending()
	if pending && asmTable()[i.name] == nil {
		return true, asmErrorf(i.pos, "unknown instruction '%s'", i.name)
	}
	return pending, nil
}

var arm64Sizes = []int{4}

func (*arm64Insn) sizes() []int { return arm64Sizes }

func (i *arm64Insn) encode(int) ([]byte, []asmFix, *asmError) {
	word, fix, err := encodeAsm(i.asmInst)
	if err != nil {
		return nil, nil, err
	}
	code := binary.LittleEndian.AppendUint32(nil, word)
	if fix == nil {
		return code, nil, nil
	}
	return code, []asmFix{{fix.rel, 0, fix.typ, fix.val}}, nil
}

func (arm64Asm) predefined() []string {
	return []string{"__ARM_NEON", "__ARM_FEATURE_CLZ", "__ARM_FEATURE_FMA", "__ARM_FEATURE_IDIV", "__ARM_FEATURE_NUMERIC_MAXMIN", "__AARCH64_CMODEL_SMALL__"}
}

func (arm64Asm) directives() map[string]asmDirective { return arm64Directives }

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

// asmNops is n bytes from an address on: zeros up to a multiple of 4, then NOPs.
func asmNops(from uint64, n int) []byte {
	out := make([]byte, n)
	for i := int(-from & 3); i+4 <= n; i += 4 {
		binary.LittleEndian.PutUint32(out[i:], encNOP())
	}
	return out
}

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
