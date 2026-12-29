// arm64.go — Plan 9 ARM64 code generator for gaston.
//
// Calling convention: AAPCS64 (Linux ARM64 ABI)
//   Arguments:    R0–R7 (first 8 integers or pointers)
//   Return value: R0
//   Callee-saves: R19–R28, R29 (FP), R30 (LR)
//   Caller-saved: R0–R17 (we only use R0–R2 as scratch)
//   SP must be 16-byte aligned at every BL instruction.
//
// Stack frame layout (AAPCS64 frame record at bottom):
//   RSP+0          saved R29 (FP) — frame record low word
//   RSP+8          saved R30 (LR) — frame record high word
//   R29 = RSP      (frame pointer points at frame record)
//   RSP+16 ..      params (8 bytes each, even array params which are pointers)
//   RSP+16+8*np .. local scalars (8 bytes each)
//                  local arrays (size*8 bytes each, contiguous)
//   ...            temporaries (8 bytes each)
//   Frame padded to 16-byte alignment.
//
// Generated symbol names: gaston_<funcname> for functions,
//                         gaston_<varname> for globals.
// Built-in I/O: gaston_input() and gaston_output(int64) must be provided
//               by the linking Go package (see runtime interface comment below).
package main

import (
	"fmt"
	"io"
	"math"
	"strings"
)

// frame holds the computed stack layout for one function.
type frame struct {
	offsets   map[string]int  // name → byte offset from RSP (or RFP when hasVLA)
	isArrPtr  map[string]bool // true if the name is a VLA: its slot holds the array's address
	isArrBase map[string]bool // true if the slot is an aggregate or 128-bit integer
	kind      map[string]TypeKind // declared kind of a scalar variable; a temporary has none and uses 8 bytes
	hasVLA    bool            // true if function contains any VLA — use FP-relative addressing
	frameSize int
	align     int // of the frame: 16, or more if a local variable needs it
	entrySP   int // if align > 16: offset of the slot with the value of SP on entry
	shadow    map[string]int // with frameCheck: a second slot for each temporary that shares one

	// Variadic functions (varargs.go).
	grSave int          // save area for X0-X7: the last 64 bytes of the frame
	vrSave int          // save area for V0-V7
	named  argAllocator // state after the named parameters
}

// paramArg is one pending call argument (accumulated between IRParam/IRFParam and IRCall).
type paramArg struct {
	addr      IRAddr
	isFP      bool   // true → FP argument (goes to F0–F7); false → integer (goes to R0–R7)
	isStruct  bool   // true → struct-by-value argument
	typ       TypeKind // type the argument is passed as (ELF backend)
	unnamed   bool     // it is one of those that the "..." of a variadic function takes
	structTag string // non-empty when isStruct: struct type name for size dispatch
}

// arm64Gen emits Plan 9 ARM64 assembly for an IRProgram.
type arm64Gen struct {
	w             io.Writer
	pendingParams []paramArg // params accumulate before each IRCall
	localLabelN   int        // counter for synthetic comparison labels
	structDefs    map[string]*StructDef // struct type definitions (for struct-return size dispatch)
	globalKind    map[string]TypeKind   // declared kind of each global scalar
}

// genARM64 is the entry point: writes a complete .s file to w.
// checkPlan9 reports the first construct whose calling convention this backend
// does not implement: it has no variadic functions, stack arguments or
// homogeneous floating-point aggregates, and no struct results of calls
// through pointers.
func checkPlan9(irp *IRProgram) error {
	if len(irp.FileAsm) > 0 {
		return fmt.Errorf("-asm: asm at file scope is not supported")
	}
	for _, g := range irp.Globals {
		if g.IsThread {
			return fmt.Errorf("-asm: %s: thread-local storage is not supported", g.Name)
		}
		if out, _ := chunkOutput(g.SectionName); isPointerArray(out) {
			return fmt.Errorf("-asm: %s: constructors and destructors are not supported", g.SectionName)
		}
	}
	for _, fn := range irp.Funcs {
		if fn.IsVariadic {
			return fmt.Errorf("-asm: %s: variadic functions are not supported", fn.Name)
		}
		if fn.nest != nil && fn.nest.parent != nil {
			return fmt.Errorf("-asm: %s: nested functions are not supported", fn.Name)
		}
		if fn.Align > funcAlign {
			return fmt.Errorf("-asm: %s: alignment %d of a function is not supported", fn.Name, fn.Align)
		}
		for _, loc := range fn.Locals {
			if loc.Align > 16 {
				return fmt.Errorf("-asm: %s: alignment %d of local '%s' is not supported", fn.Name, loc.Align, loc.Name)
			}
		}
		var alloc argAllocator
		if fn.ReturnType == TypeQuad {
			return fmt.Errorf("-asm: %s: long double of 128 bits is not supported", fn.Name)
		}
		use := func(t TypeKind, tag string) error {
			if t == TypeQuad {
				return fmt.Errorf("-asm: %s: long double of 128 bits is not supported", fn.Name)
			}
			if isHalf(t) {
				return fmt.Errorf("-asm: %s: the floating types of 16 bits are not supported", fn.Name)
			}
			at := abiArgType(t, tag, irp.StructDefs)
			if t == TypeStruct && at.fp {
				return fmt.Errorf("-asm: %s: struct %s passed in FP registers is not supported", fn.Name, writtenTag(tag))
			}
			if alloc.next(at).onStack {
				return fmt.Errorf("-asm: %s: arguments on the stack are not supported", fn.Name)
			}
			return nil
		}
		for i, t := range fn.ParamType {
			if err := use(t, fn.ParamStructTag[i]); err != nil {
				return err
			}
		}
		if fn.ReturnType == TypeStruct && abiTypeOf(TypeStruct, fn.ReturnStructTag, irp.StructDefs).fp {
			return fmt.Errorf("-asm: %s: struct %s returned in FP registers is not supported", fn.Name, writtenTag(fn.ReturnStructTag))
		}
		alloc = argAllocator{}
		for _, q := range fn.Quads {
			switch q.Op {
			case IRAsm:
				return fmt.Errorf("-asm: %s: inline asm is not supported", fn.Name)
			case IRFFieldLoad, IRFFieldStore, IRFRound, IRFAdd, IRFSub, IRFMul, IRFDiv, IRIntToDouble, IRUintToDouble:
				if isHalf(q.TypeHint) {
					return fmt.Errorf("-asm: %s: the floating types of 16 bits are not supported", fn.Name)
				}
			case IRParam, IRFParam:
				if err := use(q.TypeHint, q.StructTag); err != nil {
					return err
				}
			case IRCall, IRFuncPtrCall:
				alloc = argAllocator{}
				if q.TypeHint == TypeStruct &&
					(q.Op == IRFuncPtrCall || abiTypeOf(TypeStruct, q.StructTag, irp.StructDefs).fp) {
					return fmt.Errorf("-asm: %s: this struct-returning call is not supported", fn.Name)
				}
			case IRVAArg:
				return fmt.Errorf("-asm: %s: va_arg is not supported", fn.Name)
			case IRSimd:
				return fmt.Errorf("-asm: %s: vectors are not supported", fn.Name)
			case IRFMA:
				return fmt.Errorf("-asm: %s: __builtin_fma is not supported", fn.Name)
			case IRAtomicLoad, IRAtomicStore, IRAtomicRMW, IRAtomicCAS, IRBarrier:
				return fmt.Errorf("-asm: %s: the atomic builtins are not supported", fn.Name)
			case IRSaveRegs, IRRestoreRegs, IRLongjmp:
				return fmt.Errorf("-asm: %s: __builtin_setjmp and __builtin_longjmp are not supported", fn.Name)
			}
		}
	}
	return nil
}

