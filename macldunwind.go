// macldunwind.go — the linker for macOS makes the table for the unwinder
// (GAST-160).
//
// An object file says how each of its functions is unwound in an entry of
// __LD,__compact_unwind, and for some of them in __TEXT,__eh_frame as well
// (machounwind.go). The unwinder of the system looks a function up in one
// table of the whole program, __TEXT,__unwind_info, which the linker makes of
// those entries:
//
//	the header            where the three lists below are
//	the routines          for each routine that knows the handlers of
//	                      functions (the personality of C++), where its
//	                      address is in the table of addresses
//	the index             for each page: the first function of the page,
//	                      where the page is, and where its tables of
//	                      handlers begin in the list after this one. One
//	                      more entry says where the last function ends
//	the tables of handlers  for each function that has one (its LSDA): the
//	                      function, and the table
//	the pages             of up to 511 functions each, in the order of
//	                      their addresses: where the function begins and
//	                      its encoding
//
// Every place is a distance of 32 bits from the start of the file. The
// encoding is the object file's, with two things added: which routine, from
// 1, and for a function that __eh_frame describes where its entry is there.
//
// __eh_frame is a section as any other for the linker: the sections of the
// object files one after the other, with their references set. Where the
// entry of a function is in it is read from the result. One thing is its
// own: a function that an entry names is the one of the entry's own file
// (named, in macldfixup.go).
//
// A weak definition that another file's replaced is in the program still, as
// code that nothing calls, and so is what its file says of it, in both
// sections. Apple's linker leaves out what is said of it, and the code too
// where the file may be cut at its symbols (GAST-185 has what was measured).
//
// With -no_compact_unwind there is no table, and __eh_frame is all that the
// unwinder has, as with Apple's linker.
//
// What the linker of a Mac does and this one does not:
//
//   - A page here is the plain list. Apple's linker also has a form of 4
//     bytes for a function, with the encodings that many functions share
//     listed once; the functions of gaston's code have an encoding each,
//     since each says where its own entry of __eh_frame is.
//   - Functions that follow one another with one encoding are not put
//     together into one entry.
//   - An entry of __eh_frame whose function has no entry of
//     __compact_unwind is copied and not looked up by anything. An
//     assembler for macOS writes the one with the other.
//
// A function is looked up by where it begins, and an entry holds until the
// next one begins. So code that no object file says anything of gets an
// entry too, with the encoding 0: the unwinder stops there, and does not
// take the code for the end of the function before it.
package main

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

const (
	macUnwindVersion   = 1
	macUnwindHeaderLen = 28
	macUnwindRegular   = 2 // the kind of a page that is the plain list
	// A page is of 4096 bytes at most: what it begins with, and 8 bytes
	// for each of its functions.
	macUnwindPage     = 511
	macUnwindPageHead = 8
	macUnwindPageLen  = macUnwindPageHead + 8*macUnwindPage
	// macUnwindMaxRoutes is how many routines the bits of an encoding
	// count to.
	macUnwindMaxRoutes = unwindPersonality >> unwindRoutineShift
)

// macUnwindEntry is what the table says of a function, or of code that
// nothing is said of.
type macUnwindEntry struct {
	// Where it begins: in sect, off bytes from its start.
	sect     *macSection
	off      uint64
	length   uint64
	encoding uint32
	// lsda is the reference to the table of its handlers, nil if it has
	// none, and from the section that has the reference.
	lsda *macReloc
	from *macSection
	addr uint64 // in the program
}

// macUnwind is the table while it is made.
type macUnwind struct {
	sec      *macOutSection
	entries  []*macUnwindEntry
	routines []macRef
}

// macUnwindLayout is where the parts of the table begin, and its size.
type macUnwindLayout struct{ routines, index, lsdas, pages, size uint32 }

func (u *macUnwind) layout() macUnwindLayout {
	pages := uint32((len(u.entries) + macUnwindPage - 1) / macUnwindPage)
	lsdas := uint32(0)
	for _, e := range u.entries {
		if e.lsda != nil {
			lsdas++
		}
	}
	l := macUnwindLayout{routines: macUnwindHeaderLen}
	l.index = l.routines + 4*uint32(len(u.routines))
	l.lsdas = l.index + 12*(pages+1) // one more says where the last function ends
	l.pages = l.lsdas + 8*lsdas
	l.size = l.pages + macUnwindPageHead*pages + 8*uint32(len(u.entries))
	return l
}

