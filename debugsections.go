package main

import (
	"debug/elf"
	"fmt"
	"os"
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
//
// They are read only when they are joined: an object of an archive that the
// program does not need, and a link with -s, pay nothing for them. A program
// links as it does without them, so an object whose debug sections the linker
// cannot read goes without, and the user is told.

// outDebug is a debug section of the output.
type outDebug struct {
	name    string
	data    []byte
	align   uint64
	flags   elf.SectionFlag
	entsize uint64
}

// debugSection is one of an object.
type debugSection struct {
	outDebug
	sec      *elf.Section
	relaSecs []*elf.Section
	relas    []lnkRela

	out *outDebug // set by joinDebug, with off, the place of this piece there
	off uint64
}

// isDebugSection reports whether a section of an object is one that the linker
// keeps for a debugger. What -gsplit-dwarf=single leaves in the object for one
// to read there is marked as no linker's (SHF_EXCLUDE).
func isDebugSection(sec *elf.Section) bool {
	const exclude = 0x80000000
	return strings.HasPrefix(sec.Name, ".debug_") && sec.Flags&(elf.SHF_ALLOC|exclude) == 0 && sec.Type == elf.SHT_PROGBITS
}

// read reads the section and its relocations, and is an error if relocate
// would not apply one of them.
func (d *debugSection) read(obj *objFile) (err error) {
	if a := d.sec.Addralign; a&(a-1) != 0 || a > maxSectionAlign || d.sec.Size > maxObjectSize {
		return fmt.Errorf("%s has %d bytes and the alignment %d", d.sec.Name, d.sec.Size, a)
	}
	// Data gives the contents of a compressed section (gcc -gz) as they were
	// before.
	if d.data, err = d.sec.Data(); err != nil {
		return fmt.Errorf("%s: %w", d.sec.Name, err)
	}
	d.name, d.entsize, d.flags = d.sec.Name, d.sec.Entsize, d.sec.Flags&(elf.SHF_MERGE|elf.SHF_STRINGS)
	d.align = max(d.sec.Addralign, 1)
	for _, sec := range d.relaSecs {
		if sec.Type != elf.SHT_RELA {
			return fmt.Errorf("%s has relocations without addends", sec.Name)
		}
		relas, err := readRelas(sec)
		if err != nil {
			return err
		}
		d.relas = append(d.relas, relas...)
	}
	for _, r := range d.relas {
		width, _, ok := debugReloc(r.rtype)
		switch n := uint64(len(d.data)); {
		case r.symIdx >= uint32(len(obj.syms)):
			return fmt.Errorf("a relocation in .rela%s against symbol %d of %d", d.name, r.symIdx, len(obj.syms))
		case !ok:
			return fmt.Errorf("unsupported relocation type %s in .rela%s", relocName(r.rtype), d.name)
		case r.offset > n || n-r.offset < width:
			return fmt.Errorf("a relocation at offset %d of %s, which has %d bytes", r.offset, d.name, n)
		}
	}
	return nil
}

// rAArch64TLSDTPRel64 (R_AARCH64_TLS_DTPREL64) is how far a thread-local
// variable is from the start of the storage of its file.
const rAArch64TLSDTPRel64 = 1029

// debugReloc says how many bytes a relocation of a debug section sets, and
// whether to a distance from itself. ok is false for a type that no compiler
// has in one.
func debugReloc(rtype uint32) (width uint64, relative, ok bool) {
	switch rtype {
	case uint32(elf.R_AARCH64_NONE):
		return 0, false, true
	case rAArch64Abs64:
		return 8, false, true
	case uint32(elf.R_AARCH64_ABS32):
		return 4, false, true
	case uint32(elf.R_AARCH64_ABS16):
		return 2, false, true
	case rAArch64TLSDTPRel64:
		return 8, false, true
	case uint32(elf.R_AARCH64_PREL64):
		return 8, true, true
	case rAArch64Prel32:
		return 4, true, true
	}
	return 0, false, false
}

// joinDebug joins the debug sections of the objects and applies their
// relocations. addr returns the address of symbol i of an object, and false if
// it has none; the address of a thread-local variable is its place in the
// template, which begins at tlsStart. A symbol without an address, which a debugger would not find
// either, has the address 0, as with GNU ld for what it leaves out.
func joinDebug(objs []*objFile, addr func(obj *objFile, i int) (uint64, bool), tlsStart uint64) []*outDebug {
	byName := map[string]*outDebug{}
	size := map[*outDebug]uint64{}
	var outs []*outDebug
	var joined []*objFile
	for _, obj := range objs {
		if err := obj.readDebug(); err != nil {
			fmt.Fprintf(os.Stderr, "linker: warning: %s: its debug information is left out: %v\n", obj.path, err)
			continue
		}
		joined = append(joined, obj)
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
			d.out, d.off = out, alignUp64(size[out], d.align)
			size[out] = d.off + uint64(len(d.data))
		}
	}
	for _, out := range outs {
		out.data = make([]byte, size[out])
	}
	for _, obj := range joined {
		for _, d := range obj.debug {
			copy(d.out.data[d.off:], d.data)
			if err := d.relocate(obj, addr, tlsStart); err != nil {
				fmt.Fprintf(os.Stderr, "linker: warning: %s: its debug information is not complete: %v\n", obj.path, err)
			}
		}
	}
	return outs
}

// readDebug reads the debug sections of the object.
func (obj *objFile) readDebug() error {
	for _, d := range obj.debug {
		if err := d.read(obj); err != nil {
			return err
		}
	}
	return nil
}

// relocate applies the relocations of a section that has its place. A value
// that does not fit is left out, and the first of them is the error.
func (d *debugSection) relocate(obj *objFile, addr func(obj *objFile, i int) (uint64, bool), tlsStart uint64) (first error) {
	for _, rela := range d.relas {
		sym := obj.syms[rela.symIdx]
		value := uint64(rela.addend)
		if to := sym.debug; to != nil {
			value += to.off + sym.value
		} else if va, ok := addr(obj, int(rela.symIdx)); ok || rela.symIdx == 0 {
			value += va
			if rela.rtype == rAArch64TLSDTPRel64 {
				value -= tlsStart
			}
		} else {
			value = 0
		}
		width, relative, _ := debugReloc(rela.rtype)
		at := d.off + rela.offset
		if relative {
			value -= at // a section that is not loaded begins at 0
		}
		if v := int64(value); width > 0 && width < 8 && (v < -1<<(8*width-1) || v >= 1<<(8*width)) {
			if first == nil {
				first = fmt.Errorf("%s in %s is out of range (%#x)", sym.describe(), d.name, value)
			}
			continue
		}
		for i := range width {
			d.out.data[at+i] = byte(value >> (8 * i))
		}
	}
	return first
}
