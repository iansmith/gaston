// muslprims.go — machine-code routines the linker supplies in musl link mode.
//
// musl's aarch64 port writes a small set of primitives in assembly: inline asm
// in the arch headers plus a few .s files. gaston has no assembler, so
// third-party/musl/overlay/arch/aarch64 declares those primitives as ordinary
// extern functions and the linker emits their bodies from this table
// (design/musl-support-plan.md, decisions D3, D4 and E2).
//
// To add a routine, append a muslPrim: its name, the symbols its body branches
// to, and an emit function. Selection, archive resolution, layout and symbol
// binding need no further changes.
package main

import (
	"debug/elf"
	"fmt"
)

// muslEntry is the program entry point; it is always needed in musl mode.
const muslEntry = "_start"

// muslPrim is one linker-emitted routine.
type muslPrim struct {
	name string
	// refs lists the global symbols the body branches to via emitB/emitBL.
	// They take part in archive resolution and must be defined at link time.
	refs []string
	// emit appends the body. The name label is already defined. Labels local
	// to the body must come from primLabel so they cannot collide with C names.
	emit func(cb *codeBuilder)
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
			cb.emit(encMOVZ(regX0, 0, 0))
			cb.emit(encRET())
		}},
		// crti/crtn assemble _init and _fini from .init/.fini fragments; with no
		// such fragments they only build and tear down a frame.
		muslPrim{name: "_init", emit: func(cb *codeBuilder) { cb.emit(encRET()) }},
		muslPrim{name: "_fini", emit: func(cb *codeBuilder) { cb.emit(encRET()) }},
	)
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
func selectMuslPrims(objs []*objFile) []muslPrim {
	defined := make(map[string]bool)
	work := []string{muslEntry}
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if isLinkableDef(sym) {
				defined[sym.name] = true
			} else if isUndefRef(sym) {
				work = append(work, sym.name)
			}
		}
	}
	byName := make(map[string]muslPrim, len(muslPrims))
	for _, p := range muslPrims {
		byName[p.name] = p
	}
	needed := make(map[string]bool)
	for len(work) > 0 {
		name := work[0]
		work = work[1:]
		p, ok := byName[name]
		if !ok || defined[name] || needed[name] {
			continue
		}
		needed[name] = true
		work = append(work, p.refs...)
	}
	var out []muslPrim
	for _, p := range muslPrims {
		if needed[p.name] {
			out = append(out, p)
		}
	}
	return out
}