// macPlace is a place in a section of an object file.
type macPlace struct {
	sect *macSection
	off  uint64
}

// unwindEntries reads __LD,__compact_unwind of an object file. It returns the
// entries by the section of their functions, and adds to the table of
// addresses the routines that they name.
func (im *macImage) unwindEntries(obj *macObject) (map[*macSection][]*macUnwindEntry, error) {
	u := &im.unwind
	entries := map[*macSection][]*macUnwindEntry{}
	n := slices.IndexFunc(obj.sections, func(s *macSection) bool { return s.is(machoCompactUnwind) })
	if n < 0 {
		return entries, nil
	}
	cu := obj.sections[n]
	if cu.size%unwindEntryLen != 0 {
		return nil, cu.errorf(0, "it is of %d bytes, and an entry is of %d", cu.size, unwindEntryLen)
	}
	relocs := map[uint64]*macReloc{}
	for i := range cu.relocs {
		r := &cu.relocs[i]
		if r.kind != machoRelUnsigned || r.size != 8 || r.minus != nil {
			return nil, cu.errorf(r.offset, "%s of %d bytes, where an address is expected", machoRelName(r.kind), r.size)
		}
		relocs[r.offset] = r
	}
	// An assembler names a routine of the file's own by its place: the
	// symbol there is one that other files see rather than one of its own.
	var named map[macPlace]*macSymbol
	symbolAt := func(p macPlace) *macSymbol {
		if named == nil {
			named = map[macPlace]*macSymbol{}
			for _, s := range obj.syms {
				at := macPlace{s.sect, s.value}
				if s.kind == macDefined && (named[at] == nil || s.global() && !named[at].global()) {
					named[at] = s
				}
			}
		}
		return named[p]
	}
	for at := uint64(0); at < uint64(len(cu.data)); at += unwindEntryLen {
		e := &macUnwindEntry{length: uint64(binary.LittleEndian.Uint32(cu.data[at+8:])),
			encoding: binary.LittleEndian.Uint32(cu.data[at+12:]) &^ (unwindPersonality | unwindHasLSDA), from: cu}
		switch r := relocs[at]; {
		case r == nil:
			return nil, cu.errorf(at, "the entry names no function")
		case r.sym == nil:
			e.sect, e.off = r.sect, uint64(r.addend)
		case r.sym.kind == macDefined:
			e.sect, e.off = r.sym.sect, r.sym.value+uint64(r.addend)
		default:
			return nil, cu.errorf(at, "the entry is of '%s', which the file does not define", r.sym.name)
		}
		// An entry is of the code of its own file, also where the symbol
		// is a weak definition that another file's replaced: the code is
		// in the program still, and this is true of it. An entry of no
		// code says nothing, and would stand where the next thing begins.
		if e.sect.out == nil || e.length == 0 {
			continue
		}
		if e.encoding&unwindModeMask == unwindModeDwarf {
			e.encoding = unwindModeDwarf // where in __eh_frame is added when that is known
		}
		if r := relocs[at+16]; r != nil {
			sym := r.sym
			if sym == nil {
				sym = symbolAt(macPlace{r.sect, uint64(r.addend)})
			}
			if sym == nil {
				return nil, cu.errorf(at, "the routine of the entry is no symbol")
			}
			ref, err := im.target(sym)
			if err != nil {
				return nil, err
			}
			which := slices.Index(u.routines, ref)
			if which < 0 {
				which = len(u.routines)
				u.routines = append(u.routines, ref)
				im.got.add(ref)
			}
			e.encoding |= uint32(which+1) << unwindRoutineShift
		}
		if e.lsda = relocs[at+24]; e.lsda != nil {
			e.encoding |= unwindHasLSDA
		}
		entries[e.sect] = append(entries[e.sect], e)
		u.entries = append(u.entries, e)
	}
	return entries, nil
}