// genARM64 is the entry point: writes a complete .s file to w.
func genARM64(irp *IRProgram, w io.Writer) {
	g := &arm64Gen{w: w, structDefs: irp.StructDefs, globalKind: globalKinds(irp)}

	g.line("// Code generated by gaston — C-minus → ARM64 Plan 9 assembler")
	g.line("// DO NOT EDIT")
	g.line("//")
	g.line("// Runtime interface (provide these in Go):")
	g.line("//   func gaston_input() int64            // reads one integer from stdin")
	g.line("//   func gaston_output(v int64)           // writes one integer to stdout")
	g.line("//   func gaston_main()                    // call to run the program")
	g.line("#include \"textflag.h\"")
	g.line("")

	// Global variable declarations.
	for _, gbl := range irp.Globals {
		g.linef("GLOBL gaston_%s(SB), NOPTR, $%d", gbl.Name, gbl.Size)
	}
	if len(irp.Globals) > 0 {
		g.line("")
	}

	// String literal rodata (Plan 9: DATA + GLOBL).
	for _, sl := range irp.StrLits {
		content := sl.Content + "\x00" // NUL-terminate
		g.linef("GLOBL gaston_%s(SB), RODATA, $%d", sl.Label, len(content))
		for i := 0; i < len(content); i++ {
			g.linef("DATA gaston_%s+%d(SB)/1, $0x%02X", sl.Label, i, content[i])
		}
	}
	if len(irp.StrLits) > 0 {
		g.line("")
	}

	// FP constant literal pool (Plan 9: DATA + GLOBL, 8 bytes each).
	for _, fc := range irp.FConsts {
		bits := math.Float64bits(fc.Value.float64())
		g.linef("GLOBL gaston_%s(SB), RODATA, $8", fc.Label)
		g.linef("DATA gaston_%s+0(SB)/8, $0x%016X", fc.Label, bits)
	}
	if len(irp.FConsts) > 0 {
		g.line("")
	}

	// Functions.
	for _, fn := range irp.Funcs {
		g.genFunc(fn, irp.StructDefs)
	}
}

// ── helpers ──────────────────────────────────────────────────────────────────

func (g *arm64Gen) line(s string)                        { fmt.Fprintln(g.w, s) }
func (g *arm64Gen) linef(f string, a ...interface{})     { fmt.Fprintf(g.w, f+"\n", a...) }
func (g *arm64Gen) insn(s string)                        { fmt.Fprintln(g.w, "\t"+s) }
func (g *arm64Gen) insnf(f string, a ...interface{})     { fmt.Fprintf(g.w, "\t"+f+"\n", a...) }

func (g *arm64Gen) newCmpLabel(fn *IRFunc) string {
	l := fmt.Sprintf("gaston_%s_cmp%d", fn.Name, g.localLabelN)
	g.localLabelN++
	return l
}

// ── frame layout ─────────────────────────────────────────────────────────────

// globalKinds returns the declared kind of each global that is a scalar held in
// a register. Aggregates and 16-byte scalars but the default long double are left out.
func globalKinds(irp *IRProgram) map[string]TypeKind {
	kinds := make(map[string]TypeKind)
	for _, gbl := range irp.Globals {
		if _, scalar := scalarSize(gbl.Type); scalar && !isWide(gbl.Type) {
			kinds[gbl.Name] = gbl.Type
		}
	}
	return kinds
}

