// arm64code.go — codeBuilder: A64 instructions, with their labels, branches
// and references to symbols. The code generator (elfgen.go) and the linker's
// own routines (arm64runtime.go, muslprims.go) both write through it.
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
)

type fixupKind int

const (
	fixB      fixupKind = iota // unconditional branch (26-bit imm)
	fixBL                      // branch-link (26-bit imm)
	fixBcond                   // conditional branch (19-bit imm in [23:5])
	fixCBZ                     // CBZ  (19-bit imm in [23:5])
	fixCBNZ                    // CBNZ (19-bit imm in [23:5])
	fixADR                     // ADR  (21-bit byte offset, immlo in [30:29] + immhi in [23:5])
	fixADRfar                  // ADR Xd, .; MOVZ X17; MOVK X17; ADD Xd, Xd, W17, SXTW (32-bit byte offset)
)

type branchFixup struct {
	at    int       // instruction index holding the placeholder
	label string    // target label name
	kind  fixupKind
}

// ── codeBuilder ───────────────────────────────────────────────────────────────

// externBLRecord records a BL instruction that references an external symbol
// (used in ET_REL object file mode to generate CALL26 relocations).
type externBLRecord struct {
	at  int    // instruction index
	sym string // symbol name (e.g. "__gaston_input")
}

// addrKind says what an addrRef names.
type addrKind int

const (
	addrOfGlobal addrKind = iota // a variable
	addrOfString                 // a string literal, by its label
	addrOfFunc                   // a function
)

// addrRef is a use of the address of a symbol: the word at is an ADRP and the
// word at+1 an ADD, to be filled in with the page of the symbol and its offset
// in the page. The symbol may lie anywhere within 4 GiB of the code, so the
// size of the program does not limit what a function can reach.
type addrRef struct {
	at   int
	kind addrKind
	name string
	got  bool // the word at+1 is an LDR of the address from the GOT (pic.go)
}

// codeBuilder accumulates ARM64 machine-code words, label locations, branch
// fixup requests and the uses of symbols that become relocations.
type codeBuilder struct {
	instrs          []uint32
	labels          map[string]int // label name → instruction index
	labelLog        []string       // labels in the order they were defined
	funcEnds        map[string]int // function label → index past its last instruction
	fixups          []branchFixup
	addrRefs        []addrRef
	addrUsed        map[string]bool  // variables whose address the code takes
	externBLs       []externBLRecord // extern BL calls (for ET_REL mode only)
	threadLocal     map[string]bool  // globals that are thread-local (tls.go)
	tlsRefs         []tlsRef
	refs            *symbolRefs // how the file refers to a symbol (pic.go); nil: directly
	peepholeBarrier bool // set by defineLabel; cleared by emit
	// far makes conditional branches and label addresses reach any distance
	// within the code, at the cost of longer sequences (see genFunc).
	far bool
}

// newCodeBuilder returns an empty codeBuilder for code that refers to globals.
func newCodeBuilder(globals []IRGlobal) *codeBuilder {
	cb := &codeBuilder{
		labels:      make(map[string]int),
		funcEnds:    make(map[string]int),
		addrUsed:    make(map[string]bool),
		threadLocal: make(map[string]bool),
	}
	for _, g := range globals {
		cb.threadLocal[g.Name] = g.IsThread
	}
	return cb
}

// emit appends one instruction word and clears the peephole barrier.
func (cb *codeBuilder) emit(w uint32) {
	cb.instrs = append(cb.instrs, w)
	cb.peepholeBarrier = false
}

// codeMark is a state of a codeBuilder that rollback returns to.
type codeMark struct {
	instrs, labels, fixups, addrRefs, externBLs, tlsRefs int
	peepholeBarrier                                     bool
}

func (cb *codeBuilder) mark() codeMark {
	return codeMark{len(cb.instrs), len(cb.labelLog), len(cb.fixups), len(cb.addrRefs),
		len(cb.externBLs), len(cb.tlsRefs), cb.peepholeBarrier}
}