// unwindGaps gives the code of an object file that no entry is of an entry
// with the encoding 0. entries are those that the file has, by section.
func (im *macImage) unwindGaps(obj *macObject, entries map[*macSection][]*macUnwindEntry) {
	u := &im.unwind
	for _, s := range obj.sections {
		in := entries[s]
		if s.out == nil || len(in) == 0 && s.flags&(machoSecPure|machoSecHasCode) == 0 {
			continue
		}
		slices.SortStableFunc(in, func(a, b *macUnwindEntry) int { return cmp.Compare(a.off, b.off) })
		said := uint64(0)
		for _, e := range in {
			if e.off > said {
				u.entries = append(u.entries, &macUnwindEntry{sect: s, off: said, length: e.off - said})
			}
			said = max(said, e.off+e.length)
		}
		if said < s.size {
			u.entries = append(u.entries, &macUnwindEntry{sect: s, off: said, length: s.size - said})
		}
	}
}

// collectUnwind finds what the table has, and makes its section with the size
// that follows. A program none of whose files says anything of a function
// has no table, and one that is linked with -no_compact_unwind: its
// unwinder has __eh_frame alone to go by.
func (im *macImage) collectUnwind() error {
	u := &im.unwind
	if im.opts.noUnwind {
		return nil
	}
	for _, obj := range im.link.objects {
		entries, err := im.unwindEntries(obj)
		if err != nil {
			return err
		}
		im.unwindGaps(obj, entries)
	}
	if !slices.ContainsFunc(u.entries, func(e *macUnwindEntry) bool { return e.encoding != 0 }) {
		u.entries = nil
		return nil
	}
	if len(u.routines) > macUnwindMaxRoutes {
		return fmt.Errorf("linker: the functions of the program have %d routines for their handlers ('%s' is one), and the table for the unwinder counts to %d",
			len(u.routines), u.routines[macUnwindMaxRoutes].name(), macUnwindMaxRoutes)
	}
	u.sec = im.section(machoUnwindInfo.seg, machoUnwindInfo.name, machoSecRegular)
	if len(u.sec.parts) > 0 {
		return fmt.Errorf("linker: %s: section %s is the linker's to make", u.sec.parts[0].obj.name(), u.sec)
	}
	u.sec.align = 4
	u.sec.size = uint64(u.layout().size)
	return nil
}

// fillUnwind writes the table. The sections have their contents by now.
func (im *macImage) fillUnwind() error {
	u := &im.unwind
	if u.sec == nil {
		return nil
	}
	for _, e := range u.entries {
		e.addr = e.sect.out.addr + e.sect.outOff + e.off
	}
	slices.SortStableFunc(u.entries, func(a, b *macUnwindEntry) int { return cmp.Compare(a.addr, b.addr) })
	frames, err := im.frameEntries()
	if err != nil {
		return err
	}
	end := uint64(0)
	for _, e := range u.entries {
		end = max(end, e.addr+e.length)
		if e.encoding&unwindModeMask != unwindModeDwarf {
			continue
		}
		at, ok := frames[e.addr]
		switch {
		case !ok:
			return fmt.Errorf("linker: %s: the function at %#x of section %s is said to be described in %s, and no entry there is of it",
				e.sect.obj.name(), e.off, e.sect, machoEHFrame)
		case at > unwindDwarfOffset:
			return fmt.Errorf("linker: %s is of more than %d bytes, and the table for the unwinder has 24 bits for a place in it", machoEHFrame, unwindDwarfOffset)
		}
		e.encoding |= uint32(at)
	}

	// Every place is a distance from the start of the file.
	offset := func(addr uint64) uint32 { return uint32(addr - im.base) }
	l := u.layout()
	b := macBytes(u.sec.data[:0])
	pages := (len(u.entries) + macUnwindPage - 1) / macUnwindPage
	// No encoding is listed for several functions to share.
	b.u32(macUnwindVersion, macUnwindHeaderLen, 0, l.routines, uint32(len(u.routines)), l.index, uint32(pages+1))
	for _, ref := range u.routines {
		b.u32(offset(im.got.addr(ref, macPtrLen)))
	}
	page, lsdas := l.pages, l.lsdas
	for in := range slices.Chunk(u.entries, macUnwindPage) {
		b.u32(offset(in[0].addr), page, lsdas)
		page += macUnwindPageLen
		for _, e := range in {
			if e.lsda != nil {
				lsdas += 8
			}
		}
	}
	b.u32(offset(end), 0, lsdas)
	for _, e := range u.entries {
		if e.lsda == nil {
			continue
		}
		ref, table, _, err := im.resolve(e.from, e.lsda)
		switch {
		case err != nil:
			return err
		case ref.imported():
			return e.from.errorf(e.lsda.offset, "the table of the handlers of a function is '%s', which is in a library", ref.name())
		}
		b.u32(offset(e.addr), offset(table))
	}
	for in := range slices.Chunk(u.entries, macUnwindPage) {
		b.u32(macUnwindRegular, macUnwindPageHead|uint32(len(in))<<16) // where the entries begin, and how many
		for _, e := range in {
			b.u32(offset(e.addr), e.encoding)
		}
	}
	if uint64(len(b)) != u.sec.size || uint32(len(b)) != l.size {
		return fmt.Errorf("linker: the table for the unwinder is of %d bytes, and %d were laid out for it", len(b), u.sec.size)
	}
	return nil
}

