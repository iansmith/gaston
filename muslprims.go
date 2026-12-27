// muslprims.go — machine-code routines the linker supplies in musl link mode.
//
// musl's aarch64 port writes a small set of primitives in assembly: inline asm
// in the arch headers plus a few .s files. From before gaston had an assembler,
// third-party/musl/overlay/arch/aarch64 declares those primitives as ordinary
// extern functions and the linker emits their bodies from this table
// (design/musl-support-plan.md, decisions D3, D4 and E2). The same goes for the
// functions of src/math/aarch64, C files that consist of one inline asm each.
//
// To add a routine, append a muslPrim: its names, the symbols its body branches
// to, and an emit function. Selection, archive resolution, layout and symbol
// binding need no further changes.
//
// The routines that stand for a source file of musl have the instructions gcc
// makes of it, word for word (TestMuslPrimsMatchSource).
package main

import (
	"debug/elf"
	"fmt"
)

// muslEntry is the program entry point; it is always needed in musl mode.
const muslEntry = "_start"

// muslStartC is what the _start shim calls; musl's crt1.o defines it.
const muslStartC = "_start_c"

// muslPrim is one linker-emitted routine.
type muslPrim struct {
	name string
	// aliases are further names of the routine's first instruction.
	aliases []string
	// inner lists the global labels that the body itself defines.
	inner []string
	// refs lists the global symbols the body branches to via emitB/emitBL.
	// They take part in archive resolution and must be defined at link time.
	refs []string
	// emit appends the body. The name label is already defined. Labels local
	// to the body must come from primLabel so they cannot collide with C names.
	emit func(cb *codeBuilder)
}

// symbols returns every global symbol the routine defines.
func (p *muslPrim) symbols() []string {
	return append(append([]string{p.name}, p.aliases...), p.inner...)
}

// primLabel names a branch target local to one routine's body.
func primLabel(prim, local string) string { return ".L" + prim + "." + local }

var muslPrims = buildMuslPrims()

