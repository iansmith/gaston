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