const (
	// ehPCRel8 is how a CIE of macOS says that the places in its FDEs are
	// written: as a distance from the word itself, in 8 bytes.
	ehPCRel8 = 0x10
	// ehThroughGOT is how it says where the routine for the handlers is: a
	// distance of 4 bytes to a word that holds the address.
	ehThroughGOT = 0x9b
)

// macReadsCIE: every compiler for macOS writes where a function begins as a
// distance of 8 bytes, and names a routine through the table of addresses.
// An assembler writes the routine so whatever the encoding says (asmcfi.go),
// so with another encoding the unwinder would take the word for something
// else; LLVM's linker refuses it too.
func macReadsCIE(c ehCIE) bool {
	return c.begins == ehPCRel8 && (!c.hasRoutine || c.routine == ehThroughGOT)
}

// frameEntries finds the entries of __TEXT,__eh_frame that are of functions:
// for the address of each function, where its entry is in the section. The
// walker is the one of the linker for ELF (ehRecords).
func (im *macImage) frameEntries() (map[uint64]uint32, error) {
	found := map[uint64]uint32{}
	eh := im.byName[[2]string{machoEHFrame.seg, machoEHFrame.name}]
	if eh == nil {
		return found, nil
	}
	for _, p := range eh.parts {
		data := eh.data[p.outOff : p.outOff+p.size]
		var in *macSection // of the function that was looked at last
		bad, err := ehRecords(data, macReadsCIE, func(fde, pc int) {
			// The PC and range are both eight bytes on macOS. An empty
			// range can have the same PC as the following function.
			if binary.LittleEndian.Uint32(data[fde:]) < 20 || binary.LittleEndian.Uint64(data[pc+8:]) == 0 {
				return
			}
			fn := eh.addr + p.outOff + uint64(pc) + binary.LittleEndian.Uint64(data[pc:])
			holds := func(s *macSection) bool {
				return s.out != nil && fn >= s.out.addr+s.outOff && fn < s.out.addr+s.outOff+s.size
			}
			// A record that is of a function of another file is not the
			// one that the entry of a function of this file means.
			if in == nil || !holds(in) {
				i := slices.IndexFunc(p.obj.sections, holds)
				if i < 0 {
					return
				}
				in = p.obj.sections[i]
			}
			found[fn] = uint32(p.outOff) + uint32(fde)
		})
		switch {
		case errors.Is(err, errEHUnread):
			return nil, p.errorf(uint64(bad), "%v: for macOS that is version 1 or 3, with the places of functions as distances of 8 bytes "+
				"and a routine for the handlers found through the table of addresses (the encoding %#x)", err, ehThroughGOT)
		case err != nil:
			return nil, p.errorf(uint64(bad), "%v", err)
		}
	}
	return found, nil
}
