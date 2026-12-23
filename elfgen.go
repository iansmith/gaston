// elfgen.go — direct Linux ARM64 ELF binary generator for gaston.
//
// ELF layout:
//   File offset 0x0000: ELF64 header (debug/elf.Header64, 64 bytes)
//   File offset 0x0040: PT_LOAD code phdr (debug/elf.Prog64, 56 bytes)
//   File offset 0x0078: PT_LOAD BSS  phdr (debug/elf.Prog64, 56 bytes)
//   File offset 0x00B0: literal pool  (numGlobals × 8 bytes, filled last)
//   File offset 0x00B0+poolBytes: _start, gaston_output, gaston_input, user functions
//
// Virtual addresses:
//   0x400000 + 0x00B0 = 0x4000B0  — codeBase (first instruction)
//   nextPage(codeBase + codeBytes) — bssBase  (zero-initialized globals)
//
// The literal pool is at the front of the code section; LDR literal instructions
// reference it with negative PC-relative offsets. Pool entries are patched with
// global variable virtual addresses after the BSS layout is determined.
//
// ELF structs (debug/elf.Header64, debug/elf.Prog64) are serialised with
// encoding/binary as required by the stdlib-only constraint.
package main

import (
	"fmt"
	"math"
)

// ── ELF layout constants ───────────────────────────────────────────────────────

const (
	elfLoadBase  = uint64(0x400000) // standard Linux ARM64 load address
	elfHdrSize   = 64               // sizeof(elf.Header64)
	elfPhdrSize  = 56               // sizeof(elf.Prog64)
	elfNumPhdrs  = 3                // code + rodata + BSS
	elfHeaderEnd = elfHdrSize + elfNumPhdrs*elfPhdrSize // 0xC8
	codeBase     = elfLoadBase + elfHeaderEnd           // 0x4000C8
	pageSize     = uint64(4096)
)

func nextPage(addr uint64) uint64 { return (addr + pageSize - 1) &^ (pageSize - 1) }

// ── branch fixup ──────────────────────────────────────────────────────────────

type fixupKind int

const (
	fixB     fixupKind = iota // unconditional branch (26-bit imm)
	fixBL                     // branch-link (26-bit imm)
	fixBcond                  // conditional branch (19-bit imm in [23:5])
	fixCBZ                    // CBZ  (19-bit imm in [23:5])
	fixCBNZ                   // CBNZ (19-bit imm in [23:5])
	fixADR                    // ADR  (21-bit byte offset, immlo in [30:29] + immhi in [23:5])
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

// codeBuilder accumulates ARM64 machine-code words, label locations, and
// branch fixup requests. The literal pool occupies the first poolCount*2 slots
// of instrs (two uint32 words per 8-byte address). The pool holds both global
// variable VAs and string literal VAs.
type codeBuilder struct {
	instrs          []uint32
	labels          map[string]int // label name → instruction index
	fixups          []branchFixup
	poolIdx         map[string]int   // name/label → pool entry index (0-based)
	poolUsed        map[string]bool  // names whose address the code loads from the pool
	externBLs       []externBLRecord // extern BL calls (for ET_REL mode only)
	peepholeBarrier bool             // set by defineLabel; cleared by emit
}

func newCodeBuilder(globals []IRGlobal, strLits []IRStrLit, fconsts []IRFConst, funcRefs []string) *codeBuilder {
	cb := &codeBuilder{
		labels:  make(map[string]int),
		poolIdx: make(map[string]int),
		poolUsed: make(map[string]bool),
	}
	i := 0
	for _, g := range globals {
		cb.poolIdx[g.Name] = i
		i++
	}
	for _, s := range strLits {
		cb.poolIdx[s.Label] = i
		i++
	}
	for _, fc := range fconsts {
		cb.poolIdx[fc.Label] = i
		i++
	}
	// Add pool entries for function address references (IRFuncAddr).
	for _, fn := range funcRefs {
		label := funcLabel(fn)
		if _, already := cb.poolIdx[label]; !already {
			cb.poolIdx[label] = i
			i++
		}
	}
	// Reserve space for the literal pool: 2 uint32 words per 8-byte value.
	for j := 0; j < i; j++ {
		cb.instrs = append(cb.instrs, 0, 0)
	}
	// Pre-fill FP constant slots with IEEE 754 bit patterns.
	// patchPool will not touch these (their labels are not in globalAddrs).
	for _, fc := range fconsts {
		k := cb.poolIdx[fc.Label]
		bits := math.Float64bits(fc.Value)
		cb.instrs[k*2] = uint32(bits)
		cb.instrs[k*2+1] = uint32(bits >> 32)
	}
	return cb
}

// emit appends one instruction word and clears the peephole barrier.
func (cb *codeBuilder) emit(w uint32) {
	cb.instrs = append(cb.instrs, w)
	cb.peepholeBarrier = false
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

// emitLDRglobal emits a PC-relative LDR literal that loads the virtual address
// of a global variable into X9. Pool entry k is at word index 2*k; the signed
// word offset from the current instruction to that entry is 2*k − len(instrs).
func (cb *codeBuilder) emitLDRglobal(name string) {
	k := cb.poolIdx[name]
	cb.poolUsed[name] = true
	imm19 := 2*k - len(cb.instrs)
	cb.emit(encLDRlit(regX9, imm19))
}

// emitLDRFPconst emits a PC-relative LDR literal that loads the 8-byte double
// value of a named FP constant from the pool directly into FP register fd.
func (cb *codeBuilder) emitLDRFPconst(label string, fd int) {
	k := cb.poolIdx[label]
	imm19 := 2*k - len(cb.instrs)
	cb.emit(encLDRDlit(fd, imm19))
}

// ── label / branch helpers ────────────────────────────────────────────────────

func (cb *codeBuilder) defineLabel(name string) {
	cb.labels[name] = len(cb.instrs)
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

func (cb *codeBuilder) emitBcond(cond int, label string) {
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixBcond})
	cb.emit(uint32(0x54000000 | cond))
}

func (cb *codeBuilder) emitCBZ(rt int, label string) {
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixCBZ})
	cb.emit(uint32(0xB4000000 | rt))
}

func (cb *codeBuilder) emitCBNZ(rt int, label string) {
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixCBNZ})
	cb.emit(uint32(0xB5000000 | rt))
}

// emitADR emits ADR Xd, <label> (PC-relative address load, ±1MB).
// The label must resolve to a word-aligned address in the same codeBuilder.
func (cb *codeBuilder) emitADR(rd int, label string) {
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixADR})
	cb.emit(0x10000000 | uint32(rd)) // ADR Xd, #0 placeholder
}

// applyFixups patches all recorded branch placeholders with correct offsets.
func (cb *codeBuilder) applyFixups() error {
	for _, fx := range cb.fixups {
		tgt, ok := cb.labels[fx.label]
		if !ok {
			return fmt.Errorf("undefined label %q", fx.label)
		}
		offset := tgt - fx.at
		old := cb.instrs[fx.at]
		switch fx.kind {
		case fixB, fixBL:
			if offset < -(1<<25) || offset >= (1<<25) {
				return fmt.Errorf("branch to %q: offset %d out of 26-bit range", fx.label, offset)
			}
			cb.instrs[fx.at] = (old & 0xFC000000) | uint32(offset)&0x3FFFFFF
		case fixBcond, fixCBZ, fixCBNZ:
			if offset < -(1<<18) || offset >= (1<<18) {
				return fmt.Errorf("branch to %q: offset %d out of 19-bit range", fx.label, offset)
			}
			cb.instrs[fx.at] = (old & 0xFF00001F) | (uint32(offset)&0x7FFFF)<<5
		case fixADR:
			// offset is in words; ADR encodes a *byte* offset.
			byteOff := offset * 4
			if byteOff < -(1<<20) || byteOff >= (1<<20) {
				return fmt.Errorf("ADR to %q: byte offset %d out of ±1MB range", fx.label, byteOff)
			}
			immlo := byteOff & 3
			immhi := (byteOff >> 2) & 0x7FFFF
			// Preserve opcode (bits 31, 28) and Rd (bits 4:0); patch immlo [30:29] + immhi [23:5].
			cb.instrs[fx.at] = (old & 0x9000001F) | uint32(immlo)<<29 | uint32(immhi)<<5
		}
	}
	return nil
}