func buildFrame(fn *IRFunc) *frame {
	f := &frame{
		offsets:   make(map[string]int),
		isArrPtr:  make(map[string]bool),
		isArrBase: make(map[string]bool),
		kind:      make(map[string]TypeKind),
		hasVLA:    fn.HasVLA,
	}
	offset := 16 // RSP+0 = LR, RSP+8 = FP, locals start at 16.

	// Parameters get 8-byte slots, except structs and 16-byte scalars, whose
	// storage is in fn.Locals.
	for i, name := range fn.Params {
		if size, _ := scalarSize(fn.ParamType[i]); fn.ParamType[i] == TypeStruct || size == 16 {
			continue
		}
		f.kind[name] = fn.ParamType[i]
		f.offsets[name] = offset
		offset += 8
	}

	// A frame aligned to more than SP is starts at an unknown distance below the
	// caller's, which emitPrologue saves.
	f.align = 16
	for _, loc := range fn.Locals {
		f.align = max(f.align, loc.Align)
	}
	if f.align > 16 {
		f.entrySP = offset
		offset += 8
	}

	// Local variables. Slots are whole 8-byte words, so that temporaries stay
	// aligned and a struct can be passed in registers. The compiler's own
	// temporaries that are not needed at the same time share theirs
	// (frameshare.go), after the storage of everything else.
	lives := sharedLives(fn)
	shared := make(map[string]bool, len(lives))
	for _, l := range lives {
		shared[l.name] = true
	}
	for _, loc := range fn.Locals {
		if !shared[loc.Name] {
			align := loc.Align
			if align < 8 {
				align = 8
			}
			offset = alignUp(offset, align)
			f.offsets[loc.Name] = offset
			offset += alignUp(loc.Size, 8)
		}
		switch {
		case loc.IsVLA:
			f.isArrPtr[loc.Name] = true
		case loc.Inline:
			f.isArrBase[loc.Name] = true
		default:
			f.kind[loc.Name] = loc.Type
		}
	}

	// The temporaries that share nothing: scan all quads.
	for _, q := range fn.Quads {
		for _, addr := range [3]IRAddr{q.Dst, q.Src1, q.Src2} {
			if addr.Kind == AddrTemp && !shared[addr.Name] {
				if _, seen := f.offsets[addr.Name]; !seen {
					f.offsets[addr.Name] = offset
					offset += 8
				}
			}
		}
	}
	places, top := placeLives(lives, offset)
	for name, off := range places {
		f.offsets[name] = off
	}
	offset = top
	if frameCheck {
		offset = f.addShadows(lives, offset)
	}

	// 16-byte alignment.
	if offset%16 != 0 {
		offset += 16 - (offset % 16)
	}
	if fn.IsVariadic && !targetSystem.variadicOnStack {
		f.vrSave = offset
		f.grSave = offset + vrSaveBytes
		offset = f.grSave + grSaveBytes
	}
	f.frameSize = offset
	return f
}

// ── function emission ─────────────────────────────────────────────────────────