// rollback removes everything emitted and defined since m.
func (cb *codeBuilder) rollback(m codeMark) {
	for _, name := range cb.labelLog[m.labels:] {
		delete(cb.labels, name)
	}
	cb.instrs = cb.instrs[:m.instrs]
	cb.labelLog = cb.labelLog[:m.labels]
	cb.fixups = cb.fixups[:m.fixups]
	cb.addrRefs = cb.addrRefs[:m.addrRefs]
	cb.externBLs = cb.externBLs[:m.externBLs]
	cb.tlsRefs = cb.tlsRefs[:m.tlsRefs]
	cb.peepholeBarrier = m.peepholeBarrier
}

// emitMOVimm emits the minimum MOVZ/MOVK sequence to load a 64-bit immediate.
func (cb *codeBuilder) emitMOVimm(rd int, val int64) {
	uval := uint64(val)
	first := true
	for sh := 0; sh < 64; sh += 16 {
		chunk := int((uval >> uint(sh)) & 0xFFFF)
		if chunk == 0 && !first {
			continue
		}
		if first {
			cb.emit(encMOVZ(rd, chunk, sh))
			first = false
		} else {
			cb.emit(encMOVK(rd, chunk, sh))
		}
	}
	if first {
		cb.emit(encMOVZ(rd, 0, 0)) // val == 0
	}
}

// ── peephole optimizer ────────────────────────────────────────────────────────

// peepholeElim is the store-then-load peephole optimizer.
// It is called before emitting any SP-relative LDR instruction. If the
// immediately preceding instruction is the STR counterpart of the LDR
// (same register, same SP-relative offset), the load is redundant — the
// value is already in the target register — and is dropped.
//
// STR and LDR to SP differ only in bit 22 (opc field):
//   STR: 0xF9000000 | …   (bit 22 = 0)
//   LDR: 0xF9400000 | …   (bit 22 = 1)
// So: the preceding STR encodes as ldrEnc ^ (1<<22).
//
// IMPORTANT: this optimization is only valid for straight-line code.
// peepholeBarrier is set by defineLabel to prevent elimination across
// a label definition (which may be a back-edge target for a loop).
func (cb *codeBuilder) peepholeElim(ldrEnc uint32) bool {
	if len(cb.instrs) == 0 || cb.peepholeBarrier {
		return false
	}
	prev := cb.instrs[len(cb.instrs)-1]
	return prev == ldrEnc^(1<<22)
}

// emitLDRsp emits LDR Xrt, [SP, #byteOff], subject to peephole elimination.
func (cb *codeBuilder) emitLDRsp(rt, byteOff int) {
	enc := encLDRuoff(rt, regSP, byteOff)
	if cb.peepholeElim(enc) {
		return
	}
	cb.emit(enc)
}

// emitAddr sets rd to the address of a symbol: ADRP and ADD, which the linker
// completes (R_AARCH64_ADR_PREL_PG_HI21 and R_AARCH64_ADD_ABS_LO12_NC). gcc
// addresses static data the same way.
func (cb *codeBuilder) emitAddr(rd int, kind addrKind, name string) {
	if kind != addrOfString && !cb.refs.bindsHere(name, kind == addrOfFunc) {
		cb.emitGOTAddr(rd, kind, name)
		return
	}
	if kind == addrOfGlobal {
		cb.addrUsed[name] = true
	}
	cb.addrRefs = append(cb.addrRefs, addrRef{at: len(cb.instrs), kind: kind, name: name})
	cb.emit(encADRP(rd, 0))
	cb.emit(encADDimm(rd, rd, 0))
}

// emitGlobalAddr sets X9 to the address of a global variable; that of a
// thread-local variable is computed from the thread pointer (tls.go).
func (cb *codeBuilder) emitGlobalAddr(name string) {
	if cb.threadLocal[name] {
		cb.emitThreadAddr(name)
		return
	}
	cb.emitAddr(regX9, addrOfGlobal, name)
}