func buildMuslPrims() []muslPrim {
	prims := []muslPrim{
		// Replaces crt_arch.h. The original also loads &_DYNAMIC into x1, which
		// only the dynamic and static-PIE entry points read.
		{name: muslEntry, refs: []string{"_start_c"}, emit: func(cb *codeBuilder) {
			cb.emit(encMOVZ(regFP, 0, 0))
			cb.emit(encMOVZ(regLR, 0, 0))
			cb.emit(encADDimm(regX0, regSP, 0)) // mov x0, sp
			cb.emit(encANDimmAlign16(regSP, regX0))
			cb.emitB("_start_c")
		}},
	}

	// long __syscallN(long n, long a, ...): C passes n in x0 and the arguments
	// from x1; the kernel takes n in x8 and the arguments from x0. It preserves
	// every register except x0.
	for nargs := 0; nargs <= 6; nargs++ {
		nargs := nargs
		prims = append(prims, muslPrim{
			name: fmt.Sprintf("__syscall%d", nargs),
			emit: func(cb *codeBuilder) {
				cb.emit(encMOVreg(regX8, regX0))
				for i := 0; i < nargs; i++ {
					cb.emit(encMOVreg(i, i+1))
				}
				cb.emit(encSVC(0))
				cb.emit(encRET())
			},
		})
	}

	prims = append(prims, mathPrims()...)

	return append(prims,
		// int a_cas(volatile int *p, int t, int s)
		muslPrim{name: "a_cas", emit: func(cb *codeBuilder) {
			retry, fail := primLabel("a_cas", "retry"), primLabel("a_cas", "fail")
			cb.defineLabel(retry)
			cb.emit(encLDAXRW(regX8, regX0))
			cb.emit(encCMPregW(regX8, regX1))
			cb.emitBcond(condNE, fail)
			cb.emit(encSTLXRW(regX9, regX2, regX0))
			cb.emitCBNZ(regX9, retry)
			cb.emit(encSXTW(regX0, regX8))
			cb.emit(encRET())
			cb.defineLabel(fail)
			cb.emit(encDMBISH())
			cb.emit(encSXTW(regX0, regX8))
			cb.emit(encRET())
		}},
		// void *a_cas_p(volatile void *p, void *t, void *s)
		muslPrim{name: "a_cas_p", emit: func(cb *codeBuilder) {
			retry, fail := primLabel("a_cas_p", "retry"), primLabel("a_cas_p", "fail")
			cb.defineLabel(retry)
			cb.emit(encLDAXR(regX8, regX0))
			cb.emit(encCMPreg(regX8, regX1))
			cb.emitBcond(condNE, fail)
			cb.emit(encSTLXR(regX9, regX2, regX0))
			cb.emitCBNZ(regX9, retry)
			cb.emit(encMOVreg(regX0, regX8))
			cb.emit(encRET())
			cb.defineLabel(fail)
			cb.emit(encDMBISH())
			cb.emit(encMOVreg(regX0, regX8))
			cb.emit(encRET())
		}},
		rmw32Prim("a_swap", func(rd, _, v int) uint32 { return encMOVreg(rd, v) }),
		rmw32Prim("a_fetch_add", encADDreg),
		rmw32Prim("a_fetch_and", encAND),
		rmw32Prim("a_fetch_or", encORR),
		rmw64Prim("a_and_64", encAND),
		rmw64Prim("a_or_64", encORR),
		// void a_barrier(void)
		muslPrim{name: "a_barrier", emit: func(cb *codeBuilder) {
			cb.emit(encDMBISH())
			cb.emit(encRET())
		}},
		// int a_ctz_64(uint64_t x)
		muslPrim{name: "a_ctz_64", emit: func(cb *codeBuilder) {
			cb.emit(encRBIT(regX0, regX0))
			cb.emit(encCLZ(regX0, regX0))
			cb.emit(encRET())
		}},
		// int a_clz_64(uint64_t x)
		muslPrim{name: "a_clz_64", emit: func(cb *codeBuilder) {
			cb.emit(encCLZ(regX0, regX0))
			cb.emit(encRET())
		}},
		// uintptr_t __get_tp(void)
		muslPrim{name: "__get_tp", emit: func(cb *codeBuilder) {
			cb.emit(encMRSTPIDR(regX0))
			cb.emit(encRET())
		}},
		// int __set_thread_area(void *p)
		muslPrim{name: "__set_thread_area", emit: func(cb *codeBuilder) {
			cb.emit(encMSRTPIDR(regX0))
			cb.emit(encMOVZW(regX0, 0))
			cb.emit(encRET())
		}},
		// crti/crtn assemble _init and _fini from .init/.fini fragments; with no
		// such fragments they only build and tear down a frame.
		muslPrim{name: "_init", emit: func(cb *codeBuilder) { cb.emit(encRET()) }},
		muslPrim{name: "_fini", emit: func(cb *codeBuilder) { cb.emit(encRET()) }},

		// int setjmp(jmp_buf): the layout of __jb is x19-x30 at 0, sp at 104 and
		// d8-d15 at 112.
		muslPrim{name: "setjmp", aliases: []string{"_setjmp", "__setjmp"}, emit: func(cb *codeBuilder) {
			for r := 19; r <= 29; r += 2 {
				cb.emit(encSTP(r, r+1, regX0, (r-19)*8))
			}
			cb.emit(encADDimm(regX2, regSP, 0))
			cb.emit(encSTRuoff(regX2, regX0, 104))
			for d := 8; d <= 14; d += 2 {
				cb.emit(encSTPD(d, d+1, regX0, 112+(d-8)*8))
			}
			cb.emit(encMOVZ(regX0, 0, 0))
			cb.emit(encRET())
		}},
		// _Noreturn void longjmp(jmp_buf, int val)
		muslPrim{name: "longjmp", aliases: []string{"_longjmp"}, emit: func(cb *codeBuilder) {
			for r := 19; r <= 29; r += 2 {
				cb.emit(encLDP(r, r+1, regX0, (r-19)*8))
			}
			cb.emit(encLDRuoff(regX2, regX0, 104))
			cb.emit(encADDimm(regSP, regX2, 0))
			for d := 8; d <= 14; d += 2 {
				cb.emit(encLDPD(d, d+1, regX0, 112+(d-8)*8))
			}
			cb.emit(encCMPimmW(regX1, 0))
			cb.emit(encCSINCW(regX0, regX1, regXZR, condNE))
			cb.emit(encBR(regLR))
		}},
		// int sigsetjmp(sigjmp_buf, int save): keep the return address and x19 in
		// the buffer, so that both the direct and the longjmp return of setjmp
		// continue in __sigsetjmp_tail, which saves or restores the mask.
		muslPrim{name: "sigsetjmp", aliases: []string{"__sigsetjmp"}, refs: []string{"setjmp", "__sigsetjmp_tail"},
			emit: func(cb *codeBuilder) {
				cb.emitCBZ(regX1, "setjmp")
				cb.emit(encSTRuoff(regLR, regX0, 176))
				cb.emit(encSTRuoff(regX19, regX0, 192))
				cb.emit(encMOVreg(regX19, regX0))
				cb.emitBL("setjmp")
				cb.emit(encMOVregW(regX1, regX0))
				cb.emit(encMOVreg(regX0, regX19))
				cb.emit(encLDRuoff(regLR, regX0, 176))
				cb.emit(encLDRuoff(regX19, regX0, 192))
				cb.emitB("__sigsetjmp_tail")
			}},
		// The signal trampoline: rt_sigreturn does not return.
		muslPrim{name: "__restore", aliases: []string{"__restore_rt"}, emit: func(cb *codeBuilder) {
			emitSyscallNr(cb, sysRtSigreturn)
		}},
		// pid_t vfork(void): clone(CLONE_VM|CLONE_VFORK|SIGCHLD, 0). It must not
		// use the stack, which the child shares.
		muslPrim{name: "vfork", refs: []string{"__syscall_ret"}, emit: func(cb *codeBuilder) {
			cb.emit(encMOVZ(regX8, sysClone, 0))
			cb.emit(encMOVZ(regX0, 0x4111, 0))
			cb.emit(encMOVZ(regX1, 0, 0))
			cb.emit(encSVC(0))
			cb.emitB("__syscall_ret")
		}},
		// int __clone(int (*func)(void *), void *stack, int flags, void *arg,
		//             pid_t *ptid, void *tls, pid_t *ctid)
		muslPrim{name: "__clone", emit: func(cb *codeBuilder) {
			child := primLabel("__clone", "child")
			cb.emit(encANDimmAlign16(regX1, regX1))
			cb.emit(encSTPpre(regX0, regX3, regX1, -16))
			cb.emit(encMOVregW(regX0, regX2))
			for i := 2; i <= 4; i++ {
				cb.emit(encMOVreg(i, i+2))
			}
			emitSyscallNr(cb, sysClone)
			cb.emitCBZ(regX0, child)
			cb.emit(encRET())
			cb.defineLabel(child)
			cb.emit(encLDPpost(regX1, regX0, regSP, 16))
			cb.emit(encBLR(regX1))
			emitSyscallNr(cb, sysExit)
		}},
		// _Noreturn void __unmapself(void *base, size_t size): a thread cannot
		// return from unmapping its own stack, so exit follows directly.
		muslPrim{name: "__unmapself", emit: func(cb *codeBuilder) {
			emitSyscallNr(cb, sysMunmap)
			emitSyscallNr(cb, sysExit)
		}},
		// long __syscall_cp_asm(volatile int *cancel, long nr, long a, ... long f).
		// cancel_handler (pthread_cancel.c) compares the interrupted pc with the
		// labels: from __cp_begin up to __cp_end the syscall has not completed.
		muslPrim{name: "__syscall_cp_asm", aliases: []string{"__cp_begin"}, inner: []string{"__cp_end", "__cp_cancel"},
			refs: []string{"__cancel"}, emit: func(cb *codeBuilder) {
				cb.emit(encLDRWuoff(regX0, regX0, 0))
				cb.emitCBNZW(regX0, "__cp_cancel")
				cb.emit(encMOVreg(regX8, regX1))
				for i := 0; i < 6; i++ {
					cb.emit(encMOVreg(i, i+2))
				}
				cb.emit(encSVC(0))
				cb.defineLabel("__cp_end")
				cb.emit(encRET())
				cb.defineLabel("__cp_cancel")
				cb.emitB("__cancel")
			}},

		// fenv.s. The exception flags are FPSR bits 0-4, the rounding mode FPCR
		// bits 22-23; fenv_t is {fpcr, fpsr}.
		muslPrim{name: "fegetround", emit: func(cb *codeBuilder) {
			cb.emit(encMRS(regX0, sysFPCR))
			cb.emit(encANDimmW(regX0, regX0, immW0xc00000))
			cb.emit(encRET())
		}},
		muslPrim{name: "__fesetround", emit: func(cb *codeBuilder) {
			cb.emit(encMRS(regX1, sysFPCR))
			cb.emit(encANDimmW(regX1, regX1, immWnot0xc00000))
			cb.emit(encORRW(regX1, regX1, regX0))
			cb.emit(encMSR(sysFPCR, regX1))
			cb.emit(encMOVZW(regX0, 0))
			cb.emit(encRET())
		}},
		muslPrim{name: "fetestexcept", emit: func(cb *codeBuilder) {
			cb.emit(encANDimmW(regX0, regX0, immW0x1f))
			cb.emit(encMRS(regX1, sysFPSR))
			cb.emit(encANDW(regX0, regX0, regX1))
			cb.emit(encRET())
		}},
		fpsrPrim("feclearexcept", encBICW),
		fpsrPrim("feraiseexcept", encORRW),
		muslPrim{name: "fegetenv", emit: func(cb *codeBuilder) {
			cb.emit(encMRS(regX1, sysFPCR))
			cb.emit(encMRS(regX2, sysFPSR))
			cb.emit(encSTPW(regX1, regX2, regX0, 0))
			cb.emit(encMOVZW(regX0, 0))
			cb.emit(encRET())
		}},
		// int fesetenv(const fenv_t *): FE_DFL_ENV is (fenv_t *)-1.
		muslPrim{name: "fesetenv", emit: func(cb *codeBuilder) {
			set := primLabel("fesetenv", "set")
			cb.emit(encMOVZ(regX1, 0, 0))
			cb.emit(encMOVZ(regX2, 0, 0))
			cb.emit(encCMNimm(regX0, 1))
			cb.emitBcond(condEQ, set)
			cb.emit(encLDPW(regX1, regX2, regX0, 0))
			cb.defineLabel(set)
			cb.emit(encMSR(sysFPCR, regX1))
			cb.emit(encMSR(sysFPSR, regX2))
			cb.emit(encMOVZW(regX0, 0))
			cb.emit(encRET())
		}},
	)
}

