// environ.go — the environment of a program of the default runtime: what its
// _start stores in environ.

package main

import "debug/elf"

// environWanted reports whether _start should store the environment's address
// in environ: the link defines it as a pointer which is the library's, or one
// of the program's own that it gave no value. A variable of that name that is
// no pointer, or that starts with the program's own value, is left alone.
func environWanted(objs []*objFile) bool {
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if sym.name != "environ" || !isLinkableDef(sym) || sym.typ == elf.STT_FUNC || sym.size != 8 {
				continue
			}
			if sym.chunk != nil && sym.chunk.tls {
				continue
			}
			if obj.fromArchive || sym.secName == ".bss" || sym.secName == "COMMON" {
				return true
			}
		}
	}
	return false
}