func (g *arm64Gen) genFunc(fn *IRFunc, structDefs map[string]*StructDef) {
	f := buildFrame(fn)
	g.localLabelN = 0

	g.linef("// func %s(%s)", fn.Name, paramSig(fn))
	g.linef("TEXT gaston_%s(SB), NOSPLIT, $0", fn.Name)

	// Prologue (AAPCS64): allocate frame, establish frame record, copy args.
	g.insnf("SUB $%d, RSP, RSP", f.frameSize)
	g.insn("MOVD R29, 0(RSP)")   // save FP  (frame record low word)
	g.insn("MOVD R30, 8(RSP)")   // save LR  (frame record high word)
	g.insn("MOVD RSP, R29")      // FP = SP  (frame pointer chain)
	iIdx := 0
	fIdx := 0
	for i, name := range fn.Params {
		if iIdx >= 8 && fIdx >= 8 {
			break
		}
		pt := TypeInt
		if i < len(fn.ParamType) {
			pt = fn.ParamType[i]
		}
		if pt == TypeStruct {
			off := f.offsets[name]
			tag := ""
			if i < len(fn.ParamStructTag) {
				tag = fn.ParamStructTag[i]
			}
			var size int
			if sd, ok := g.structDefs[tag]; ok {
				size = sd.mustSize()
			}
			switch {
			case size <= 8:
				g.insnf("MOVD R%d, %d(RSP)", iIdx, off)
				iIdx++
			case size <= 16:
				g.insnf("MOVD R%d, %d(RSP)", iIdx, off)
				g.insnf("MOVD R%d, %d(RSP)", iIdx+1, off+8)
				iIdx += 2
			default:
				g.insnf("MOVD R%d, R9", iIdx) // R9 = caller's pointer
				g.copyMem("RSP", off, "R9", 0, size)
				iIdx++
			}
		} else if isFPType(pt) {
			// Non-variadic FP params arrive in D0-D7 (AAPCS64).
			g.fpStoreMem(pt, fmt.Sprintf("F%d", fIdx), fmt.Sprintf("%d(RSP)", f.offsets[name]))
			fIdx++
		} else {
			g.insnf("MOVD R%d, %d(RSP)", iIdx, f.offsets[name])
			iIdx++
		}
	}
	// Struct return (>16 bytes): X8 holds the caller's destination pointer on entry.
	// Save it before any inner call can clobber it.
	if fn.ReturnStructTag != "" {
		if sd, ok := g.structDefs[fn.ReturnStructTag]; ok && sd.mustSize() > 16 {
			if off, ok2 := f.offsets["__x8_save"]; ok2 {
				g.insnf("MOVD R8, %d(RSP)", off)
			}
		}
	}
	g.line("")

	// Instruction stream.
	for qi, q := range fn.Quads {
		_ = qi
		switch q.Op {
		case IREnter:
			// Prologue already emitted above.

		case IRLabel:
			g.linef("gaston_%s_%s:", fn.Name, q.Extra)

		case IRJump:
			g.insnf("B gaston_%s_%s", fn.Name, q.Extra)

		case IRTrap:
			g.insn("BRK $1000")

		case IRFrameAddr:
			// __builtin_frame_address(0) — return current frame pointer.
			g.insn("MOVD R29, R0") // FP (R29) → R0
			g.emit_store(f, "R0", q.Dst)

		case IRLabelAddr:
			// &&label — load PC-relative address of user label into temp.
			g.insnf("ADR R0, gaston_%s_%s", fn.Name, q.Extra)
			g.emit_store(f, "R0", q.Dst)

		case IRIndirectJump:
			// goto *expr — branch to address in register.
			g.emit_load(f, q.Src1, "R0")
			g.insn("JMP (R0)")

		case IRJumpT:
			g.emit_load(f, q.Src1, "R0")
			g.insn("CMP $0, R0")
			g.insnf("BNE gaston_%s_%s", fn.Name, q.Extra)

		case IRJumpF:
			g.emit_load(f, q.Src1, "R0")
			g.insn("CMP $0, R0")
			g.insnf("BEQ gaston_%s_%s", fn.Name, q.Extra)

		case IRCopy:
			g.emit_load(f, q.Src1, "R0")
			g.emit_store(f, "R0", q.Dst)

		case IRAdd:
			g.emitArith(f, q, "ADD")
		case IRSub:
			g.emitArith(f, q, "SUB")
		case IRMul:
			g.emitArith(f, q, "MUL")
		case IRDiv:
			g.emitArith(f, q, "SDIV")
		case IRMod:
			g.emitMod(f, q)
		case IRUDiv:
			g.emitArith(f, q, "UDIV")
		case IRUMod:
			g.emitUMod(f, q)
		case IRBitAnd:
			g.emitArith(f, q, "AND")
		case IRBitOr:
			g.emitArith(f, q, "ORR")
		case IRBitXor:
			g.emitArith(f, q, "EOR")
		case IRShl:
			g.emitArith(f, q, "LSL")
		case IRShr:
			g.emitArith(f, q, "ASR")
		case IRUShr:
			g.emitArith(f, q, "LSR")
		case IRBitNot:
			g.emit_load(f, q.Src1, "R0")
			g.insn("MVN R0, R0")
			g.extend("R0", q.TypeHint)
			g.emit_store(f, "R0", q.Dst)

		case IRLt:
			g.emitCmpBool(f, fn, q, "BLT")
		case IRLe:
			g.emitCmpBool(f, fn, q, "BLE")
		case IRGt:
			g.emitCmpBool(f, fn, q, "BGT")
		case IRGe:
			g.emitCmpBool(f, fn, q, "BGE")
		case IREq:
			g.emitCmpBool(f, fn, q, "BEQ")
		case IRNe:
			g.emitCmpBool(f, fn, q, "BNE")
		case IRULt:
			g.emitCmpBool(f, fn, q, "BLO")
		case IRULe:
			g.emitCmpBool(f, fn, q, "BLS")
		case IRUGt:
			g.emitCmpBool(f, fn, q, "BHI")
		case IRUGe:
			g.emitCmpBool(f, fn, q, "BHS")

		case IRGetAddr:
			g.structBase(f, q.Src1, "R0")
			g.emit_store(f, "R0", q.Dst)
		case IRAddrOf:
			g.storageAddr(f, q.Src1, "R0")
			g.emit_store(f, "R0", q.Dst)

		case IRSignExtend, IRZeroExtend:
			g.emit_load(f, q.Src1, "R0")
			op := map[int]string{8: "XTB", 16: "XTH", 32: "XTW"}[q.Src2.IVal]
			if q.Op == IRSignExtend {
				g.insnf("S%s R0, R0", op)
			} else {
				g.insnf("U%s R0, R0", op)
			}
			g.emit_store(f, "R0", q.Dst)

		case IRStrAddr:
			// Plan 9 path: load address of a rodata symbol.
			g.insnf("MOVD $gaston_%s(SB), R0", q.Extra)
			g.emit_store(f, "R0", q.Dst)

		// ── floating-point operations ────────────────────────────────────
		case IRFAdd:
			g.emitFPArith(f, q, "FADDD")
		case IRFSub:
			g.emitFPArith(f, q, "FSUBD")
		case IRFMul:
			g.emitFPArith(f, q, "FMULD")
		case IRFDiv:
			g.emitFPArith(f, q, "FDIVD")

		case IRFNeg:
			g.emit_fp_load(f, q.Src1, "F0")
			g.insn("FNEGD F0, F0")
			g.emit_fp_store(f, "F0", q.Dst)

		case IRFCopy:
			g.emit_fp_load(f, q.Src1, "F0")
			g.emit_fp_store(f, "F0", q.Dst)

		case IRFLt:
			g.emitFPCmpBool(f, fn, q, "BMI") // unlike BLT, false when unordered
		case IRFLe:
			g.emitFPCmpBool(f, fn, q, "BLS") // unlike BLE, false when unordered
		case IRFGt:
			g.emitFPCmpBool(f, fn, q, "BGT")
		case IRFGe:
			g.emitFPCmpBool(f, fn, q, "BGE")
		case IRFEq:
			g.emitFPCmpBool(f, fn, q, "BEQ")
		case IRFNe:
			g.emitFPCmpBool(f, fn, q, "BNE")

		case IRIntToDouble, IRUintToDouble:
			g.emit_load(f, q.Src1, "R0")
			op := "SCVTF"
			if q.Op == IRUintToDouble {
				op = "UCVTF"
			}
			if q.TypeHint == TypeFloat {
				g.insnf("%sS R0, F0", op) // one rounding, straight to single
				g.insn("FCVTSD F0, F0")
			} else {
				g.insnf("%sD R0, F0", op)
			}
			g.emit_fp_store(f, "F0", q.Dst)

		case IRDoubleToInt:
			g.emit_fp_load(f, q.Src1, "F0")
			switch {
			case q.TypeHint == TypeUnsignedLong:
				g.insn("FCVTZUD F0, R0")
			case !isNarrowInt(q.TypeHint):
				g.insn("FCVTZSD F0, R0")
			case isUnsignedType(q.TypeHint):
				g.insn("FCVTZUDW F0, R0")
			default:
				g.insn("FCVTZSDW F0, R0")
			}
			g.extend("R0", q.TypeHint)
			g.emit_store(f, "R0", q.Dst)

		case IRFRound:
			g.emit_fp_load(f, q.Src1, "F0")
			g.fpRound()
			g.emit_fp_store(f, "F0", q.Dst)

		case IRStructCopy:
			g.structBase(f, q.Src1, "R9")
			g.structBase(f, q.Dst, "R10")
			g.copyMem("R10", 0, "R9", 0, q.copyCount())

		case IRParam:
			if q.TypeHint == TypeStruct {
				g.pendingParams = append(g.pendingParams, paramArg{
					addr: q.Src1, isStruct: true, structTag: q.StructTag,
				})
			} else {
				g.pendingParams = append(g.pendingParams, paramArg{addr: q.Src1, isFP: false})
			}

		case IRFParam:
			g.pendingParams = append(g.pendingParams, paramArg{addr: q.Src1, isFP: true})

		case IRCall:
			g.emitCall(f, fn, q)

		case IRFieldLoad:
			g.emit_load(f, q.Src1, "R0")
			g.loadMem(q.TypeHint, fmt.Sprintf("%d(R0)", q.Src2.IVal), "R0")
			g.emit_store(f, "R0", q.Dst)

		case IRFFieldLoad:
			g.emit_load(f, q.Src1, "R0")
			g.fpLoadMem(q.TypeHint, fmt.Sprintf("%d(R0)", q.Src2.IVal), "F0")
			g.emit_fp_store(f, "F0", q.Dst)

		case IRFieldStore:
			g.emit_load(f, q.Dst, "R0")
			g.emit_load(f, q.Src1, "R2")
			g.storeMem(q.TypeHint, "R2", fmt.Sprintf("%d(R0)", q.Src2.IVal))

		case IRFFieldStore:
			g.emit_load(f, q.Dst, "R0")
			g.emit_fp_load(f, q.Src1, "F0")
			g.fpStoreMem(q.TypeHint, "F0", fmt.Sprintf("%d(R0)", q.Src2.IVal))

		case IRFuncAddr:
			// Load the virtual address of a named function into a temporary.
			// Plan 9 ARM64: MOVD $gaston_name(SB), R0
			g.insnf("MOVD $gaston_%s(SB), R0", q.Extra)
			g.emit_store(f, "R0", q.Dst)

		case IRFuncPtrCall:
			// Call through a function pointer.
			// First flush pending args into R0–R7 / F0–F7, then load the
			// function pointer into R16 (scratch register), then CALL (R16).
			iIdx, fIdx := 0, 0
			for _, p := range g.pendingParams {
				if p.isFP {
					if fIdx < 8 {
						g.emit_fp_load(f, p.addr, fmt.Sprintf("F%d", fIdx))
						fIdx++
					}
				} else {
					if iIdx < 8 {
						g.emit_load(f, p.addr, fmt.Sprintf("R%d", iIdx))
						iIdx++
					}
				}
			}
			g.pendingParams = g.pendingParams[:0]
			g.emit_load(f, q.Src1, "R16")
			g.insn("CALL (R16)")
			if q.Dst.Kind != AddrNone {
				if isFPType(q.TypeHint) {
					g.emit_fp_store(f, "F0", q.Dst)
				} else {
					g.extend("R0", q.TypeHint)
					g.emit_store(f, "R0", q.Dst)
				}
			}

		case IRReturn:
			if q.TypeHint == TypeStruct && q.StructTag != "" {
				g.emitStructReturn(f, q)
			} else {
				if q.Src1.Kind != AddrNone {
					if isFPType(fn.ReturnType) {
						g.emit_fp_load(f, q.Src1, "F0")
					} else {
						g.emit_load(f, q.Src1, "R0")
					}
				}
				g.emitEpilogue(f)
			}

		default:
			panic(fmt.Sprintf("arm64 Plan 9 backend: opcode %v not supported (in %s)", q.Op, fn.Name))
		}
	}

	g.line("")
}

