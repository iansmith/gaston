// macldfixup.go — the linker for macOS sets the references of a program, and
// says which of them dyld has to set (GAST-154).
//
// A reference from code is a distance, and is final when the program is laid
// out: dyld moves the whole program and no part of it against another. A word
// of data that holds an address is not: it is right only where the program
// was laid out to be, and the address of a symbol of a library is not known
// at all. dyld sets those words when the program starts. The linker tells it
// where they are in the way that came with macOS 12 ("chained fix-ups",
// LC_DYLD_CHAINED_FIXUPS), which needs no table of them: each such word
// holds, where the address will be, what dyld is to put there and how far
// the next such word is. The linker says only where the first one of each
// page is.
//
//	a word that is an address of the program ("rebase"):
//	    bits  0-35   where it points, from the start of the program
//	    bits 36-43   the top byte of the address, 0
//	    bits 51-62   the distance to the next word, in units of 4 bytes; 0 at the last
//	    bit  63      0
//	a word that is the address of a symbol of a library ("bind"):
//	    bits  0-23   which entry of the table of imports
//	    bits 24-31   a number to add to the address
//	    bits 51-62   the distance to the next
//	    bit  63      1
//
// The table of imports has for each symbol the number of its library, whether
// the program runs without it, and its name.
package main

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
)

const (
	machoChainedPtr64Offset  = 6 // DYLD_CHAINED_PTR_64_OFFSET
	machoChainedImport       = 1 // DYLD_CHAINED_IMPORT
	machoChainedImportAddend = 2 // DYLD_CHAINED_IMPORT_ADDEND
	machoChainNone           = 0xffff
	machoChainStride         = 4
	// machoDynamicLookupOrdinal is, where the number of a library is, that
	// the symbol is looked for in every library (-undefined dynamic_lookup).
	machoDynamicLookupOrdinal = 0xfe
	// machoLoaderOrdinal is, in the same place, that the symbol is of the
	// program that loads the plug-in (-bundle_loader).
	machoLoaderOrdinal = 0xff
)

// macFixup is a word of the program that dyld sets.
type macFixup struct {
	addr   uint64
	target uint64     // the address that it holds, for one of the program
	g      *macGlobal // or the symbol of a library whose address it holds
	addend int64      // with a number added to it
}

// resolve finds what the reference r of section s is to: ref for a symbol,
// and unless a library has it the address in the program, with the number
// that the reference adds.
func (im *macImage) resolve(s *macSection, r *macReloc) (ref macRef, value uint64, abs bool, err error) {
	if r.sym == nil {
		if r.sect.out == nil {
			return ref, 0, false, s.errorf(r.offset, "a reference into section %s, which is not part of a program", r.sect)
		}
		return ref, r.sect.out.addr + r.sect.outOff + uint64(r.addend), false, nil
	}
	if ref, err = im.named(s, r, r.sym); err != nil || ref.imported() {
		return ref, uint64(r.addend), false, err
	}
	value, abs, err = im.addrOf(ref)
	return ref, value + uint64(r.addend), abs, err
}

// named is what the reference r of section s is to where it names sym.
//
// What __eh_frame and the debug information say of a function they say of the
// code of its own file. A weak definition that another file's replaced is in
// the program still, as
// code that nothing calls, and its entry stays the entry of that code: with
// the address of the definition that is called, the entry would describe that
// one, with the length and the frame of this. A variable is another thing: the
// program uses the one that is called for, and so does a debugger.
func (im *macImage) named(s *macSection, r *macReloc, sym *macSymbol) (macRef, error) {
	own := s.is(machoEHFrame) || s.debug() && sym.sect != nil && sym.sect.code()
	if own && r.kind == machoRelUnsigned && sym.kind == macDefined {
		return macRef{sym: sym}, nil
	}
	return im.target(sym)
}