// Linux AArch64 syscall numbers used by the routines.
const (
	sysExit        = 93
	sysRtSigreturn = 139
	sysMunmap      = 215
	sysClone       = 220
)

// emitSyscallNr emits the syscall nr with the arguments already in place.
func emitSyscallNr(cb *codeBuilder, nr int) {
	cb.emit(encMOVZ(regX8, nr, 0))
	cb.emit(encSVC(0))
}

// emitCBNZW emits CBNZ Wt, label.
func (cb *codeBuilder) emitCBNZW(rt int, label string) {
	cb.fixups = append(cb.fixups, branchFixup{len(cb.instrs), label, fixCBNZ})
	cb.emit(encCBNZW(rt, 0))
}

// mathPrims returns the functions of src/math/aarch64, each for double and, with
// the suffix f, for float.
func mathPrims() []muslPrim {
	var prims []muslPrim
	for _, double := range []bool{true, false} {
		add := func(name string, words ...uint32) {
			if !double {
				name += "f"
			}
			prims = append(prims, muslPrim{name: name, emit: func(cb *codeBuilder) {
				for _, w := range words {
					cb.emit(w)
				}
				cb.emit(encRET())
			}})
		}
		// T name(T x)
		for _, fn := range []struct {
			name string
			op   uint32
		}{
			{"ceil", fpFRINTP}, {"floor", fpFRINTM}, {"trunc", fpFRINTZ}, {"round", fpFRINTA},
			{"rint", fpFRINTX}, {"nearbyint", fpFRINTI}, {"fabs", fpFABS}, {"sqrt", fpFSQRT},
		} {
			add(fn.name, encFP1(fn.op, double, 0, 0))
		}
		// long lrint(T x), long lround(T x) and the same for long long. The
		// rounding of lrint is that of rint, which also raises inexact.
		for _, l := range []string{"l", "ll"} {
			add(l+"rint", encFP1(fpFRINTX, double, 0, 0), encFP1(fpFCVTZS, double, regX0, 0))
			add(l+"round", encFP1(fpFCVTAS, double, regX0, 0))
		}
		// T name(T x, T y): a NaN argument yields the other one.
		add("fmax", encFP2(fpFMAXNM, double, 0, 0, 1))
		add("fmin", encFP2(fpFMINNM, double, 0, 0, 1))
		// T fma(T x, T y, T z)
		if double {
			add("fma", encFMADDD(0, 0, 1, 2))
		} else {
			add("fma", encFMADDS(0, 0, 1, 2))
		}
	}
	return prims
}