// extend makes the low bits of reg a canonical value of integer type t; see
// elfGen.extend.
func (g *arm64Gen) extend(reg string, t TypeKind) {
	size, ok := scalarSize(t)
	if !ok || size >= 8 {
		return
	}
	op := map[int]string{1: "XTB", 2: "XTH", 4: "XTW"}[size]
	if isSignedMem(t) {
		op = "S" + op
	} else {
		op = "U" + op
	}
	g.insnf("%s %s, %s", op, reg, reg)
}

// fpRound rounds the double in F0 to single precision.
func (g *arm64Gen) fpRound() {
	g.insn("FCVTDS F0, F0")
	g.insn("FCVTSD F0, F0")
}

// ── load / store helpers ──────────────────────────────────────────────────────

// movOp returns the move instruction for an integer of the given kind. The
// signed forms sign-extend when they load.
func movOp(kind TypeKind, load bool) string {
	size, ok := scalarSize(kind)
	if !ok || size > 8 {
		panic(fmt.Sprintf("arm64: memory access of kind %v", kind))
	}
	op := map[int]string{1: "MOVB", 2: "MOVH", 4: "MOVW", 8: "MOVD"}[size]
	if load && size < 8 && !isSignedMem(kind) {
		op += "U"
	}
	return op
}

func (g *arm64Gen) loadMem(kind TypeKind, mem, reg string) {
	g.insnf("%s %s, %s", movOp(kind, true), mem, reg)
}

