package main

import (
	"debug/elf"
	"fmt"
	"os"
)

// nestedlink.go: the stack that trampolines of nested functions (nestedgen.go)
// need. An object asks for one that can hold code by the flag of its section
// .note.GNU-stack, and the kernel and the loader give it to a program whose
// PT_GNU_STACK says so. As with GNU ld, one object is enough, an object without
// the section asks for nothing, the linker warns, since such a stack helps those
// who attack the program, and -z execstack and -z noexecstack say it outright.

// stackKeyword handles the keywords of -z about the stack.
func (o *options) stackKeyword(keyword string) bool {
	switch keyword {
	case "execstack", "noexecstack":
		o.linkStack = keyword
		return true
	}
	return false
}

// stackFlags returns the flags of PT_GNU_STACK for a program of objs.
func (o *linkOptions) stackFlags(objs []*objFile) elf.ProgFlag {
	const plain = elf.PF_R | elf.PF_W
	switch o.stack {
	case "execstack":
		return plain | elf.PF_X
	case "noexecstack":
		return plain
	}
	for _, obj := range objs {
		if obj.execStack {
			if !o.noStackWarning {
				fmt.Fprintf(os.Stderr, "linker: warning: %s: requires executable stack (because the .note.GNU-stack section is executable)\n", obj.path)
			}
			return plain | elf.PF_X
		}
	}
	return plain
}