// fpsrPrim builds "int name(int excepts)": combine the exception flags with
// FPSR and return 0.
func fpsrPrim(name string, op func(rd, rn, rm int) uint32) muslPrim {
	return muslPrim{name: name, emit: func(cb *codeBuilder) {
		cb.emit(encANDimmW(regX0, regX0, immW0x1f))
		cb.emit(encMRS(regX1, sysFPSR))
		cb.emit(op(regX1, regX1, regX0))
		cb.emit(encMSR(sysFPSR, regX1))
		cb.emit(encMOVZW(regX0, 0))
		cb.emit(encRET())
	}}
}

// rmw32Prim builds "int name(volatile int *p, int v)": atomically store
// op(old, v) and return old. The result is sign-extended to 64 bits.
func rmw32Prim(name string, op func(rd, old, v int) uint32) muslPrim {
	return muslPrim{name: name, emit: func(cb *codeBuilder) {
		retry := primLabel(name, "retry")
		cb.defineLabel(retry)
		cb.emit(encLDAXRW(regX8, regX0))
		cb.emit(op(regX9, regX8, regX1))
		cb.emit(encSTLXRW(regX16, regX9, regX0))
		cb.emitCBNZ(regX16, retry)
		cb.emit(encSXTW(regX0, regX8))
		cb.emit(encRET())
	}}
}

