// arm64asmdirective.go — statements that only the assembler of AArch64 has: its
// directives, .req and the operand =value.
package main

import (
	"debug/elf"
	"encoding/binary"
	"strings"
)

// arm64Directives are those that another target does not have, or has in its
// own way.
var arm64Directives = map[string]asmDirective{
	".word": integers(4), ".xword": integers(8), ".inst": (*assembler).directiveInst,
	".ltorg": (*assembler).directivePool, ".pool": (*assembler).directivePool,
	".tlsdesccall": relocating(elfR(elf.R_AARCH64_TLSDESC_CALL)), ".tlsdescldr": relocating(elfR(elf.R_AARCH64_TLSDESC_LDR)),
	".tlsdescadd": relocating(elfR(elf.R_AARCH64_TLSDESC_ADD)),
	".arch":       archDirective("architecture", asmArchitectures), ".cpu": archDirective("cpu", asmCPUs), ".arch_extension": extensionDirective,
	".cfi_negate_ra_state": cfiSimple(func(fr *asmFrame) []byte { return []byte{cfaWindowSave} }),
	".cfi_b_key_frame":     cfiSimple(func(fr *asmFrame) []byte { fr.letters = "B"; return nil }),
	".variant_pcs": func(a *assembler, s *asmScanner) *asmError {
		name, err := s.symbolName()
		if err != nil {
			return err
		}
		a.symbol(name).other |= 0x80
		return s.end()
	},
	".unreq": func(a *assembler, s *asmScanner) *asmError {
		s.skip()
		name := s.rawWord()
		if a.aliases[name] == "" {
			return asmErrorf(s.pos, "'%s' is no name of a register", name)
		}
		for _, n := range []string{name, strings.ToUpper(name), strings.ToLower(name)} {
			delete(a.aliases, n)
		}
		return s.end()
	},
}

func (a *assembler) req(s *asmScanner, name string) *asmError {
	at := s.pos
	s.skip()
	word := s.rawWord()
	vector := len(word) > 1 && word[0]|0x20 == 'v' && !strings.Contains(word, ".")
	if _, ok := s.register(word); !ok && vector {
		_, ok = s.register(word + ".4s")
		vector = ok
	}
	if _, ok := s.register(word); !ok && !vector || strings.Contains(word, ".") {
		a.report(asmPos{a.at.src, a.at.off + at}, true, "'%s' is not a register; .req ignored", word)
		return nil
	}
	if to := a.aliases[word]; to != "" {
		word = to
	}
	// The name, and the same in upper and lower case.
	for _, n := range []string{name, strings.ToUpper(name), strings.ToLower(name)} {
		if a.aliases[n] == "" {
			a.aliases[n] = word
		}
	}
	return s.end()
}

func (a *assembler) directiveInst(s *asmScanner) *asmError {
	for {
		n, err := s.constant()
		if err != nil {
			return err
		}
		a.beginCode()
		a.noteLine()
		a.emit(binary.LittleEndian.AppendUint32(nil, uint32(n)))
		if !s.accept(',') {
			return s.end()
		}
	}
}

// relocating is a directive that puts a relocation on the next instruction.
func relocating(typ uint32) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		e, err := s.expression()
		if err != nil {
			return err
		}
		a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: a.at, expr: e, rtype: typ})
		return s.end()
	}
}

