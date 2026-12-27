// linkroutine.go — which routines the linker adds to a program (linkRoutine of
// target.go), and how they get into its code. What they do is the target's.
package main

import "debug/elf"

// muslEntry is the program entry point; it is always needed in musl mode.
const muslEntry = "_start"

// muslStartC is what the _start shim calls; musl's crt1.o defines it.
const muslStartC = "_start_c"

// ldsoEntry is the entry point of musl's loader, which is its libc.so. The
// library with this entry gets musl's routines from the linker; every other
// output that uses musl's shared library has them from there.
const ldsoEntry = "_dlstart"

// lseInit is the constructor that sets the flag of lseatomics.go in a shared
// library, whose _start is that of another file.
const lseInit = "__gaston_init_lse_atomics"

// isUndefRef reports whether sym is a named reference to a symbol that its
// object does not define. Weak references count: they bind to a definition
// that is present, they just do not require one.
func isUndefRef(sym lnkSym) bool {
	return (sym.binding == elf.STB_GLOBAL || sym.binding == elf.STB_WEAK) &&
		sym.secName == "" && sym.name != ""
}

// linkNames returns the names objs define and those they refer to without
// defining them.
func linkNames(objs []*objFile) (defined, referenced map[string]bool) {
	defined, referenced = map[string]bool{}, map[string]bool{}
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if isLinkableDef(sym) {
				defined[sym.name] = true
			} else if isUndefRef(sym) {
				referenced[sym.name] = true
			}
		}
	}
	return defined, referenced
}