// resolveAddrs completes the addrRefs of code that is linked at base, given
// the address of every symbol they name.
func (cb *codeBuilder) resolveAddrs(base uint64, addrs map[string]uint64) error {
	for _, ref := range cb.addrRefs {
		target, ok := addrs[ref.name]
		if !ok {
			return fmt.Errorf("no address for %q", ref.name)
		}
		for i, rtype := range []uint32{rAArch64AdrPrelPgHi21, rAArch64AddAbsLo12NC} {
			insn, err := relocInsn(cb.instrs[ref.at+i], rtype, base+uint64(ref.at+i)*4, target)
			if err != nil {
				return fmt.Errorf("%s: %w", ref.name, err)
			}
			cb.instrs[ref.at+i] = insn
		}
	}
	return nil
}

// emitFPconst sets Dfd to a constant. It uses X9.
func (cb *codeBuilder) emitFPconst(fd int, v float64) {
	cb.emitFPbits(fd, math.Float64bits(v))
}

// emitFPbits sets Dfd to the given bits. It uses X9.
func (cb *codeBuilder) emitFPbits(fd int, bits uint64) {
	if bits == 0 {
		cb.emit(encFMOVfromGP(fd, regXZR))
		return
	}
	cb.emitMOVimm(regX9, int64(bits))
	cb.emit(encFMOVfromGP(fd, regX9))
}

// ── label / branch helpers ────────────────────────────────────────────────────

func (cb *codeBuilder) defineLabel(name string) {
	cb.labels[name] = len(cb.instrs)
	cb.labelLog = append(cb.labelLog, name)
	cb.peepholeBarrier = true
}

func (cb *codeBuilder) emitB(label string) {
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixB})
	cb.emit(0x14000000)
}

func (cb *codeBuilder) emitBL(label string) {
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixBL})
	cb.emit(0x94000000)
}

// emitBLextern emits a BL placeholder for an external symbol.
// Used in ET_REL mode; the linker fills in the final offset via R_AARCH64_CALL26.
func (cb *codeBuilder) emitBLextern(sym string) {
	cb.externBLs = append(cb.externBLs, externBLRecord{len(cb.instrs), sym})
	cb.emit(0x94000000)
}

// The conditional branches reach 1 MiB. When far is set, each is the opposite
// branch over an unconditional one, which reaches 128 MiB.

func (cb *codeBuilder) emitBcond(cond int, label string) {
	if cb.far {
		cb.emit(encBcond(invertCond(cond), 2))
		cb.emitB(label)
		return
	}
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixBcond})
	cb.emit(encBcond(cond, 0))
}

func (cb *codeBuilder) emitCBZ(rt int, label string) {
	if cb.far {
		cb.emit(encCBNZ(rt, 2))
		cb.emitB(label)
		return
	}
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixCBZ})
	cb.emit(encCBZ(rt, 0))
}

func (cb *codeBuilder) emitCBNZ(rt int, label string) {
	if cb.far {
		cb.emit(encCBZ(rt, 2))
		cb.emitB(label)
		return
	}
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixCBNZ})
	cb.emit(encCBNZ(rt, 0))
}

// emitADR sets rd to the address of a label in the same codeBuilder. ADR
// reaches 1 MiB; when far is set, the distance is a 32-bit constant added to
// the address of the sequence itself, and X17 is used.
func (cb *codeBuilder) emitADR(rd int, label string) {
	if cb.far {
		cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixADRfar})
		cb.emit(encADR(rd, 0))
		cb.emit(encMOVZ(regX17, 0, 0))
		cb.emit(encMOVK(regX17, 0, 16))
		cb.emit(encADDsxtw(rd, rd, regX17))
		return
	}
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixADR})
	cb.emit(encADR(rd, 0))
}