// patchPool writes global virtual addresses into the literal pool.
func (cb *codeBuilder) patchPool(globalAddrs map[string]uint64) {
	for name, addr := range globalAddrs {
		k := cb.poolIdx[name]
		cb.instrs[k*2] = uint32(addr)
		cb.instrs[k*2+1] = uint32(addr >> 32)
	}
}

// ── ELF code generator ────────────────────────────────────────────────────────

// elfGen translates one IRProgram to binary ARM64 code.
type elfGen struct {
	cb            *codeBuilder
	pendingParams []paramArg         // params accumulate before each IRCall
	cmpN          int                // counter for synthetic comparison labels
	fn            *IRFunc
	fr            *frame
	isGlobalPtr   map[string]bool    // no longer read (globalKind has the type)
	globalKind    map[string]TypeKind // declared kind of each global scalar; aggregates and 128-bit integers are absent
	funcRetType   map[string]TypeKind // function name → return type; no longer read (IRCall carries the type)
	structDefs    map[string]*StructDef // struct type definitions
	// ET_REL object-file mode:
	isObjMode  bool
	localFuncs map[string]bool // functions defined in this compilation unit
}

// newLabel returns a unique internal label for comparison temporaries.
func (g *elfGen) newLabel() string {
	l := fmt.Sprintf("gaston_%s_cmp%d", g.fn.Name, g.cmpN)
	g.cmpN++
	return l
}

// funcLabel returns the global entry label for a C function.
// No prefix — symbols match standard C conventions so that user code
// and library code (libc, picolibc) link together naturally.
func funcLabel(name string) string { return name }

// irLabel returns the label for an IR-level named label within a function.
func (g *elfGen) irLabel(extra string) string {
	return fmt.Sprintf("gaston_%s_%s", g.fn.Name, extra)
}

// ── load / store helpers ──────────────────────────────────────────────────────

// frameBase returns the frame-base register: regFP when the function has VLAs
// (SP may move), regSP otherwise.
func (g *elfGen) frameBase() int {
	if g.fr.hasVLA {
		return regFP
	}
	return regSP
}

// Every data access goes through the four *Mem functions below, which access
// exactly as many bytes as an object of the given kind has.

// mem emits the load or store enc, given in its scaled unsigned-offset form,
// for an operand of size bytes at [base + off]. off may be any value.
func (g *elfGen) mem(enc func(rt, rn, byteOff int) uint32, size, rt, base, off int) {
	switch {
	case off >= 0 && off%size == 0 && off/size < 4096:
		g.cb.emit(enc(rt, base, off))
	case off >= -256 && off < 256:
		g.cb.emit(enc(rt, base, 0)&^(1<<24) | uint32(off&0x1FF)<<12) // unscaled form
	default:
		g.addImm(regX17, base, off)
		g.cb.emit(enc(rt, regX17, 0))
	}
}

// addImm emits rd = rn + imm for any imm; rn may be SP.
func (g *elfGen) addImm(rd, rn, imm int) {
	switch {
	case imm >= 0 && imm < 4096:
		g.cb.emit(encADDimm(rd, rn, imm))
	case imm < 0 && imm > -4096:
		g.cb.emit(encSUBimm(rd, rn, -imm))
	default:
		g.cb.emitMOVimm(regX17, int64(imm))
		g.cb.emit(encADDext(rd, rn, regX17))
	}
}

func memSize(kind TypeKind) int {
	size, ok := scalarSize(kind)
	if !ok {
		panic(fmt.Sprintf("elfgen: memory access of non-scalar kind %v", kind))
	}
	return size
}

// loadMem loads an integer of the given kind, extended to 64 bits.
func (g *elfGen) loadMem(kind TypeKind, rd, base, off int) {
	signed := isSignedMem(kind)
	size := memSize(kind)
	enc := encLDRuoff
	switch size {
	case 1:
		enc = encLDRBuoff
		if signed {
			enc = encLDRSBuoff
		}
	case 2:
		enc = encLDRH
		if signed {
			enc = encLDRSH
		}
	case 4:
		enc = encLDRWuoff
		if signed {
			enc = encLDRSWuoff
		}
	case 16:
		panic("elfgen: 128-bit integer loaded into one register")
	}
	g.mem(enc, size, rd, base, off)
}

// storeMem stores the low bytes of rt as an integer of the given kind.
func (g *elfGen) storeMem(kind TypeKind, rt, base, off int) {
	size := memSize(kind)
	enc := encSTRuoff
	switch size {
	case 1:
		enc = encSTRBuoff
	case 2:
		enc = encSTRH
	case 4:
		enc = encSTRWuoff
	case 16:
		panic("elfgen: 128-bit integer stored from one register")
	}
	g.mem(enc, size, rt, base, off)
}

// fpLoadMem loads a floating-point object as a double. A long double holds a
// double in its low 8 bytes and zero in the rest.
func (g *elfGen) fpLoadMem(kind TypeKind, fd, base, off int) {
	if kind == TypeFloat {
		g.mem(encLDRSuoff, 4, fd, base, off)
		g.cb.emit(encFCVTSD(fd, fd))
		return
	}
	g.mem(encLDRDuoff, 8, fd, base, off)
}

// fpStoreMem stores the double in fd as a floating-point object. It destroys fd
// if kind is TypeFloat.
func (g *elfGen) fpStoreMem(kind TypeKind, fd, base, off int) {
	switch kind {
	case TypeFloat:
		g.cb.emit(encFCVTDS(fd, fd))
		g.mem(encSTRSuoff, 4, fd, base, off)
	case TypeLongDouble:
		// Writing Dn cleared the upper half of Qn.
		g.mem(encSTRQuoff, 16, fd, base, off)
	default:
		g.mem(encSTRDuoff, 8, fd, base, off)
	}
}

// operand returns the location of the storage of a temporary or named variable,
// and the kind that its accesses have: the declared type of a scalar variable, or
// def. It may use X9.
func (g *elfGen) operand(addr IRAddr, def TypeKind) (base, off int, kind TypeKind) {
	kind = def
	if addr.Kind == AddrGlobal {
		if k, ok := g.globalKind[addr.Name]; ok {
			kind = k
		}
		g.cb.emitLDRglobal(addr.Name) // X9 = &global
		return regX9, 0, kind
	}
	off, ok := g.fr.offsets[addr.Name]
	if !ok {
		panic(fmt.Sprintf("elfgen: no frame slot for %q in %s", addr.Name, g.fn.Name))
	}
	if k, ok := g.fr.kind[addr.Name]; ok {
		kind = k
	}
	return g.frameBase(), off, kind
}