// poolOperand puts the operand =value of a load into the pool of the section,
// and makes the operand its place there.
func (a *assembler) poolOperand(inst *asmInst) *asmError {
	if len(inst.ops) != 2 || inst.ops[1].kind != opndLiteral {
		return nil
	}
	reg, lit := inst.ops[0], &inst.ops[1]
	class := 0
	switch {
	case inst.name != "ldr" && inst.name != "ldrsw", inst.name == "ldrsw" && (reg.kind != opndReg || !reg.wide):
		return asmErrorf(lit.pos, "'=' is an operand of ldr")
	case inst.name == "ldrsw":
	case reg.kind == opndReg && reg.wide, reg.kind == opndFP && reg.name == "d":
		class = 1
	case reg.kind == opndFP && reg.name == "q":
		class = 2
	case reg.kind == opndReg, reg.kind == opndFP && reg.name == "s":
	default:
		return asmErrorf(reg.pos, "a register of 4, 8 or 16 bytes is expected")
	}
	expr, bytes := lit.expr, lit.name
	size := 4 << class
	if a.mac != nil && a.moveForLoad(inst) {
		return nil
	}
	if expr != nil && expr.op == "" {
		n := expr.n
		if class == 0 && (n < -1<<31 || n >= 1<<32) {
			a.warn("value %#x truncated to %#x", uint64(n), uint32(n))
			n = int64(uint32(n))
		}
		b := binary.LittleEndian.AppendUint64(nil, uint64(n))
		high := uint64(0)
		if class == 2 && n < 0 && !lit.hasImm {
			high = 1<<64 - 1
		}
		bytes, expr = string(binary.LittleEndian.AppendUint64(b, high)[:size]), nil
	}
	*lit = asmOpnd{pos: lit.pos, kind: opndImm, expr: &asmExpr{op: "s", sym: a.pooled(size, expr, bytes)}}
	return nil
}

func (a *assembler) directivePool(s *asmScanner) *asmError {
	a.dumpPools()
	return s.end()
}

const asmExtensions = " fp simd crypto crc lse rdma rdm fp16 fp16fml sve sve2 sve2-aes sve2-sm4 sve2-sha3 sve2-bitperm sve2p1 " +
	"dotprod rcpc rcpc2 rcpc3 ras compnum sha2 sha3 aes sm4 i8mm bf16 f32mm f64mm tme memtag sb predres predres2 ssbs profile pan lor " +
	"ls64 flagm flagm2 pauth pauth-lr mops hbc cssc sme sme-f64 sme-i64 sme-f64f64 sme-i16i64 sme2 sme2p1 gcs d128 the lse128 chk jscvt fcma ite rasv2 xs wfxt "

const asmArchitectures = " armv8-a armv8.1-a armv8.2-a armv8.3-a armv8.4-a armv8.5-a armv8.6-a armv8.7-a armv8.8-a armv8.9-a armv8-r " +
	"armv9-a armv9.1-a armv9.2-a armv9.3-a armv9.4-a armv9.5-a all "

const asmCPUs = " cortex-a34 cortex-a35 cortex-a53 cortex-a55 cortex-a57 cortex-a65 cortex-a65ae cortex-a72 cortex-a73 cortex-a75 cortex-a76 " +
	"cortex-a76ae cortex-a77 cortex-a78 cortex-a78ae cortex-a78c cortex-a510 cortex-a520 cortex-a710 cortex-a715 cortex-a720 cortex-a725 cortex-r82 " +
	"cortex-x1 cortex-x1c cortex-x2 cortex-x3 cortex-x4 cortex-x925 ares exynos-m1 falkor neoverse-n1 neoverse-n2 neoverse-n3 neoverse-e1 " +
	"neoverse-v1 neoverse-v2 neoverse-v3 neoverse-512tvb qdf24xx saphira thunderx vulcan xgene1 xgene2 ampere1 ampere1a ampere1b a64fx all generic "

// archDirective is .arch or .cpu: a name of the list, and extensions.
func archDirective(what, names string) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		rest := strings.ToLower(strings.TrimSpace(s.src[s.pos:]))
		name, extensions, _ := strings.Cut(rest, "+")
		if name == "" || !strings.Contains(names, " "+name+" ") {
			return asmErrorf(s.pos, "unknown %s '%s'", what, name)
		}
		if extensions == "" {
			return nil
		}
		for _, e := range strings.Split(extensions, "+") {
			if err := checkExtension(s.pos, e); err != nil {
				return err
			}
		}
		return nil
	}
}

func extensionDirective(a *assembler, s *asmScanner) *asmError {
	return checkExtension(s.pos, strings.ToLower(strings.TrimSpace(s.src[s.pos:])))
}

func checkExtension(at int, name string) *asmError {
	if name == "" || !strings.Contains(asmExtensions, " "+name+" ") && !strings.Contains(asmExtensions, " "+strings.TrimPrefix(name, "no")+" ") {
		return asmErrorf(at, "unknown architectural extension '%s'", name)
	}
	return nil
}

func elfR(r elf.R_AARCH64) uint32 { return uint32(r) }