// relocate sets the references of the section s of an object file in out,
// which is its bytes in the program.
func (im *macImage) relocate(s *macSection, out []byte) error {
	base := s.out.addr + s.outOff
	for i := range s.relocs {
		r := &s.relocs[i]
		at, place := out[r.offset:], base+r.offset
		ref, value, abs, err := im.resolve(s, r)
		if err != nil {
			return err
		}
		switch r.kind {
		case machoRelUnsigned:
			err = im.pointer(s, r, at, place, ref, value, abs)
		case machoRelBranch26:
			if ref.imported() {
				value = im.stubs.addr(ref, macStubLen) + uint64(r.addend)
			}
			err = patchBranch26(at, place, value)
		case machoRelPage21:
			err = patchPage21(at, place, value)
		case machoRelPageOff12:
			err = patchPageOff12(at, value)
		case machoRelGotPage21:
			if im.direct(ref) {
				err = patchPage21(at, place, value)
				break
			}
			err = patchPage21(at, place, im.got.addr(ref, macPtrLen))
		case machoRelGotPageOff12:
			if im.direct(ref) {
				err = loadToAdd(at, value)
				break
			}
			err = patchPageOff12(at, im.got.addr(ref, macPtrLen))
		case machoRelPointerToGot:
			slot := im.got.addr(ref, macPtrLen)
			if r.size == 8 {
				im.fixups = append(im.fixups, macFixup{addr: place, target: slot})
				break
			}
			d := int64(slot - place)
			if d != int64(int32(d)) {
				err = fmt.Errorf("the table of addresses is %d bytes away, more than 32 bits hold", d)
			}
			binary.LittleEndian.PutUint32(at, uint32(d))
		case machoRelTLVPage21, machoRelTLVPageOff12:
			// The descriptor of a thread-local variable. For one of a
			// library the code reads its address from a table, as it
			// is written to; for one of the program the address is
			// known, and the instruction that would read it computes
			// it.
			page := r.kind == machoRelTLVPage21
			switch {
			case ref.imported() && page:
				err = patchPage21(at, place, im.tlvPtrs.addr(ref, macPtrLen))
			case ref.imported():
				err = patchPageOff12(at, im.tlvPtrs.addr(ref, macPtrLen))
			case page:
				err = patchPage21(at, place, value)
			default:
				err = loadToAdd(at, value)
			}
		default:
			err = fmt.Errorf("%s is not linked", machoRelName(r.kind))
		}
		if err != nil {
			var name string
			if r.sym != nil {
				name = "'" + ref.name() + "'"
			} else {
				name = r.sect.String()
			}
			return s.errorf(r.offset, "%s to %s: %v", machoRelName(r.kind), name, err)
		}
	}
	return nil
}

// pointer sets a word of data: an address, or the distance between two.
func (im *macImage) pointer(s *macSection, r *macReloc, at []byte, place uint64, ref macRef, value uint64, abs bool) error {
	put := func(v uint64) error {
		if r.size == 8 {
			binary.LittleEndian.PutUint64(at, v)
			return nil
		}
		if int64(v) != int64(int32(v)) && v>>32 != 0 {
			return fmt.Errorf("the value %#x does not fit in 4 bytes", v)
		}
		binary.LittleEndian.PutUint32(at, uint32(v))
		return nil
	}
	if r.minus != nil {
		m, err := im.named(s, r, r.minus)
		if err != nil {
			return err
		}
		from, _, err := im.addrOf(m)
		if err != nil {
			return err
		}
		return put(value - from)
	}
	// The third word of the descriptor of a thread-local variable says
	// where the variable is among the first values of them all.
	if s.kind() == machoSecTLVVariables && ref.sym != nil && ref.sym.kind == macDefined {
		if k := ref.sym.sect.kind(); k == machoSecTLVRegular || k == machoSecTLVZerofill {
			return put(value - im.tlvStart)
		}
	}
	if abs {
		return put(value)
	}
	if r.size != 8 {
		return fmt.Errorf("an address in 4 bytes, where a program for macOS has it in 8")
	}
	if ref.imported() {
		im.fixups = append(im.fixups, macFixup{addr: place, g: ref.g, addend: r.addend})
		return put(0)
	}
	im.fixups = append(im.fixups, macFixup{addr: place, target: value})
	return put(0)
}

// patchBranch26 sets the distance of a b or bl at place to the address to.
func patchBranch26(at []byte, place, to uint64) error {
	d := int64(to - place)
	if d&3 != 0 {
		return fmt.Errorf("the distance %d is no multiple of 4", d)
	}
	if d < -(1<<27) || d >= 1<<27 {
		return fmt.Errorf("it is %d bytes away, and a call reaches 128 MiB", d)
	}
	insn := binary.LittleEndian.Uint32(at)
	binary.LittleEndian.PutUint32(at, insn&0xfc000000|uint32(d>>2)&0x03ffffff)
	return nil
}