// load emits instructions to load the value of addr into register rd (0..7).
func (g *elfGen) load(addr IRAddr, rd int) {
	switch addr.Kind {
	case AddrConst:
		g.cb.emitMOVimm(rd, int64(addr.IVal))
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(addr, TypeLong)
		if isFPType(kind) {
			// The bits of an FP variable wanted in a general register.
			panic(fmt.Sprintf("elfgen: integer load of floating-point variable %q in %s", addr.Name, g.fn.Name))
		}
		if base == regSP && memSize(kind) == 8 && off%8 == 0 && off/8 < 4096 {
			g.cb.emitLDRsp(rd, off)
			return
		}
		g.loadMem(kind, rd, base, off)
	}
}

// store emits instructions to store register rd into dst.
func (g *elfGen) store(rd int, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(dst, TypeLong)
		if isFPType(kind) {
			panic(fmt.Sprintf("elfgen: integer store to floating-point variable %q in %s", dst.Name, g.fn.Name))
		}
		g.storeMem(kind, rd, base, off)
	}
}

// fpLoad emits instructions to load an FP value into D register fd (0..7).
func (g *elfGen) fpLoad(addr IRAddr, fd int) {
	switch addr.Kind {
	case AddrFConst:
		g.cb.emitLDRFPconst(addr.Name, fd)
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(addr, TypeDouble)
		if !isFPType(kind) {
			panic(fmt.Sprintf("elfgen: floating-point load of integer variable %q in %s", addr.Name, g.fn.Name))
		}
		g.fpLoadMem(kind, fd, base, off)
	}
}

// fpStore emits instructions to store the double in fd into dst. It destroys fd
// if dst is a float variable.
func (g *elfGen) fpStore(fd int, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(dst, TypeDouble)
		if !isFPType(kind) {
			panic(fmt.Sprintf("elfgen: floating-point store to integer variable %q in %s", dst.Name, g.fn.Name))
		}
		g.fpStoreMem(kind, fd, base, off)
	}
}

// load128 loads a 128-bit value from the 16-byte object addr into (rdLo, rdHi).
func (g *elfGen) load128(addr IRAddr, rdLo, rdHi int) {
	switch addr.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, _ := g.operand(addr, TypeInt128)
		g.loadMem(TypeLong, rdLo, base, off)
		g.loadMem(TypeLong, rdHi, base, off+8)
	}
}

// store128 stores (rdLo, rdHi) into the 16-byte object dst.
func (g *elfGen) store128(rdLo, rdHi int, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, _ := g.operand(dst, TypeInt128)
		g.storeMem(TypeLong, rdLo, base, off)
		g.storeMem(TypeLong, rdHi, base, off+8)
	}
}

// emitFPCmpBool emits: Dst = (Src1 cond Src2) as integer 0 or 1.
// FCMP D0, D1 computes D0 − D1 and sets NZCV flags.
func (g *elfGen) emitFPCmpBool(q Quad, cond int) {
	g.fpLoad(q.Src1, 0)
	g.fpLoad(q.Src2, 1)
	g.cb.emit(encFCMPD(0, 1)) // FCMP D0, D1 → flags based on D0 − D1
	g.cb.emit(encCSET(regX0, cond))
	g.store(regX0, q.Dst)
}

// storageAddr loads the address of the storage of addr into rd.
func (g *elfGen) storageAddr(addr IRAddr, rd int) {
	base, off, _ := g.operand(addr, TypeLong)
	g.addImm(rd, base, off)
}

// aggregateBase loads the address of an aggregate into rd. An operand naming an
// aggregate or 128-bit variable stands for that variable's address; any other
// operand is a value holding the address. It uses X9.
func (g *elfGen) aggregateBase(addr IRAddr, rd int) {
	inline := false
	switch addr.Kind {
	case AddrGlobal:
		_, scalar := g.globalKind[addr.Name]
		inline = !scalar
	case AddrLocal, AddrTemp:
		inline = g.fr.isArrBase[addr.Name]
	}
	if inline {
		g.storageAddr(addr, rd)
	} else {
		g.load(addr, rd)
	}
}

// loadBytes loads the bytes at [base + off], at most 8 and n of them, into rd
// without reading beyond them. It uses X17.
func (g *elfGen) loadBytes(rd, base, off, n int) {
	if n > 8 {
		n = 8
	}
	done := 0
	for _, kind := range []TypeKind{TypeLong, TypeUnsignedInt, TypeUnsignedShort, TypeUnsignedChar} {
		unit := memSize(kind)
		if n-done < unit {
			continue
		}
		if done == 0 {
			g.loadMem(kind, rd, base, off)
		} else {
			g.loadMem(kind, regX17, base, off+done)
			g.cb.emit(encLSLimm(regX17, regX17, 8*done))
			g.cb.emit(encORR(rd, rd, regX17))
		}
		done += unit
	}
}

// ── prologue / epilogue ───────────────────────────────────────────────────────

// emitSubSP subtracts imm from SP, handling values > 4095 that don't fit
// in a single SUB immediate instruction.
func (g *elfGen) emitSubSP(imm int) {
	for imm > 4095 {
		g.cb.emit(encSUBimm(regSP, regSP, 4095))
		imm -= 4095
	}
	if imm > 0 {
		g.cb.emit(encSUBimm(regSP, regSP, imm))
	}
}

// emitAddSP adds imm to SP, handling values > 4095 that don't fit
// in a single ADD immediate instruction.
func (g *elfGen) emitAddSP(imm int) {
	for imm > 4095 {
		g.cb.emit(encADDimm(regSP, regSP, 4095))
		imm -= 4095
	}
	if imm > 0 {
		g.cb.emit(encADDimm(regSP, regSP, imm))
	}
}

func (g *elfGen) emitEpilogue() {
	if g.fr.hasVLA {
		// SP may have moved below FP due to VLA allocation.
		// Restore SP = FP so the saved FP/LR are at [SP, #0].
		g.cb.emit(encADDimm(regSP, regFP, 0))
	}
	g.cb.emit(encLDP(regFP, regLR, regSP, 0))
	g.emitAddSP(g.fr.frameSize)
	g.cb.emit(encRET())
}

// ── IR quad emission ──────────────────────────────────────────────────────────