func (g *arm64Gen) storeMem(kind TypeKind, reg, mem string) {
	g.insnf("%s %s, %s", movOp(kind, false), reg, mem)
}

// fpLoadMem loads a floating-point object as a double. A long double holds a
// double in its low 8 bytes and zero in the rest.
func (g *arm64Gen) fpLoadMem(kind TypeKind, mem, freg string) {
	if kind == TypeFloat {
		g.insnf("FMOVS %s, %s", mem, freg)
		g.insnf("FCVTSD %s, %s", freg, freg)
		return
	}
	g.insnf("FMOVD %s, %s", mem, freg)
}

// fpStoreMem stores the double in freg as a floating-point object. It destroys
// freg if kind is TypeFloat.
func (g *arm64Gen) fpStoreMem(kind TypeKind, freg, mem string) {
	switch kind {
	case TypeFloat:
		g.insnf("FCVTDS %s, %s", freg, freg)
		g.insnf("FMOVS %s, %s", freg, mem)
	case TypeLongDouble: // writing the double cleared the upper half
		g.insnf("FMOVQ %s, %s", freg, mem)
	default:
		g.insnf("FMOVD %s, %s", freg, mem)
	}
}

// copyMem copies size bytes between two registers' targets through R11.
func (g *arm64Gen) copyMem(dst string, dstOff int, src string, srcOff, size int) {
	off := 0
	for _, kind := range []TypeKind{TypeLong, TypeUnsignedInt, TypeUnsignedShort, TypeUnsignedChar} {
		for unit, _ := scalarSize(kind); size-off >= unit; off += unit {
			g.loadMem(kind, fmt.Sprintf("%d(%s)", srcOff+off, src), "R11")
			g.storeMem(kind, "R11", fmt.Sprintf("%d(%s)", dstOff+off, dst))
		}
	}
}

// slot returns the memory operand of a temporary or named variable and the kind
// that its accesses have: the declared type of a scalar variable, or def.
func (g *arm64Gen) slot(f *frame, addr IRAddr, def TypeKind) (mem string, kind TypeKind) {
	kinds := f.kind
	mem = fmt.Sprintf("%d(RSP)", f.offsets[addr.Name])
	if addr.Kind == AddrGlobal {
		kinds = g.globalKind
		mem = fmt.Sprintf("gaston_%s(SB)", addr.Name)
	} else if _, ok := f.offsets[addr.Name]; !ok {
		panic(fmt.Sprintf("arm64: no frame slot for %q", addr.Name))
	}
	if k, ok := kinds[addr.Name]; ok {
		return mem, k
	}
	return mem, def
}

// emit_load loads the value of addr into reg.
func (g *arm64Gen) emit_load(f *frame, addr IRAddr, reg string) {
	switch addr.Kind {
	case AddrConst:
		g.insnf("MOVD $%d, %s", addr.IVal, reg)
	case AddrTemp, AddrLocal, AddrGlobal:
		mem, kind := g.slot(f, addr, TypeLong)
		g.loadMem(kind, mem, reg)
	default:
		panic(fmt.Sprintf("arm64: integer load of operand kind %v", addr.Kind))
	}
}

// emit_store stores reg into dst.
func (g *arm64Gen) emit_store(f *frame, reg string, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		mem, kind := g.slot(f, dst, TypeLong)
		g.storeMem(kind, reg, mem)
	}
}

// emit_fp_load loads an FP value into fpreg (e.g. "F0") as a double.
func (g *arm64Gen) emit_fp_load(f *frame, addr IRAddr, fpreg string) {
	switch addr.Kind {
	case AddrFConst:
		g.insnf("FMOVD gaston_%s(SB), %s", addr.Name, fpreg)
	case AddrTemp, AddrLocal, AddrGlobal:
		mem, kind := g.slot(f, addr, TypeDouble)
		g.fpLoadMem(kind, mem, fpreg)
	default:
		panic(fmt.Sprintf("arm64: floating-point load of operand kind %v", addr.Kind))
	}
}

// emit_fp_store stores the double in fpreg into dst.
func (g *arm64Gen) emit_fp_store(f *frame, fpreg string, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		mem, kind := g.slot(f, dst, TypeDouble)
		g.fpStoreMem(kind, fpreg, mem)
	}
}