// patchPage21 sets the adrp at place to the page of 4 KiB that the address to
// is in.
func patchPage21(at []byte, place, to uint64) error {
	insn := binary.LittleEndian.Uint32(at)
	if insn&0x9f000000 != 0x90000000 {
		return fmt.Errorf("the instruction %#08x is no adrp", insn)
	}
	d := int64(to&^0xfff-place&^0xfff) >> 12
	if d < -(1<<20) || d >= 1<<20 {
		return fmt.Errorf("it is %d pages away, and adrp reaches 4 GiB", d)
	}
	insn = insn&0x9f00001f | uint32(d&3)<<29 | uint32(d>>2&0x7ffff)<<5
	binary.LittleEndian.PutUint32(at, insn)
	return nil
}

// patchPageOff12 sets the low 12 bits of the address to in the instruction
// that adds them to a page or reads from there.
func patchPageOff12(at []byte, to uint64) error {
	insn := binary.LittleEndian.Uint32(at)
	off := uint32(to & 0xfff)
	switch {
	case insn&0x1f000000 == 0x11000000: // add, adds with a number
	case insn&0x3b000000 == 0x39000000: // a load or a store, whose number counts in its size
		shift := insn >> 30
		if insn&0x04800000 == 0x04800000 {
			shift = 4 // of 16 bytes, a vector register
		}
		if off&(1<<shift-1) != 0 {
			return fmt.Errorf("the address %#x is not a multiple of %d, which the instruction %#08x needs", to, 1<<shift, insn)
		}
		off >>= shift
	default:
		return fmt.Errorf("the instruction %#08x takes no 12 bits of an address", insn)
	}
	binary.LittleEndian.PutUint32(at, insn&^(0xfff<<10)|off<<10)
	return nil
}

// loadToAdd makes of "ldr xD, [xN, off]", which reads an address from a
// table, "add xD, xN, off", which is that address.
func loadToAdd(at []byte, to uint64) error {
	insn := binary.LittleEndian.Uint32(at)
	if insn&0xffc00000 != 0xf9400000 {
		return fmt.Errorf("the instruction %#08x is no load of 8 bytes", insn)
	}
	binary.LittleEndian.PutUint32(at, 0x91000000|uint32(to&0xfff)<<10|insn&0x3ff)
	return nil
}

// macImport is an entry of the table of imports.
type macImport struct {
	g      *macGlobal
	addend int64
}