func (g *elfGen) genFunc(fn *IRFunc) {
	g.fn = fn
	g.fr = buildFrame(fn)
	g.cmpN = 0
	g.pendingParams = g.pendingParams[:0]

	g.cb.defineLabel(funcLabel(fn.Name))
	g.emitPrologue(fn)

	for _, q := range fn.Quads {
		switch q.Op {
		case IREnter:
			// prologue already emitted

		case IRLabel:
			g.cb.defineLabel(g.irLabel(q.Extra))

		case IRJump:
			g.cb.emitB(g.irLabel(q.Extra))

		case IRJumpT:
			g.load(q.Src1, regX0)
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emitBcond(condNE, g.irLabel(q.Extra))

		case IRJumpF:
			g.load(q.Src1, regX0)
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emitBcond(condEQ, g.irLabel(q.Extra))

		case IRCopy:
			g.load(q.Src1, regX0)
			g.store(regX0, q.Dst)

		case IRAdd:
			g.emitArith(q, encADDreg)
		case IRSub:
			g.emitArith(q, encSUBreg)
		case IRMul:
			g.emitArith(q, encMUL)
		case IRDiv:
			g.emitArith(q, encSDIV)
		case IRMod:
			g.emitMod(q)
		case IRUDiv:
			g.emitArith(q, encUDIV)
		case IRUMod:
			g.emitUMod(q)
		case IRBitAnd:
			g.emitArith(q, encAND)
		case IRBitOr:
			g.emitArith(q, encORR)
		case IRBitXor:
			g.emitArith(q, encEOR)
		case IRShl:
			g.emitArith(q, encLSLV)
		case IRShr:
			g.emitArith(q, encASRV)
		case IRUShr:
			g.emitArith(q, encLSRV)
		case IRBitNot:
			g.load(q.Src1, regX0)
			g.cb.emit(encMVN(regX0, regX0))
			g.store(regX0, q.Dst)

		case IRLt:
			g.emitCmpBool(q, condLT)
		case IRLe:
			g.emitCmpBool(q, condLE)
		case IRGt:
			g.emitCmpBool(q, condGT)
		case IRGe:
			g.emitCmpBool(q, condGE)
		case IREq:
			g.emitCmpBool(q, condEQ)
		case IRNe:
			g.emitCmpBool(q, condNE)
		case IRULt:
			g.emitCmpBool(q, condLO)
		case IRULe:
			g.emitCmpBool(q, condLS)
		case IRUGt:
			g.emitCmpBool(q, condHI)
		case IRUGe:
			g.emitCmpBool(q, condHS)

		case IRGetAddr:
			g.aggregateBase(q.Src1, regX0)
			g.store(regX0, q.Dst)

		case IRAddrOf:
			g.storageAddr(q.Src1, regX0)
			g.store(regX0, q.Dst)

		case IRSignExtend, IRZeroExtend:
			g.load(q.Src1, regX0)
			top := q.Src2.IVal - 1
			if q.Op == IRSignExtend {
				g.cb.emit(encSBFM(regX0, regX0, 0, top))
			} else {
				g.cb.emit(encUBFM(regX0, regX0, 0, top))
			}
			g.store(regX0, q.Dst)

		case IRCLZ:
			g.load(q.Src1, regX0)
			if q.TypeHint == TypeUnsignedInt {
				// 32-bit __builtin_clz: use 32-bit CLZ (counts from bit 31)
				g.cb.emit(encCLZ32(regX0, regX0))
			} else {
				g.cb.emit(encCLZ(regX0, regX0))
			}
			g.store(regX0, q.Dst)

		case IRCTZ:
			g.load(q.Src1, regX0)
			if q.TypeHint == TypeUnsignedInt {
				g.cb.emit(encRBIT32(regX0, regX0))
				g.cb.emit(encCLZ32(regX0, regX0))
			} else {
				g.cb.emit(encRBIT(regX0, regX0))
				g.cb.emit(encCLZ(regX0, regX0))
			}
			g.store(regX0, q.Dst)

		case IRPopcount:
			// FMOV D0, X0; CNT V0.8B, V0.8B; ADDV B0, V0.8B; UMOV W0, V0.B[0]
			g.load(q.Src1, regX0)
			g.cb.emit(encFMOVfromGP(0, regX0)) // FMOV D0, X0
			g.cb.emit(encCNT8B(0, 0))           // CNT  V0.8B, V0.8B
			g.cb.emit(encADDVb(0, 0))           // ADDV B0, V0.8B
			g.cb.emit(encUMOVb0(regX0, 0))      // UMOV W0, V0.B[0]
			g.store(regX0, q.Dst)

		case IRFfs:
			// ffs(x) = 0 if x==0, else ctz(x)+1.
			// ARM64: CMP X0,#0; RBIT X1,X0; CLZ X1,X1; ADD X1,X1,#1; CSEL X0,XZR,X1,EQ
			g.load(q.Src1, regX0)
			g.cb.emit(encCMPimm0(regX0))                      // CMP X0, #0  (Z=1 if x==0)
			g.cb.emit(encRBIT(regX1, regX0))                  // RBIT X1, X0
			g.cb.emit(encCLZ(regX1, regX1))                   // CLZ  X1, X1  (= ctz(x))
			g.cb.emit(encADDimm(regX1, regX1, 1))             // ADD  X1, X1, #1
			g.cb.emit(encCSEL(regX0, regXZR, regX1, condEQ)) // CSEL X0, XZR, X1, EQ
			g.store(regX0, q.Dst)

		case IR128Copy:
			g.load128(q.Src1, regX0, regX1)
			g.store128(regX0, regX1, q.Dst)

		case IR128Add:
			g.load128(q.Src1, regX0, regX1) // X0=lo1, X1=hi1
			g.load128(q.Src2, regX2, regX3) // X2=lo2, X3=hi2
			g.cb.emit(encADDS(regX0, regX0, regX2)) // X0 = lo1+lo2, flags
			g.cb.emit(encADC(regX1, regX1, regX3))  // X1 = hi1+hi2+carry
			g.store128(regX0, regX1, q.Dst)

		case IR128Sub:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encSUBS(regX0, regX0, regX2)) // X0 = lo1-lo2, flags
			g.cb.emit(encSBC(regX1, regX1, regX3))  // X1 = hi1-hi2-borrow
			g.store128(regX0, regX1, q.Dst)

		case IR128Mul:
			// Modulo 2^128, the high word is hi(a_lo*b_lo) + a_lo*b_hi + a_hi*b_lo
			// for signed and unsigned operands alike.
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encMUL(regX4, regX0, regX2))
			g.cb.emit(encUMULH(regX5, regX0, regX2))
			g.cb.emit(encMUL(regX3, regX0, regX3))
			g.cb.emit(encMUL(regX1, regX1, regX2))
			g.cb.emit(encADDreg(regX5, regX5, regX3))
			g.cb.emit(encADDreg(regX5, regX5, regX1))
			g.store128(regX4, regX5, q.Dst)

		case IR128And:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encAND(regX0, regX0, regX2))
			g.cb.emit(encAND(regX1, regX1, regX3))
			g.store128(regX0, regX1, q.Dst)

		case IR128Or:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encORR(regX0, regX0, regX2))
			g.cb.emit(encORR(regX1, regX1, regX3))
			g.store128(regX0, regX1, q.Dst)

		case IR128Xor:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encEOR(regX0, regX0, regX2))
			g.cb.emit(encEOR(regX1, regX1, regX3))
			g.store128(regX0, regX1, q.Dst)

		case IR128Neg:
			g.load128(q.Src1, regX0, regX1)
			g.cb.emit(encNEGS(regX0, regX0)) // X0 = -lo, flags
			g.cb.emit(encNGC(regX1, regX1))  // X1 = ~hi + carry
			g.store128(regX0, regX1, q.Dst)

		case IR128Shl:
			n := q.Src2.IVal
			g.load128(q.Src1, regX0, regX1) // X0=lo, X1=hi
			switch {
			case n == 0:
				g.store128(regX0, regX1, q.Dst)
			case n == 64:
				g.cb.emit(encMOVreg(regX1, regX0)) // hi = lo
				g.cb.emit(encMOVZ(regX0, 0, 0))    // lo = 0
				g.store128(regX0, regX1, q.Dst)
			case n > 0 && n < 64:
				g.emit128Shl(regX0, regX1, n)
				g.store128(regX0, regX1, q.Dst)
			case n > 64 && n < 128:
				g.cb.emit(encUBFM(regX1, regX0, 64-(n-64), 63-(n-64))) // hi = lo << (n-64)
				g.cb.emit(encMOVZ(regX0, 0, 0))                         // lo = 0
				g.store128(regX0, regX1, q.Dst)
			default: // n >= 128
				g.cb.emit(encMOVZ(regX0, 0, 0))
				g.cb.emit(encMOVZ(regX1, 0, 0))
				g.store128(regX0, regX1, q.Dst)
			}

		case IR128LShr:
			n := q.Src2.IVal
			g.load128(q.Src1, regX0, regX1) // X0=lo, X1=hi
			switch {
			case n == 0:
				g.store128(regX0, regX1, q.Dst)
			case n == 64:
				g.cb.emit(encMOVreg(regX0, regX1)) // lo = hi
				g.cb.emit(encMOVZ(regX1, 0, 0))    // hi = 0
				g.store128(regX0, regX1, q.Dst)
			case n > 0 && n < 64:
				g.emit128LShr(regX0, regX1, n)
				g.store128(regX0, regX1, q.Dst)
			case n > 64 && n < 128:
				g.cb.emit(encUBFM(regX0, regX1, n-64, 63)) // lo = hi >> (n-64)
				g.cb.emit(encMOVZ(regX1, 0, 0))             // hi = 0
				g.store128(regX0, regX1, q.Dst)
			default: // n >= 128
				g.cb.emit(encMOVZ(regX0, 0, 0))
				g.cb.emit(encMOVZ(regX1, 0, 0))
				g.store128(regX0, regX1, q.Dst)
			}

		case IR128AShr:
			// Arithmetic right shift: hi half is sign-extended.
			n := q.Src2.IVal
			g.load128(q.Src1, regX0, regX1) // X0=lo, X1=hi
			switch {
			case n == 0:
				g.store128(regX0, regX1, q.Dst)
			case n == 64:
				g.cb.emit(encMOVreg(regX0, regX1))   // lo = hi
				g.cb.emit(encASR(regX1, regX1, 63))  // hi = sign bit
				g.store128(regX0, regX1, q.Dst)
			case n > 0 && n < 64:
				// lo = (lo >> n) | (hi << (64-n))
				// hi = hi >> n  (arithmetic)
				g.cb.emit(encUBFM(regX0, regX0, n, 63))      // lo = lo >> n (logical)
				g.cb.emit(encUBFM(regX2, regX1, n, n-1))     // X2 = hi << (64-n)
				g.cb.emit(encORR(regX0, regX0, regX2))        // lo |= X2
				g.cb.emit(encASR(regX1, regX1, n))            // hi = hi >> n (arithmetic)
				g.store128(regX0, regX1, q.Dst)
			default: // n >= 64
				g.cb.emit(encASR(regX0, regX1, 63)) // lo = sign bit
				g.cb.emit(encASR(regX1, regX1, 63)) // hi = sign bit
				g.store128(regX0, regX1, q.Dst)
			}

		case IR128FromU64:
			// 128-bit zero-extension of a 64-bit value.
			g.load(q.Src1, regX0)
			g.cb.emit(encMOVZ(regX1, 0, 0)) // hi = 0
			g.store128(regX0, regX1, q.Dst)

		case IR128FromI64:
			// 128-bit sign-extension of a 64-bit signed value.
			g.load(q.Src1, regX0)
			g.cb.emit(encASR(regX1, regX0, 63)) // hi = sign bit replicated
			g.store128(regX0, regX1, q.Dst)

		case IR64From128:
			// Narrow 128→64: take the lo half.
			g.load128(q.Src1, regX0, regX1)
			g.store(regX0, q.Dst)

		case IR128Eq:
			// (a_lo^b_lo)|(a_hi^b_hi) == 0
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encEOR(regX0, regX0, regX2))
			g.cb.emit(encEOR(regX1, regX1, regX3))
			g.cb.emit(encORR(regX0, regX0, regX1))
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emit(encCSET(regX0, condEQ))
			g.store(regX0, q.Dst)

		case IR128Ne:
			// (a_lo^b_lo)|(a_hi^b_hi) != 0
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encEOR(regX0, regX0, regX2))
			g.cb.emit(encEOR(regX1, regX1, regX3))
			g.cb.emit(encORR(regX0, regX0, regX1))
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emit(encCSET(regX0, condNE))
			g.store(regX0, q.Dst)

		// 128-bit unsigned comparisons.
		// Pattern: SUBS lo; SBCS hi; CSET cond.
		// For < and >= : no operand swap (a - b), CSET LO/HS.
		// For > and <= : swap operands (b - a), CSET LO/HS.
		case IR128ULt:
			g.emit128Cmp(q, false, condLO) // a < b: a-b, LO (C=0)
		case IR128ULe:
			g.emit128Cmp(q, true, condHS)  // a <= b: b-a, HS (C=1 = b>=a)
		case IR128UGt:
			g.emit128Cmp(q, true, condLO)  // a > b: b-a, LO (C=0 = b<a)
		case IR128UGe:
			g.emit128Cmp(q, false, condHS) // a >= b: a-b, HS (C=1)

		// 128-bit signed comparisons. Same swap pattern but with signed conditions.
		case IR128SLt:
			g.emit128Cmp(q, false, condLT) // a < b: a-b, LT (N≠V)
		case IR128SLe:
			g.emit128Cmp(q, true, condGE)  // a <= b: b-a, GE (N=V = b>=a)
		case IR128SGt:
			g.emit128Cmp(q, true, condLT)  // a > b: b-a, LT (N≠V = b<a)
		case IR128SGe:
			g.emit128Cmp(q, false, condGE) // a >= b: a-b, GE (N=V)

		case IRFrameAddr:
			// __builtin_frame_address(0) — return current frame pointer (X29/FP).
			g.cb.emit(encMOVreg(regX0, 29)) // MOV X0, X29 (FP register)
			g.store(regX0, q.Dst)

		case IRLabelAddr:
			// &&label — load PC-relative address of a user label.
			// Emits: ADR X0, gaston_fn_user_labelname
			g.cb.emitADR(regX0, g.irLabel(q.Extra))
			g.store(regX0, q.Dst)

		case IRIndirectJump:
			// goto *expr — load pointer from Src1 and branch to it.
			g.load(q.Src1, regX16) // X16 = IP0, intra-procedure scratch
			g.cb.emit(encBR(regX16))

		case IRStrAddr:
			// Load the address of a string literal via the pool.
			g.cb.emitLDRglobal(q.Extra)              // X9 = VA of string literal
			g.cb.emit(encMOVreg(regX0, regX9))       // X0 = X9
			g.store(regX0, q.Dst)

		case IRFieldLoad:
			g.load(q.Src1, regX0)
			g.loadMem(q.TypeHint, regX0, regX0, q.Src2.IVal)
			g.store(regX0, q.Dst)

		case IRFieldStore:
			g.load(q.Dst, regX0)
			g.load(q.Src1, regX1)
			g.storeMem(q.TypeHint, regX1, regX0, q.Src2.IVal)

		case IRFFieldLoad:
			g.load(q.Src1, regX0)
			g.fpLoadMem(q.TypeHint, 0, regX0, q.Src2.IVal)
			g.fpStore(0, q.Dst)

		case IRFFieldStore:
			g.load(q.Dst, regX0)
			g.fpLoad(q.Src1, 0)
			g.fpStoreMem(q.TypeHint, 0, regX0, q.Src2.IVal)

		// ── floating-point operations ────────────────────────────────────
		case IRFAdd:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFADDD(0, 0, 1))
			g.fpStore(0, q.Dst)
		case IRFSub:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFSUBD(0, 0, 1))
			g.fpStore(0, q.Dst)
		case IRFMul:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFMULD(0, 0, 1))
			g.fpStore(0, q.Dst)
		case IRFDiv:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFDIVD(0, 0, 1))
			g.fpStore(0, q.Dst)
		case IRFNeg:
			g.fpLoad(q.Src1, 0)
			g.cb.emit(encFNEGD(0, 0))
			g.fpStore(0, q.Dst)
		case IRFCopy:
			g.fpLoad(q.Src1, 0)
			g.fpStore(0, q.Dst)
		case IRFLt:
			g.emitFPCmpBool(q, condLT)
		case IRFLe:
			g.emitFPCmpBool(q, condLE)
		case IRFGt:
			g.emitFPCmpBool(q, condGT)
		case IRFGe:
			g.emitFPCmpBool(q, condGE)
		case IRFEq:
			g.emitFPCmpBool(q, condEQ)
		case IRFNe:
			g.emitFPCmpBool(q, condNE)
		case IRIntToDouble:
			g.load(q.Src1, regX0)
			g.cb.emit(encSCVTFD(0, regX0)) // SCVTF D0, X0
			g.fpStore(0, q.Dst)
		case IRDoubleToInt:
			g.fpLoad(q.Src1, 0)
			g.cb.emit(encFCVTZSD(regX0, 0)) // FCVTZS X0, D0
			g.store(regX0, q.Dst)
		case IRStructCopy:
			g.aggregateBase(q.Src1, 11)
			g.aggregateBase(q.Dst, 10)
			g.copyBlock(10, 11, q.Src2.IVal)

		case IRParam, IRFParam:
			g.pendingParams = append(g.pendingParams, paramArg{
				addr: q.Src1, typ: q.TypeHint, structTag: q.StructTag,
			})

		case IRCall:
			g.emitCall(q)

		case IRFMA:
			g.emitFMA(q)

		case IRVAStart:
			g.emitVAStart(q)

		case IRVAArg:
			g.emitVAArg(q)

		case IRAllocaAlloc:
			// alloca(size): allocate size bytes on the stack, 16-byte aligned.
			// Src1 = byte count. Dst = frame slot for base pointer.
			g.load(q.Src1, regX0)
			g.cb.emit(encADDimm(regX0, regX0, 15))         // X0 += 15 (round-up bias)
			g.cb.emitMOVimm(regX1, -16)                    // X1 = 0xFFFF…FFF0
			g.cb.emit(encAND(regX0, regX0, regX1))         // X0 &= ~15 (align to 16)
			g.cb.emit(encSUBext(regSP, regSP, regX0))      // SP -= aligned_size
			g.cb.emit(encADDimm(regX0, regSP, 0))          // X0 = SP (alloca base)
			g.store(regX0, q.Dst)                          // save base in FP-relative slot

		case IRBswap:
			g.load(q.Src1, regX0)
			switch q.TypeHint {
			case TypeUnsignedShort: // bswap16: REV16 W0, W0; zero-extend to 16 bits
				g.cb.emit(encREV16(regX0, regX0))
				g.cb.emit(encUXTH(regX0, regX0))
			case TypeUnsignedInt: // bswap32: REV W0, W0 (32-bit REV, auto zero-extends)
				g.cb.emit(encREV32(regX0, regX0))
			default: // bswap64: REV X0, X0
				g.cb.emit(encREV64(regX0, regX0))
			}
			g.store(regX0, q.Dst)

		case IRAddOverflow:
			// ADDS X2, X0, X1 — add and set flags; CSET X0, VS for overflow
			g.load(q.Src1, regX0)
			g.load(q.Src2, regX1)
			g.cb.emit(encADDS(regX2, regX0, regX1))        // X2 = a+b, sets V flag
			g.store(regX2, q.Dst)                          // sum → Dst temp
			g.cb.emit(encCSET(regX0, condVS))               // overflow = (V set)
			overflowAddr := IRAddr{Kind: AddrTemp, Name: q.Extra}
			g.store(regX0, overflowAddr)                    // overflow → Extra temp

		case IRSubOverflow:
			// SUBS X2, X0, X1 — subtract and set flags; CSET X0, VS for overflow
			g.load(q.Src1, regX0)
			g.load(q.Src2, regX1)
			g.cb.emit(encSUBS(regX2, regX0, regX1))        // X2 = a-b, sets V flag
			g.store(regX2, q.Dst)                          // difference → Dst temp
			g.cb.emit(encCSET(regX0, condVS))               // overflow = (V set)
			overflowAddr := IRAddr{Kind: AddrTemp, Name: q.Extra}
			g.store(regX0, overflowAddr)                    // overflow → Extra temp

		case IRMulOverflow:
			// MUL + SMULH for signed 64×64→128; overflow if hi != sign(lo)
			g.load(q.Src1, regX0)
			g.load(q.Src2, regX1)
			g.cb.emit(encMUL(regX2, regX0, regX1))         // X2 = lo product
			g.cb.emit(encSMULH(regX3, regX0, regX1))       // X3 = hi product (signed)
			g.store(regX2, q.Dst)                          // product → Dst temp
			g.cb.emit(encASR(regX4, regX2, 63))            // X4 = sign(lo) = lo>>63
			g.cb.emit(encEOR(regX3, regX3, regX4))         // X3 = hi ^ sign(lo)
			// overflow = (X3 != 0) — SUBS XZR, X3, XZR sets flags; CSET NE reads Z
			g.cb.emit(encSUBS(regXZR, regX3, regXZR))      // flags set by X3-0
			g.cb.emit(encCSET(regX0, condNE))               // X0 = (X3 != 0)
			overflowAddr := IRAddr{Kind: AddrTemp, Name: q.Extra}
			g.store(regX0, overflowAddr)                    // overflow → Extra temp

		case IRFIsNaN:
			// __builtin_isnan(x): 1 if x is NaN, else 0.
			// FCMP Dn, Dn sets V=1 (unordered) when x is NaN.
			g.fpLoad(q.Src1, 0)                       // D0 = x
			g.cb.emit(encFCMPD(0, 0))                 // FCMP D0, D0
			g.cb.emit(encCSET(regX0, condVS))         // CSET X0, VS (1 if NaN)
			g.store(regX0, q.Dst)

		case IRFIsInf:
			// __builtin_isinf(x): 1 if |x| == +inf, else 0.
			// FABS, then compare with +inf constant loaded from GP register.
			g.fpLoad(q.Src1, 0)                               // D0 = x
			g.cb.emit(encFABSD(0, 0))                         // FABS D0, D0  → |x|
			g.cb.emit(encMOVZ(regX0, 0x7FF0, 48))            // X0 = 0x7FF0000000000000 (+inf bits)
			g.cb.emit(encFMOVfromGP(1, regX0))               // FMOV D1, X0
			g.cb.emit(encFCMPD(0, 1))                         // FCMP D0, D1
			g.cb.emit(encCSET(regX0, condEQ))                 // CSET X0, EQ (1 if |x|==+inf)
			g.store(regX0, q.Dst)

		case IRFCopySign:
			// __builtin_copysign(mag, sgn): magnitude of Src1, sign of Src2.
			// Splice the sign bit of Src2 onto the magnitude of Src1 via integer ops.
			g.fpLoad(q.Src1, 0)                               // D0 = mag
			g.fpLoad(q.Src2, 1)                               // D1 = sgn
			g.cb.emit(encFMOVtoGP(regX0, 0))                 // X0 = bits(D0)
			g.cb.emit(encFMOVtoGP(regX1, 1))                 // X1 = bits(D1)
			g.cb.emit(encMOVZ(regX2, 0x8000, 48))            // X2 = sign bit mask (1<<63)
			g.cb.emit(encAND(regX1, regX1, regX2))           // X1 &= sign mask
			g.cb.emit(encMOVN(regX2, 0x8000, 48))            // X2 = ~(1<<63) = 0x7FFF...FFFF
			g.cb.emit(encAND(regX0, regX0, regX2))           // X0 &= ~sign (clear sign of mag)
			g.cb.emit(encORR(regX0, regX0, regX1))           // X0 = mag|sign
			g.cb.emit(encFMOVfromGP(0, regX0))               // FMOV D0, X0
			g.fpStore(0, q.Dst)

		case IRFuncAddr:
			// Load the virtual address of a named function from the literal pool into X0.
			// The pool entry holds the function's VA (patched in Phase 4).
			g.cb.emitLDRglobal(funcLabel(q.Extra)) // X9 = pool[funcLabel] = func VA
			g.cb.emit(encMOVreg(regX0, regX9))     // X0 = func VA
			g.store(regX0, q.Dst)

		case IRFuncPtrCall:
			g.emitCall(q)

		case IRReturn:
			g.emitReturn(q)
		}
	}
}