// rmw64Prim builds "void name(volatile uint64_t *p, uint64_t v)": atomically
// store op(old, v).
func rmw64Prim(name string, op func(rd, old, v int) uint32) muslPrim {
	return muslPrim{name: name, emit: func(cb *codeBuilder) {
		retry := primLabel(name, "retry")
		cb.defineLabel(retry)
		cb.emit(encLDAXR(regX8, regX0))
		cb.emit(op(regX9, regX8, regX1))
		cb.emit(encSTLXR(regX16, regX9, regX0))
		cb.emitCBNZ(regX16, retry)
		cb.emit(encRET())
	}}
}

// isUndefRef reports whether sym is a named reference to a symbol that its
// object does not define. Weak references count: they bind to a definition
// that is present, they just do not require one.
func isUndefRef(sym lnkSym) bool {
	return (sym.binding == elf.STB_GLOBAL || sym.binding == elf.STB_WEAK) &&
		sym.secName == "" && sym.name != ""
}

// selectMuslPrims returns, in table order, the routines that objs (or another
// selected routine) reference and that no object defines. The entry point is
// always referenced.
func selectMuslPrims(objs []*objFile, startFiles bool) []muslPrim {
	return selectPrimsOf(muslPrims, objs, startFiles)
}

// selectPrimsOf is selectMuslPrims for any table of routines.
func selectPrimsOf(table []muslPrim, objs []*objFile, startFiles bool) []muslPrim {
	defined := make(map[string]bool)
	var work []string
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if isLinkableDef(sym) {
				defined[sym.name] = true
			} else if isUndefRef(sym) {
				work = append(work, sym.name)
			}
		}
	}
	// The shim is wanted unless there are to be no start files, and then still
	// for a crt1.o that was named.
	if startFiles || defined[muslStartC] {
		work = append(work, muslEntry)
	}
	byName := make(map[string]int, len(table)) // symbol → index
	for i, p := range table {
		for _, name := range p.symbols() {
			byName[name] = i
		}
	}
	needed := make([]bool, len(table))
	for len(work) > 0 {
		name := work[0]
		work = work[1:]
		i, ok := byName[name]
		if !ok || defined[name] || needed[i] {
			continue
		}
		needed[i] = true
		work = append(work, table[i].refs...)
	}
	var out []muslPrim
	for i, p := range table {
		if needed[i] {
			out = append(out, p)
		}
	}
	return out
}

// fenvPrims are the routines that the default link mode supplies too: what
// <fenv.h> needs to reach FPCR and FPSR.
var fenvPrims = map[string]bool{
	"fegetround": true, "__fesetround": true, "fetestexcept": true,
	"feclearexcept": true, "feraiseexcept": true, "fegetenv": true, "fesetenv": true,
}

// selectFenvPrims returns the routines of fenvPrims that objs need.
func selectFenvPrims(objs []*objFile) []muslPrim {
	var out []muslPrim
	for _, p := range selectMuslPrims(objs, true) {
		if fenvPrims[p.name] {
			out = append(out, p)
		}
	}
	return out
}

// emitMuslPrims emits the routines at the start of the program's code.
func emitMuslPrims(prims []muslPrim) *codeBuilder {
	cb := newCodeBuilder(nil)
	for _, p := range prims {
		cb.defineLabel(p.name)
		for _, alias := range p.aliases {
			cb.defineLabel(alias)
		}
		p.emit(cb)
	}
	return cb
}