// chainedFixups writes into the words that dyld sets what it is to put there,
// and returns the part of __LINKEDIT that says where they begin.
func (im *macImage) chainedFixups() ([]byte, error) {
	fixups := im.fixups
	slices.SortFunc(fixups, func(a, b macFixup) int { return cmp.Compare(a.addr, b.addr) })

	// A number that is added to the address of a symbol has 8 bits in the
	// word. Where one is larger, or negative, each symbol with its number
	// is an import of its own.
	format := uint32(machoChainedImport)
	for _, f := range fixups {
		if f.g != nil && (f.addend < 0 || f.addend > 0xff) {
			format = machoChainedImportAddend
		}
	}
	var imports []macImport
	index := map[macImport]int{}
	importOf := func(f macFixup) int {
		key := macImport{g: f.g}
		if format == machoChainedImportAddend {
			key.addend = f.addend
		}
		i, ok := index[key]
		if !ok {
			i = len(imports)
			index[key] = i
			imports = append(imports, key)
		}
		return i
	}

	// The segments as the load commands have them: __PAGEZERO where there
	// is one, those of the program, __LINKEDIT.
	before := 0
	if im.opts.kind == macProgramFile {
		before = 1
	}
	starts := make([][]uint16, len(im.segs))
	for i, f := range fixups {
		o := im.sectionAt(f.addr)
		if o == nil || o.zerofill() || f.addr+macPtrLen > o.addr+o.size {
			return nil, fmt.Errorf("linker: an address to be set at %#x, which is in no section of the file", f.addr)
		}
		if i > 0 && fixups[i-1].addr+macPtrLen > f.addr {
			return nil, fmt.Errorf("linker: section %s: two addresses to be set overlap, at %#x and %#x", o, fixups[i-1].addr, f.addr)
		}
		seg := im.segmentOf(o)
		segIndex := slices.Index(im.segs, seg)
		if seg.prot&machoProtWrite == 0 {
			return nil, fmt.Errorf("linker: section %s holds an address (at %#x), and is read-only when the program starts: "+
				"an address that is known only then has to be in a section that is data", o, f.addr)
		}
		if (f.addr-seg.addr)%machoChainStride != 0 {
			return nil, fmt.Errorf("linker: section %s: the address at %#x is not at a multiple of 4 bytes, "+
				"which the loader of macOS needs (a pointer in a packed structure)", o, f.addr)
		}
		page, off := (f.addr-seg.addr)/machoPageSize, (f.addr-seg.addr)%machoPageSize
		for uint64(len(starts[segIndex])) <= page {
			starts[segIndex] = append(starts[segIndex], machoChainNone)
		}
		if starts[segIndex][page] == machoChainNone {
			starts[segIndex][page] = uint16(off)
		}
		// The next one, if the same page has it.
		var next uint64
		if i+1 < len(fixups) {
			n := fixups[i+1].addr
			if n < seg.addr+seg.vmsize && (n-seg.addr)/machoPageSize == page {
				next = (n - f.addr) / machoChainStride
			}
		}
		var word uint64
		if f.g != nil {
			word = 1<<63 | uint64(importOf(f))
			if format == machoChainedImport {
				word |= uint64(f.addend) << 24
			}
		} else {
			if f.target < im.base || f.target-im.base >= 1<<36 {
				return nil, fmt.Errorf("linker: section %s: the address %#x, to be set at %#x, is outside the program", o, f.target, f.addr)
			}
			word = f.target - im.base
		}
		word |= next << 51
		binary.LittleEndian.PutUint64(o.data[f.addr-o.addr:], word)
	}
	if len(imports) >= 1<<24 {
		return nil, fmt.Errorf("linker: the program takes %d symbols from libraries", len(imports))
	}

	// dyld_chained_fixups_header, then dyld_chained_starts_in_image with
	// for each segment where its dyld_chained_starts_in_segment is.
	const headerLen = 28
	segCount := before + len(im.segs) + 1
	var b macBytes
	b.u32(make([]uint32, headerLen/4)...)
	b.pad(8)
	image := len(b)
	b.u32(uint32(segCount))
	b.u32(make([]uint32, segCount)...)
	for i, pages := range starts {
		if len(pages) == 0 {
			continue
		}
		b.pad(8)
		binary.LittleEndian.PutUint32(b[image+4+4*(before+i):], uint32(len(b)-image))
		seg := im.segs[i]
		b.u32(uint32(22 + 2*len(pages)))
		b = binary.LittleEndian.AppendUint16(b, machoPageSize)
		b = binary.LittleEndian.AppendUint16(b, machoChainedPtr64Offset)
		b.u64(seg.addr - im.base)
		b.u32(0)
		b = binary.LittleEndian.AppendUint16(b, uint16(len(pages)))
		for _, p := range pages {
			b = binary.LittleEndian.AppendUint16(b, p)
		}
	}
	b.pad(4)
	importsAt := len(b)
	names := macBytes{0}
	for _, imp := range imports {
		entry := uint32(im.ordinal(imp.g)) | uint32(len(names))<<9
		if imp.g.weakImport {
			entry |= 1 << 8
		}
		if len(names) >= 1<<23 {
			return nil, fmt.Errorf("linker: the names of the symbols that the program takes from libraries are too long together")
		}
		b.u32(entry)
		if format == machoChainedImportAddend {
			if imp.addend != int64(int32(imp.addend)) {
				return nil, fmt.Errorf("linker: '%s' with %d added to it: the number is too large", imp.g.name, imp.addend)
			}
			b.u32(uint32(int32(imp.addend)))
		}
		names = append(append(names, imp.g.name...), 0)
	}
	symbolsAt := len(b)
	b = append(b, names...)
	b.pad(8)
	binary.LittleEndian.PutUint32(b[4:], uint32(image))
	binary.LittleEndian.PutUint32(b[8:], uint32(importsAt))
	binary.LittleEndian.PutUint32(b[12:], uint32(symbolsAt))
	binary.LittleEndian.PutUint32(b[16:], uint32(len(imports)))
	binary.LittleEndian.PutUint32(b[20:], format)
	return b, nil
}