func (g *elfGen) emitArith(q Quad, enc func(rd, rn, rm int) uint32) {
	g.load(q.Src1, regX0)
	g.load(q.Src2, regX1)
	g.cb.emit(enc(regX0, regX0, regX1))
	g.store(regX0, q.Dst)
}

// emitMod emits: Dst = Src1 % Src2 using SDIV + MSUB.
func (g *elfGen) emitMod(q Quad) {
	g.load(q.Src1, regX0)                                 // X0 = a
	g.load(q.Src2, regX1)                                 // X1 = b
	g.cb.emit(encSDIV(regX2, regX0, regX1))              // X2 = a / b (signed)
	g.cb.emit(encMSUB(regX0, regX2, regX1, regX0))       // X0 = a - X2*b
	g.store(regX0, q.Dst)
}

// emitUMod emits: Dst = Src1 % Src2 (unsigned) using UDIV + MSUB.
func (g *elfGen) emitUMod(q Quad) {
	g.load(q.Src1, regX0)
	g.load(q.Src2, regX1)
	g.cb.emit(encUDIV(regX2, regX0, regX1))             // X2 = a / b (unsigned)
	g.cb.emit(encMSUB(regX0, regX2, regX1, regX0))      // X0 = a - X2*b
	g.store(regX0, q.Dst)
}