// ── FP arithmetic / comparison ────────────────────────────────────────────────

// emitFPArith emits: Dst = Src1 op Src2 using F0, F1.
// Plan 9 ARM64 ternary form: OP Fm, Fn, Fd  means  Fd = Fn OP Fm
func (g *arm64Gen) emitFPArith(f *frame, q Quad, op string) {
	g.emit_fp_load(f, q.Src1, "F0") // F0 = Src1
	g.emit_fp_load(f, q.Src2, "F1") // F1 = Src2
	g.insnf("%s F1, F0, F0", op)    // F0 = F0 op F1
	if q.TypeHint == TypeFloat {
		g.fpRound()
	}
	g.emit_fp_store(f, "F0", q.Dst)
}

// emitFPCmpBool emits: Dst = (Src1 bop Src2) as integer 0 or 1.
// FCMPD F1, F0 computes F0 − F1 and sets NZCV.
func (g *arm64Gen) emitFPCmpBool(f *frame, fn *IRFunc, q Quad, bop string) {
	g.emit_fp_load(f, q.Src1, "F0")
	g.emit_fp_load(f, q.Src2, "F1")
	if q.signalsNaN() {
		g.insn("FCMPED F1, F0")
	} else {
		g.insn("FCMPD F1, F0")
	}

	trueL := g.newCmpLabel(fn)
	endL := g.newCmpLabel(fn)

	g.insnf("%s %s", bop, trueL)
	g.insn("MOVD $0, R0")
	g.insnf("B %s", endL)
	g.linef("%s:", trueL)
	g.insn("MOVD $1, R0")
	g.linef("%s:", endL)
	g.emit_store(f, "R0", q.Dst)
}

// ── arithmetic ───────────────────────────────────────────────────────────────

// emitArith emits: Dst = Src1 op Src2 using R0, R1.
// Plan 9 ARM64: OP Rm, Rn, Rd  means  Rd = Rn OP Rm
func (g *arm64Gen) emitArith(f *frame, q Quad, op string) {
	g.emit_load(f, q.Src1, "R0") // R0 = Src1
	g.emit_load(f, q.Src2, "R1") // R1 = Src2
	g.insnf("%s R1, R0, R0", op) // R0 = R0 op R1
	g.extend("R0", q.TypeHint)
	g.emit_store(f, "R0", q.Dst)
}

// emitMod emits: Dst = Src1 % Src2 using SDIV + MUL + SUB.
func (g *arm64Gen) emitMod(f *frame, q Quad) {
	g.emit_load(f, q.Src1, "R0")  // R0 = a
	g.emit_load(f, q.Src2, "R1")  // R1 = b
	g.insn("SDIV R1, R0, R2")     // R2 = a / b (signed)
	g.insn("MUL  R1, R2, R2")     // R2 = quotient * b
	g.insn("SUB  R2, R0, R0")     // R0 = a - quotient*b
	g.emit_store(f, "R0", q.Dst)
}

// emitUMod emits: Dst = Src1 % Src2 (unsigned) using UDIV + MUL + SUB.
func (g *arm64Gen) emitUMod(f *frame, q Quad) {
	g.emit_load(f, q.Src1, "R0")  // R0 = a
	g.emit_load(f, q.Src2, "R1")  // R1 = b
	g.insn("UDIV R1, R0, R2")     // R2 = a / b (unsigned)
	g.insn("MUL  R1, R2, R2")     // R2 = quotient * b
	g.insn("SUB  R2, R0, R0")     // R0 = a - quotient*b
	g.emit_store(f, "R0", q.Dst)
}

// ── comparisons ──────────────────────────────────────────────────────────────

// emitCmpBool emits: Dst = (Src1 branchOp Src2) as 0 or 1.
//
// After CMP R1, R0 (computes R0 − R1):
//   BLT → true if R0 < R1  (Src1 < Src2)
//   BLE → true if R0 ≤ R1
//   etc.
func (g *arm64Gen) emitCmpBool(f *frame, fn *IRFunc, q Quad, bop string) {
	g.emit_load(f, q.Src1, "R0")
	g.emit_load(f, q.Src2, "R1")
	g.insn("CMP R1, R0")

	trueL := g.newCmpLabel(fn)
	endL := g.newCmpLabel(fn)

	g.insnf("%s %s", bop, trueL)
	g.insn("MOVD $0, R0")
	g.insnf("B %s", endL)
	g.linef("%s:", trueL)
	g.insn("MOVD $1, R0")
	g.linef("%s:", endL)
	g.emit_store(f, "R0", q.Dst)
}

// ── addresses ─────────────────────────────────────────────────────────────────

// storageAddr loads the address of the storage of addr into reg.
func (g *arm64Gen) storageAddr(f *frame, addr IRAddr, reg string) {
	if addr.Kind == AddrGlobal {
		g.insnf("MOVD $gaston_%s(SB), %s", addr.Name, reg)
		return
	}
	g.insnf("ADD $%d, RSP, %s", f.offsets[addr.Name], reg)
}

// structBase loads the address of an aggregate into reg. An operand naming an
// aggregate stands for its address; any other operand is a value holding the
// address.
func (g *arm64Gen) structBase(f *frame, addr IRAddr, reg string) {
	inline := false
	switch addr.Kind {
	case AddrGlobal:
		_, scalar := g.globalKind[addr.Name]
		inline = !scalar
	case AddrLocal, AddrTemp:
		inline = f.isArrBase[addr.Name]
	}
	if inline {
		g.storageAddr(f, addr, reg)
	} else {
		g.emit_load(f, addr, reg)
	}
}