// fixupRange returns the distances in words that a fixup of a kind can reach:
// lo <= distance < hi.
func fixupRange(kind fixupKind) (lo, hi int) {
	switch kind {
	case fixB, fixBL:
		return -1 << 25, 1 << 25
	case fixADRfar:
		return -1 << 29, 1 << 29
	}
	return -1 << 18, 1 << 18
}

// needsFar reports whether a fixup recorded since m cannot reach its label,
// which far code can. Labels that are not defined yet are left to applyFixups.
func (cb *codeBuilder) needsFar(m codeMark) bool {
	for _, fx := range cb.fixups[m.fixups:] {
		tgt, ok := cb.labels[fx.label]
		if !ok || fx.kind == fixB || fx.kind == fixBL {
			continue
		}
		if lo, hi := fixupRange(fx.kind); tgt-fx.at < lo || tgt-fx.at >= hi {
			return true
		}
	}
	return false
}

// applyFixups patches all recorded branch placeholders with correct offsets.
func (cb *codeBuilder) applyFixups() error {
	for _, fx := range cb.fixups {
		tgt, ok := cb.labels[fx.label]
		if !ok {
			return fmt.Errorf("undefined label %q", fx.label)
		}
		offset := tgt - fx.at
		if lo, hi := fixupRange(fx.kind); offset < lo || offset >= hi {
			return fmt.Errorf("%q is out of range of the instruction at %d that refers to it (%d bytes)", fx.label, fx.at*4, offset*4)
		}
		old := cb.instrs[fx.at]
		switch fx.kind {
		case fixB, fixBL:
			cb.instrs[fx.at] = old&0xFC000000 | sfield("branch offset", offset, 1, 26)
		case fixBcond, fixCBZ, fixCBNZ:
			cb.instrs[fx.at] = old&0xFF00001F | sfield("branch offset", offset, 1, 19)<<5
		case fixADR:
			cb.instrs[fx.at] = encADR(int(old&31), offset*4)
		case fixADRfar:
			d := uint32(int32(offset * 4))
			cb.instrs[fx.at+1] = encMOVZ(regX17, int(d&0xFFFF), 0)
			cb.instrs[fx.at+2] = encMOVK(regX17, int(d>>16), 16)
		}
	}
	return nil
}

// alignCode pads the code with NOPs up to a multiple of align bytes, for the
// function that follows.
func (cb *codeBuilder) alignCode(align int) {
	for len(cb.instrs)*4%align != 0 {
		cb.emit(encNOP())
	}
}

// result is the code of cb as the neutral parts take it.
func (cb *codeBuilder) result() *codeResult {
	res := &codeResult{align: 4, labels: map[string]uint64{}, ends: map[string]uint64{}, used: cb.addrUsed}
	for _, w := range cb.instrs {
		res.text = binary.LittleEndian.AppendUint32(res.text, w)
	}
	for name, at := range cb.labels {
		res.labels[name] = uint64(at) * 4
	}
	for name, at := range cb.funcEnds {
		res.ends[name] = uint64(at) * 4
	}
	add := func(at int, rtype uint32, kind refKind, name string) {
		res.refs = append(res.refs, codeRef{off: uint64(at) * 4, rtype: rtype, kind: kind, name: name})
	}
	for _, ref := range cb.tlsRefs {
		for _, r := range ref.relocs() {
			add(ref.at+r.at, r.rtype, refThread, ref.sym)
		}
	}
	kinds := map[addrKind]refKind{addrOfGlobal: refVar, addrOfString: refString, addrOfFunc: refFunc}
	for _, ref := range cb.addrRefs {
		for _, r := range ref.relocs() {
			add(ref.at+r.at, r.rtype, kinds[ref.kind], ref.name)
		}
	}
	for _, ref := range cb.externBLs {
		add(ref.at, rAArch64Call26, refCall, ref.sym)
	}
	sort.SliceStable(res.refs, func(i, j int) bool { return res.refs[i].off < res.refs[j].off })
	return res
}