func (g *elfGen) emitCmpBool(q Quad, cond int) {
	g.load(q.Src1, regX0)
	g.load(q.Src2, regX1)
	g.cb.emit(encCMPreg(regX0, regX1))
	g.cb.emit(encCSET(regX0, cond))
	g.store(regX0, q.Dst)
}

// emit128Shl emits a 128-bit logical left shift by constant n (0 < n < 64).
// On entry: lo=regX0, hi=regX1. On exit: regX0=new lo, regX1=new hi.
// Uses regX2 as scratch.
func (g *elfGen) emit128Shl(lo, hi, n int) {
	// hi = (hi << n) | (lo >> (64-n))
	// lo = lo << n
	// LSL hi, hi, #n  = UBFM hi, hi, #(64-n), #(63-n)
	// LSR X2, lo, #(64-n) = UBFM X2, lo, #(64-n), #63
	// ORR hi, hi, X2
	// LSL lo, lo, #n  = UBFM lo, lo, #(64-n), #(63-n)
	g.cb.emit(encUBFM(hi, hi, 64-n, 63-n))           // hi = hi << n
	g.cb.emit(encUBFM(regX2, lo, 64-n, 63))          // X2 = lo >> (64-n)
	g.cb.emit(encORR(hi, hi, regX2))                  // hi |= X2
	g.cb.emit(encUBFM(lo, lo, 64-n, 63-n))           // lo = lo << n
}