// ── function calls ────────────────────────────────────────────────────────────

// emitCall emits argument moves and a CALL instruction, storing the result.
// Integer params go into R0–R7; FP params go into F0–F7 (separate counters,
// per AAPCS64: each class has its own next-register index).
func (g *arm64Gen) emitCall(f *frame, fn *IRFunc, q Quad) {
	iIdx, fIdx := 0, 0
	for _, p := range g.pendingParams {
		if p.isStruct {
			sd := g.structDefs[p.structTag]
			size := 0
			if sd != nil {
				size = sd.mustSize()
			}
			switch {
			case size <= 8:
				g.structBase(f, p.addr, "R9")
				g.insnf("MOVD (R9), R%d", iIdx)
				iIdx++
			case size <= 16:
				g.structBase(f, p.addr, "R9")
				g.insnf("MOVD (R9), R%d", iIdx)
				g.insnf("MOVD 8(R9), R%d", iIdx+1)
				iIdx += 2
			default:
				// p.addr is inline frame storage; its address IS the caller-owned copy
				g.structBase(f, p.addr, fmt.Sprintf("R%d", iIdx))
				iIdx++
			}
		} else if p.isFP {
			if fIdx >= 8 {
				g.insn("// WARNING: >8 FP args, extra dropped")
				continue
			}
			g.emit_fp_load(f, p.addr, fmt.Sprintf("F%d", fIdx))
			fIdx++
		} else {
			if iIdx >= 8 {
				g.insn("// WARNING: >8 int args, extra dropped")
				continue
			}
			g.emit_load(f, p.addr, fmt.Sprintf("R%d", iIdx))
			iIdx++
		}
	}
	g.pendingParams = g.pendingParams[:0]

	// Struct-returning call: set X8 (>16 bytes) or unpack X0/X1 after BL (≤16 bytes).
	if q.TypeHint == TypeStruct && q.StructTag != "" {
		sd := g.structDefs[q.StructTag]
		size := 0
		if sd != nil {
			size = sd.mustSize()
		}
		if size > 16 {
			// X8 = destination address; callee writes through it.
			g.structBase(f, q.Src2, "R8")
		}
		g.insnf("CALL gaston_%s(SB)", q.Extra)
		if size <= 8 {
			g.structBase(f, q.Src2, "R9") // recompute dest (X8–X17 may be clobbered)
			g.insn("MOVD R0, (R9)")
		} else if size <= 16 {
			g.structBase(f, q.Src2, "R9")
			g.insn("MOVD R0, (R9)")
			g.insn("MOVD R1, 8(R9)")
		}
		// size > 16: callee wrote through X8 already; nothing to do.
		return
	}

	switch q.Extra {
	case "input":
		g.insn("CALL gaston_input(SB)")
	case "output":
		g.insn("CALL gaston_output(SB)")
	case "print_char":
		g.insn("CALL gaston_print_char(SB)")
	case "print_string":
		g.insn("CALL gaston_print_string(SB)")
	default:
		g.insnf("CALL gaston_%s(SB)", q.Extra)
	}

	if q.Dst.Kind != AddrNone {
		if isFPType(q.TypeHint) {
			g.emit_fp_store(f, "F0", q.Dst)
		} else {
			g.extend("R0", q.TypeHint)
			g.emit_store(f, "R0", q.Dst)
		}
	}
}

// emitEpilogue restores the frame record, deallocates the frame, and returns.
func (g *arm64Gen) emitEpilogue(f *frame) {
	g.insn("MOVD 0(RSP), R29")   // restore FP
	g.insn("MOVD 8(RSP), R30")   // restore LR
	g.insnf("ADD $%d, RSP, RSP", f.frameSize)
	g.insn("RET")
}

// emitStructReturn handles IRReturn when TypeHint == TypeStruct.
// q.Src1 names the local struct variable to return; q.StructTag names the type.
// AAPCS64 rules:
//   ≤  8 bytes → X0 = first 8-byte word
//   ≤ 16 bytes → X0 = first word, X1 = second word
//   > 16 bytes → caller put destination in X8; copy all words through it
func (g *arm64Gen) emitStructReturn(f *frame, q Quad) {
	sd := g.structDefs[q.StructTag]
	size := 0
	if sd != nil {
		size = sd.mustSize()
	}
	// R9 = base address of source struct
	g.structBase(f, q.Src1, "R9")
	switch {
	case size <= 8:
		g.insn("MOVD (R9), R0")
	case size <= 16:
		g.insn("MOVD (R9), R0")
		g.insn("MOVD 8(R9), R1")
	default:
		// Reload the caller's destination pointer that was saved on entry.
		if off, ok := f.offsets["__x8_save"]; ok {
			g.insnf("MOVD %d(RSP), R8", off)
		}
		g.copyMem("R8", 0, "R9", 0, size)
	}
	g.emitEpilogue(f)
}

// ── utilities ─────────────────────────────────────────────────────────────────

func paramSig(fn *IRFunc) string {
	if len(fn.Params) == 0 {
		return "void"
	}
	parts := make([]string, len(fn.Params))
	for i, name := range fn.Params {
		if i < len(fn.ParamType) && fn.ParamType[i] == TypeIntArray {
			parts[i] = "int " + name + "[]"
		} else {
			parts[i] = "int " + name
		}
	}
	return strings.Join(parts, ", ")
}
