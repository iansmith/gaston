package main

import (
	"debug/elf"
	"fmt"
	"strings"
)

// rodata.go: objects in memory that the program cannot write.
//
// An object of a const-qualified type is allocated in .rodata, as gcc does it
// in a program that is not position independent: with an initializer or
// without one, whether it holds addresses or not, volatile or not. A
// structure that only has const members is not const. A thread-local object
// is a template that each thread copies: it stays in .tdata or .tbss.
//
// In a section that the program names, const objects make a section without
// the write flag, and const objects and others do not go together.

// stdRodata is the standard section. A variable that the program places in a
// section of this name is in it too, so a file has one section of the name.
const stdRodata = ".rodata"

// readOnlyType reports whether an object of type ct is const-qualified. Of an
// array that is said by its elements (C11 6.7.3p9).
func readOnlyType(ct *CType) bool {
	for ct.Kind == TypeIntArray && ct.Pointee != nil {
		ct = ct.Pointee
	}
	return ct.Const
}

// sectionUser is the first object placed in a section that the program names.
type sectionUser struct {
	name     string
	readOnly bool
}

// useSection records that the object name, const if readOnly, is defined in
// section. Objects of one section are all const or all not: the section is
// writable or it is not. The message is gcc's. name is "" for the pointer to a
// constructor or destructor, which the function being compiled asks for.
func (g *irGen) useSection(section, name string, readOnly bool) {
	if section == "" {
		return
	}
	first, used := g.sections[section]
	switch {
	case !used:
		if g.sections == nil {
			g.sections = make(map[string]sectionUser)
		}
		g.sections[section] = sectionUser{name, readOnly}
	case first.readOnly == readOnly || first.name == name:
	case name == "":
		panic(layoutError{err: fmt.Errorf("section type conflict with %s", sourceName(first.name))})
	default:
		panic(layoutError{err: fmt.Errorf("%s causes a section type conflict with %s", sourceName(name), sourceName(first.name))})
	}
}

// dataSectionFlags returns the flags of a section that the program names and
// that holds variables, all of them const if readOnly. The assembler gives
// the arrays of constructors and destructors the write flag whatever is asked
// for, and so does this.
func dataSectionFlags(name string, readOnly bool) uint64 {
	flags := elf.SHF_ALLOC | elf.SHF_WRITE
	switch {
	case name == ".tdata" || name == ".tbss":
		flags |= elf.SHF_TLS
	case dataSectionType(name) != elf.SHT_PROGBITS:
	case readOnly || strings.HasPrefix(name, stdRodata):
		flags = elf.SHF_ALLOC
	}
	return uint64(flags)
}