// emit128LShr emits a 128-bit logical right shift by constant n (0 < n < 64).
// On entry: lo=regX0, hi=regX1. On exit: regX0=new lo, regX1=new hi.
// Uses regX2 as scratch.
func (g *elfGen) emit128LShr(lo, hi, n int) {
	// lo = (lo >> n) | (hi << (64-n))
	// hi = hi >> n
	// LSR lo, lo, #n    = UBFM lo, lo, #n, #63
	// LSL X2, hi, #(64-n) = UBFM X2, hi, #n, #(n-1)
	// ORR lo, lo, X2
	// LSR hi, hi, #n    = UBFM hi, hi, #n, #63
	g.cb.emit(encUBFM(lo, lo, n, 63))                 // lo = lo >> n
	g.cb.emit(encUBFM(regX2, hi, n, n-1))             // X2 = hi << (64-n)
	g.cb.emit(encORR(lo, lo, regX2))                  // lo |= X2
	g.cb.emit(encUBFM(hi, hi, n, 63))                 // hi = hi >> n
}

// emit128Cmp emits a branchless 128-bit comparison using SUBS + SBCS.
//
// For LT/LE (a < b, a <= b): compute a - b via SUBS a_lo, b_lo; SBCS a_hi, b_hi
//   Then CSET with LO/LS (unsigned) or LT/LE (signed).
//
// For GT/GE (a > b, a >= b): equivalent to b < a / b <= a, so swap operands:
//   SUBS b_lo, a_lo; SBCS b_hi, a_hi; CSET LO/LS (unsigned) or LT/LE (signed).
//
// swapOps: true for GT/GE (swap Src1 and Src2 before subtraction).
// finalCond: the ARM64 condition for the desired relation after the swap.
func (g *elfGen) emit128Cmp(q Quad, swapOps bool, finalCond int) {
	g.load128(q.Src1, regX0, regX1) // X0=a_lo, X1=a_hi
	g.load128(q.Src2, regX2, regX3) // X2=b_lo, X3=b_hi
	if swapOps {
		// Compute b - a: SUBS b_lo, a_lo; SBCS b_hi, a_hi
		g.cb.emit(encSUBS(regXZR, regX2, regX0))
		g.cb.emit(encSBCS(regXZR, regX3, regX1))
	} else {
		// Compute a - b: SUBS a_lo, b_lo; SBCS a_hi, b_hi
		g.cb.emit(encSUBS(regXZR, regX0, regX2))
		g.cb.emit(encSBCS(regXZR, regX1, regX3))
	}
	g.cb.emit(encCSET(regX0, finalCond))
	g.store(regX0, q.Dst)
}

// ── runtime helper functions ──────────────────────────────────────────────────


// sbrkGlobalName is the synthetic BSS global for sbrk's current program break.
const sbrkGlobalName = "sbrk_cur_brk"

