package main

import "fmt"

// initfini.go — the constructors and destructors of a program that is linked
// with the default runtime.
//
// The compiler puts the address of a constructor into .init_array and that of
// a destructor into .fini_array, and the linker orders each by priority
// (linkchunk.go). With -musl the C library runs them. Here _start calls the
// functions of .preinit_array and .init_array, in the order of the arrays,
// before main, and exit calls those of .fini_array from the last to the first
// after the atexit handlers and before it flushes the streams, which is musl's
// order: libc/exit.c calls __libc_exit_fini, the routine below. In a link
// without an exit function, _start calls it when main returns.

const (
	// exitFini names the routine that runs the destructors.
	exitFini = "__libc_exit_fini"
	// noExit stands in for exit in a link without one.
	noExit = "__no_exit"
)

// emitInitArrays emits, for _start, the calls of the functions in
// .preinit_array and .init_array. It uses X19 and X20, which _start has no
// caller to preserve for.
func emitInitArrays(cb *codeBuilder) {
	for _, array := range []string{"__preinit_array", "__init_array"} {
		next, done := array+"_next", array+"_done"
		cb.emitAddr(regX19, addrOfGlobal, array+"_start")
		cb.emitAddr(regX20, addrOfGlobal, array+"_end")
		cb.defineLabel(next)
		cb.emit(encCMPreg(regX19, regX20))
		cb.emitBcond(condHS, done)
		cb.emit(encLDRuoff(regX9, regX19, 0))
		cb.emit(encADDimm(regX19, regX19, 8))
		cb.emit(encBLR(regX9))
		cb.emitB(next)
		cb.defineLabel(done)
	}
}

// emitExitFini emits __libc_exit_fini, which calls the functions in
// .fini_array from the last to the first, and the stand-in for exit, which
// calls it and ends the process with the status in X0.
func emitExitFini(cb *codeBuilder) {
	cb.defineLabel(noExit)
	cb.emit(encMOVreg(regX19, regX0))
	cb.emitBL(exitFini)
	cb.emit(encMOVreg(regX0, regX19))
	cb.emitB("_exit")

	cb.defineLabel(exitFini)
	cb.emit(encSUBimm(regSP, regSP, 32))
	cb.emit(encSTP(regFP, regLR, regSP, 0))
	cb.emit(encSTP(regX19, regX20, regSP, 16))
	cb.emit(encADDimm(regFP, regSP, 0))
	cb.emitAddr(regX19, addrOfGlobal, "__fini_array_end")
	cb.emitAddr(regX20, addrOfGlobal, "__fini_array_start")
	cb.defineLabel("__fini_array_next")
	cb.emit(encCMPreg(regX19, regX20))
	cb.emitBcond(condLS, "__fini_array_done")
	cb.emit(encSUBimm(regX19, regX19, 8))
	cb.emit(encLDRuoff(regX9, regX19, 0))
	cb.emit(encBLR(regX9))
	cb.emitB("__fini_array_next")
	cb.defineLabel("__fini_array_done")
	cb.emit(encLDP(regX19, regX20, regSP, 16))
	cb.emit(encLDP(regFP, regLR, regSP, 0))
	cb.emit(encADDimm(regSP, regSP, 32))
	cb.emit(encRET())
}

// arrayBounds enters the addresses that the code of emitInitArrays and
// emitExitFini names: the start and the end of each pointer array, equal for
// one without entries.
func arrayBounds(addrs map[string]uint64, groups []*chunkGroup, rodataBase, dataBase uint64) {
	for _, a := range pointerArraySections {
		for _, which := range []string{"_start", "_end"} {
			name := "__" + a.name[1:] + which
			off, readOnly, _ := boundaryOffset(name, groups)
			addrs[name] = dataBase + off
			if readOnly {
				addrs[name] = rodataBase + off
			}
		}
	}
}

// checkExitFini refuses a program with destructors whose exit function would
// not run them: one that does not call __libc_exit_fini, like that of an
// archive built before libc/exit.c did.
func checkExitFini(objs []*objFile) error {
	var exit *objFile
	for _, obj := range objs {
		for _, sym := range obj.syms {
			switch {
			case sym.name == exitFini && isUndefRef(sym):
				return nil
			case sym.name == "exit" && isLinkableDef(sym) && exit == nil:
				exit = obj
			}
		}
	}
	if exit == nil {
		return nil // _start runs them
	}
	for _, obj := range objs {
		for _, ch := range obj.chunks {
			if out, _ := chunkOutput(ch.section); out == ".fini_array" && ch.size > 0 {
				return fmt.Errorf("linker: %s: nothing runs the destructors in %s: exit, of %s, does not call %s",
					obj.path, ch.section, exit.path, exitFini)
			}
		}
	}
	return nil
}
