package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
)

// execsections.go: the section headers of an executable. Nothing that runs the
// program reads them, but strip, objcopy, size and objdump do, and GNU strip
// refuses a file that has none ("the input file has no sections"), which stops
// every build that strips what it installs.

// An execSection is one section of the written executable. off is where its
// bytes are in the file; a section of type SHT_NOBITS has none.
type execSection struct {
	name  string
	typ   elf.SectionType
	flags elf.SectionFlag
	addr  uint64
	off   uint64
	size  uint64
	align uint64
}

// execLayout is what the linker has decided about the file and the addresses.
type execLayout struct {
	codeBase, codeOff, codeSize       uint64
	rodataBase, rodataOff, rodataSize uint64
	dataBase, dataOff, dataSize       uint64
	bssBase, bssSize                  uint64
	// The thread-local part ends the data: tlsStart is its offset in it,
	// tlsFile bytes of it are in the file and tlsMem is its size in memory.
	// tlsInPlace says that all tlsMem bytes are in the file.
	tls                       bool
	tlsStart, tlsFile, tlsMem uint64
	tlsAlign                  uint64
	tlsInPlace                bool
}

// sections lists the sections of the layout that are not empty, in the order
// of their addresses. Together they cover what the segments load, so that a
// tool that writes the file again from its sections writes the same program.
func (l execLayout) sections() []execSection {
	const (
		alloc = elf.SHF_ALLOC
		write = elf.SHF_ALLOC | elf.SHF_WRITE
	)
	data := l.dataSize
	if l.tls {
		data = l.tlsStart
	}
	all := []execSection{
		{".text", elf.SHT_PROGBITS, alloc | elf.SHF_EXECINSTR, l.codeBase, l.codeOff, l.codeSize, tgt.codeAlign},
		{".rodata", elf.SHT_PROGBITS, alloc, l.rodataBase, l.rodataOff, l.rodataSize, 16},
		{".data", elf.SHT_PROGBITS, write, l.dataBase, l.dataOff, data, 16},
	}
	if l.tls {
		file, zero := l.tlsFile, l.tlsMem-l.tlsFile
		if l.tlsInPlace {
			file, zero = l.tlsMem, 0
		}
		// The alignment of the storage is PT_TLS's, and that segment need
		// not begin at a multiple of it: the C library takes the address as
		// it is. A section's address is a multiple of its alignment, so the
		// sections say what is true of where they are. strip and objcopy
		// copy the program headers and do not make them from the sections.
		at := l.dataBase + l.tlsStart
		align := func(addr uint64) uint64 {
			a := l.tlsAlign
			for a > 1 && addr%a != 0 {
				a /= 2
			}
			return max(a, 1)
		}
		all = append(all,
			execSection{".tdata", elf.SHT_PROGBITS, write | elf.SHF_TLS, at, l.dataOff + l.tlsStart, file, align(at)},
			execSection{".tbss", elf.SHT_NOBITS, write | elf.SHF_TLS, at + file, l.dataOff + l.tlsStart + file, zero, align(at + file)})
	}
	all = append(all, execSection{".bss", elf.SHT_NOBITS, write, l.bssBase, l.dataOff + l.dataSize, l.bssSize, 16})
	var out []execSection
	for _, s := range all {
		if s.size > 0 {
			out = append(out, s)
		}
	}
	return out
}

// sectionTable returns what follows the last loaded byte of the file, at the
// offset at: the names of the sections and their headers. shoff, shnum and
// shstrndx are for the ELF header.
func sectionTable(secs []execSection, at uint64) (table []byte, shoff uint64, shnum, shstrndx uint16) {
	names := []byte{0}
	nameOf := func(name string) uint32 {
		off := uint32(len(names))
		names = append(append(names, name...), 0)
		return off
	}
	headers := []elf.Section64{{}} // the null section
	for _, s := range secs {
		headers = append(headers, elf.Section64{
			Name: nameOf(s.name), Type: uint32(s.typ), Flags: uint64(s.flags),
			Addr: s.addr, Off: s.off, Size: s.size, Addralign: s.align,
		})
	}
	strtab := elf.Section64{Name: nameOf(".shstrtab"), Type: uint32(elf.SHT_STRTAB), Off: at, Addralign: 1}
	strtab.Size = uint64(len(names))
	headers = append(headers, strtab)

	var b bytes.Buffer
	b.Write(names)
	shoff = alignUp64(at+uint64(b.Len()), 8)
	b.Write(make([]byte, shoff-at-uint64(b.Len())))
	binary.Write(&b, binary.LittleEndian, headers)
	return b.Bytes(), shoff, uint16(len(headers)), uint16(len(headers) - 1)
}