// emitSbrkFn emits sbrk(X0 = increment) → X0 = old_break or (void*)-1.
//
// Uses the Linux brk syscall (214 on ARM64).  On the first call
// (sbrk_cur_brk == 0), discovers the current break via brk(0).
//
// Register plan:
//   X19 = increment (saved)
//   X20 = &sbrk_cur_brk
//   X21 = old_brk
func (g *elfGen) emitSbrkFn() {
	cb := g.cb
	cb.defineLabel("sbrk")

	// Prologue.
	cb.emit(encSUBimm(regSP, regSP, 48))
	cb.emit(encSTP(regFP, regLR, regSP, 0))
	cb.emit(encSTP(regX19, regX20, regSP, 16))
	cb.emit(encSTP(regX21, 22, regSP, 32))
	cb.emit(encADDimm(regFP, regSP, 0))

	cb.emit(encMOVreg(regX19, regX0)) // X19 = increment

	// X20 = &sbrk_cur_brk (from literal pool)
	cb.emitLDRglobal(sbrkGlobalName)
	cb.emit(encMOVreg(regX20, regX9))

	// X21 = *X20 = cur_brk
	cb.emit(encLDRuoff(regX21, regX20, 0))
	cb.emitCBNZ(regX21, "sbrk_have_brk")

	// First call: brk(0) → discover current break.
	cb.emit(encMOVZ(regX0, 0, 0))
	cb.emitMOVimm(regX8, 214)
	cb.emit(encSVC(0))
	cb.emitCBNZ(regX0, "sbrk_init_ok")
	// failure
	cb.emit(encMOVN(regX0, 0, 0)) // X0 = -1
	cb.emitB("sbrk_epilogue")

	cb.defineLabel("sbrk_init_ok")
	cb.emit(encMOVreg(regX21, regX0))       // X21 = discovered break
	cb.emit(encSTRuoff(regX21, regX20, 0))  // store it

	cb.defineLabel("sbrk_have_brk")
	// if (increment == 0) return cur_brk
	cb.emit(encMOVreg(regX0, regX21))       // X0 = cur_brk (return value)
	cb.emitCBZ(regX19, "sbrk_epilogue")

	// new_brk = cur_brk + increment
	cb.emit(encADDreg(regX0, regX21, regX19)) // X0 = new_brk (arg to brk)
	cb.emitMOVimm(regX8, 214)
	cb.emit(encSVC(0))
	// X0 = actual new break.  On Linux, if brk fails it returns the old break.
	// Success: X0 >= X21 + X19.
	cb.emit(encADDreg(regX1, regX21, regX19)) // X1 = requested new_brk
	cb.emit(encCMPreg(regX0, regX1))           // cmp X0, X1
	cb.emitBcond(condGE, "sbrk_ok")            // if actual >= requested, OK

	// failure: return -1
	cb.emit(encMOVN(regX0, 0, 0))
	cb.emitB("sbrk_epilogue")

	cb.defineLabel("sbrk_ok")
	cb.emit(encSTRuoff(regX0, regX20, 0))    // update sbrk_cur_brk = actual
	cb.emit(encMOVreg(regX0, regX21))        // return old_brk

	cb.defineLabel("sbrk_epilogue")
	cb.emit(encLDP(regX21, 22, regSP, 32))
	cb.emit(encLDP(regX19, regX20, regSP, 16))
	cb.emit(encLDP(regFP, regLR, regSP, 0))
	cb.emit(encADDimm(regSP, regSP, 48))
	cb.emit(encRET())
}

// emitPosixSyscalls emits thin wrappers for the POSIX syscalls that picolibc
// needs: read, write, open, close, lseek.  Each is a leaf function that loads
// the syscall number into X8 and executes SVC #0.  Arguments are already in
// X0-X2 per the AAPCS64 calling convention, matching the Linux syscall ABI.
func (g *elfGen) emitPosixSyscalls() {
	cb := g.cb

	// ssize_t read(int fd, void *buf, size_t count)  — syscall 63
	cb.defineLabel("read")
	cb.emitMOVimm(regX8, 63)
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// ssize_t write(int fd, const void *buf, size_t count)  — syscall 64
	cb.defineLabel("write")
	cb.emitMOVimm(regX8, 64)
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// int open(const char *pathname, int flags, int mode)  — syscall 56
	cb.defineLabel("open")
	// ARM64 Linux uses openat (56) with AT_FDCWD=-100 in X0, path in X1.
	// But glibc's open() wrapper uses openat internally.  For simplicity,
	// ARM64 Linux doesn't have a plain "open" syscall — it only has openat (56).
	// open(path, flags, mode) = openat(AT_FDCWD, path, flags, mode)
	cb.emit(encMOVreg(regX3, regX2))  // mode → X3
	cb.emit(encMOVreg(regX2, regX1))  // flags → X2
	cb.emit(encMOVreg(regX1, regX0))  // pathname → X1
	cb.emitMOVimm(regX0, 0)           // AT_FDCWD = -100
	cb.emit(encSUBimm(regX0, regX0, 100))
	cb.emitMOVimm(regX8, 56)          // openat
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// int close(int fd)  — syscall 57
	cb.defineLabel("close")
	cb.emitMOVimm(regX8, 57)
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// off_t lseek(int fd, off_t offset, int whence)  — syscall 62
	cb.defineLabel("lseek")
	cb.emitMOVimm(regX8, 62)
	cb.emit(encSVC(0))
	cb.emit(encRET())
}

// emitSetjmpFns emits setjmp and longjmp as inline ARM64 machine code.
//
// The jmp_buf layout matches picolibc's AArch64 definition (_JBLEN=22, _JBTYPE=long long,
// total 176 bytes).  Only integer callee-saved registers are saved; D8–D15 (slots 13–21)
// are reserved but not written because gaston-compiled code never keeps live values in
// those registers across function call boundaries.
//
// Offset layout (each slot is 8 bytes):
//   0: X19   8: X20   16: X21   24: X22   32: X23   40: X24
//  48: X25  56: X26   64: X27   72: X28   80: X29   88: X30/LR
//  96: SP
//
// See also: libc/setjmp_arm64.s — the canonical Plan 9 assembly source for this code.
func (g *elfGen) emitSetjmpFns() {
	cb := g.cb

	// setjmp(jmp_buf *env) → int
	// X0 = env pointer on entry; returns 0.
	cb.defineLabel("setjmp")
	cb.emit(encSTP(19, 20, regX0, 0))           // STP X19,X20,[X0,#0]
	cb.emit(encSTP(21, 22, regX0, 16))           // STP X21,X22,[X0,#16]
	cb.emit(encSTP(23, 24, regX0, 32))           // STP X23,X24,[X0,#32]
	cb.emit(encSTP(25, 26, regX0, 48))           // STP X25,X26,[X0,#48]
	cb.emit(encSTP(27, 28, regX0, 64))           // STP X27,X28,[X0,#64]
	cb.emit(encSTP(regFP, regLR, regX0, 80))     // STP X29,X30,[X0,#80] (FP, LR)
	cb.emit(encADDimm(regX1, regSP, 0))          // MOV X1, SP  (ADD X1, SP, #0)
	cb.emit(encSTRuoff(regX1, regX0, 96))        // STR X1,[X0,#96]  (save SP)
	cb.emitMOVimm(regX0, 0)                      // MOV X0, #0  (return 0)
	cb.emit(encRET())

	// longjmp(jmp_buf *env, int val)
	// X0 = env pointer, X1 = val; restores state and returns to setjmp caller.
	// If val == 0, returns 1 instead (setjmp must not return 0 on the longjmp path).
	cb.defineLabel("longjmp")
	cb.emit(encMOVreg(regX3, regX0))             // MOV X3, X0  (save env ptr)
	cb.emit(encMOVreg(regX2, regX1))             // MOV X2, X1  (save val)
	cb.emit(encLDP(19, 20, regX3, 0))            // LDP X19,X20,[X3,#0]
	cb.emit(encLDP(21, 22, regX3, 16))           // LDP X21,X22,[X3,#16]
	cb.emit(encLDP(23, 24, regX3, 32))           // LDP X23,X24,[X3,#32]
	cb.emit(encLDP(25, 26, regX3, 48))           // LDP X25,X26,[X3,#48]
	cb.emit(encLDP(27, 28, regX3, 64))           // LDP X27,X28,[X3,#64]
	cb.emit(encLDP(regFP, regLR, regX3, 80))     // LDP X29,X30,[X3,#80] (FP, LR)
	cb.emit(encLDRuoff(regX1, regX3, 96))        // LDR X1,[X3,#96]
	cb.emit(encADDimm(regSP, regX1, 0))          // MOV SP, X1  (ADD SP, X1, #0)
	// CBNZ X2, +2: if val != 0, skip the "use 1" instruction.
	// imm19=2 means jump 2 words forward (target is the MOV X0, X2 after the MOVZ).
	cb.emit(encCBNZ(regX2, 2))                   // CBNZ X2, done
	cb.emitMOVimm(regX2, 1)                      // MOV X2, #1  (val was 0; substitute 1)
	// done:
	cb.emit(encMOVreg(regX0, regX2))             // MOV X0, X2  (return val)
	cb.emit(encRET())
}

