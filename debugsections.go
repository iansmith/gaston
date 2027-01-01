package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// debugsections.go: what a debugger reads, in the link of a program for Linux.
//
// The sections of an object whose names begin with ".debug_" are not loaded:
// they describe the program to gdb, addr2line and valgrind. The linker joins
// those of one name in the order of the objects, as GNU ld does, applies their
// relocations and puts them behind the last loaded byte of the file, before
// the symbol table. No program header changes, so the memory of the process is
// what it is without them. -s and -Wl,-S leave them out. In a link that makes
// an object (relink.go) they are sections like all others.
//
// Three things are not as with GNU ld, and none changes what a debugger says:
// equal strings of two objects stay apart; so do the copies of a section group
// (the macros of a header, with gcc -g3), each of which its own object refers
// to; and compressed sections are written as they are without compression.

// debugSection is a debug section of an object.
type debugSection struct {
	name    string
	data    []byte
	align   uint64
	flags   elf.SectionFlag
	entsize uint64
	relas   []lnkRela

	out *outDebug // set by joinDebug, with off, the place of this piece there
	off uint64
}

// outDebug is a debug section of the output.
type outDebug struct {
	name    string
	data    []byte
	align   uint64
	flags   elf.SectionFlag
	entsize uint64
}

// isDebugSection reports whether a section of an object is one that the linker
// keeps for a debugger.
func isDebugSection(sec *elf.Section) bool {
	return strings.HasPrefix(sec.Name, ".debug_") && sec.Flags&elf.SHF_ALLOC == 0 && sec.Type == elf.SHT_PROGBITS
}

// readDebugSection reads one. Data gives the contents of a compressed section
// (gcc -gz) as they were before.
func readDebugSection(sec *elf.Section) (*debugSection, error) {
	data, err := sec.Data()
	if err != nil {
		return nil, err
	}
	d := &debugSection{name: sec.Name, data: data, align: max(sec.Addralign, 1), entsize: sec.Entsize,
		flags: sec.Flags & (elf.SHF_MERGE | elf.SHF_STRINGS)}
	if sec.Flags&elf.SHF_COMPRESSED != 0 {
		d.align = 1 // that of the compressed data has nothing to do with these
	}
	return d, nil
}

// joinDebug joins the debug sections of the objects and applies their
// relocations. addr returns the address of symbol i of an object, and false if
// it has none; the address of a thread-local variable is its place in the
// template. Nothing here is an error for a program that runs without the
// sections: a symbol without an address, which a debugger would not find
// either, has the address 0, as with GNU ld for what it leaves out.
func joinDebug(objs []*objFile, addr func(obj *objFile, i int) (uint64, bool)) ([]*outDebug, error) {
	byName := map[string]*outDebug{}
	var outs []*outDebug
	for _, obj := range objs {
		for _, d := range obj.debug {
			out := byName[d.name]
			if out == nil {
				out = &outDebug{name: d.name, flags: d.flags, entsize: d.entsize}
				byName[d.name] = out
				outs = append(outs, out)
			}
			if out.flags != d.flags || out.entsize != d.entsize {
				out.flags, out.entsize = 0, 0
			}
			out.align = max(out.align, d.align)
			d.out, d.off = out, alignUp64(uint64(len(out.data)), d.align)
			out.data = append(out.data, make([]byte, d.off-uint64(len(out.data)))...)
			out.data = append(out.data, d.data...)
		}
	}
	for _, obj := range objs {
		for _, d := range obj.debug {
			if err := d.relocate(obj, addr); err != nil {
				return nil, err
			}
		}
	}
	return outs, nil
}

// relocate applies the relocations of a section that has its place.
func (d *debugSection) relocate(obj *objFile, addr func(obj *objFile, i int) (uint64, bool)) error {
	le := binary.LittleEndian
	for _, rela := range d.relas {
		if rela.symIdx >= uint32(len(obj.syms)) {
			return fmt.Errorf("linker: %s: relocation in .rela%s against symbol %d of %d", obj.path, d.name, rela.symIdx, len(obj.syms))
		}
		var width uint64
		switch rela.rtype {
		case uint32(elf.R_AARCH64_NONE):
			continue
		case rAArch64Abs64, uint32(elf.R_AARCH64_PREL64):
			width = 8
		case uint32(elf.R_AARCH64_ABS32), rAArch64Prel32:
			width = 4
		case uint32(elf.R_AARCH64_ABS16):
			width = 2
		default:
			return fmt.Errorf("linker: %s: unsupported relocation type %s against %s in .rela%s",
				obj.path, relocName(rela.rtype), obj.syms[rela.symIdx].describe(), d.name)
		}
		if n := uint64(len(d.data)); rela.offset > n || n-rela.offset < width {
			return fmt.Errorf("linker: %s: relocation at offset %d of %s, which has %d bytes", obj.path, rela.offset, d.name, n)
		}
		sym := obj.syms[rela.symIdx]
		value := uint64(rela.addend)
		if to := sym.debug; to != nil {
			value += to.off + sym.value
		} else if va, ok := addr(obj, int(rela.symIdx)); ok || rela.symIdx == 0 {
			value += va
		} else {
			value = 0
		}
		at := d.off + rela.offset
		switch rela.rtype {
		case uint32(elf.R_AARCH64_PREL64), rAArch64Prel32:
			value -= at // a section that is not loaded begins at 0
		}
		switch width {
		case 8:
			le.PutUint64(d.out.data[at:], value)
			continue
		case 4:
			if v := int64(value); v >= math.MinInt32 && v <= math.MaxUint32 {
				le.PutUint32(d.out.data[at:], uint32(value))
				continue
			}
		case 2:
			if v := int64(value); v >= math.MinInt16 && v <= math.MaxUint16 {
				le.PutUint16(d.out.data[at:], uint16(value))
				continue
			}
		}
		return fmt.Errorf("linker: %s: %s in %s is out of range (%#x); -s or -Wl,-S leaves the debug sections out",
			obj.path, sym.describe(), d.name, value)
	}
	return nil
}
