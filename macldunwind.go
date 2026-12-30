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
// entry of a function is in it is read from the result.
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
	"fmt"
	"slices"
)

const (
	macUnwindVersion   = 1
	macUnwindHeaderLen = 28
	macUnwindRegular   = 2 // the kind of a page that is the plain list
	// macUnwindPage is how many functions a page has, which is of 4096
	// bytes at most.
	macUnwindPage      = 511
	macUnwindMaxRoutes = 3 // an encoding has two bits for the routine
)

// macUnwindEntry is what the table says of a function, or of code that
// nothing is said of.
type macUnwindEntry struct {
	// Where it begins: in sect, off bytes from its start.
	sect     *macSection
	off      uint64
	length   uint64
	encoding uint32
	lsda     *macReloc // to the table of its handlers, nil if it has none
	addr     uint64    // in the program
}

// macUnwind is the table while it is made.
type macUnwind struct {
	sec      *macOutSection
	entries  []*macUnwindEntry
	routines []macRef
	lsdas    int
}

// unwindOf reads __LD,__compact_unwind of an object file.
func (im *macImage) unwindOf(obj *macObject) error {
	u := &im.unwind
	i := slices.IndexFunc(obj.sections, func(s *macSection) bool { return s.seg == machoCompactUnwind.seg && s.name == machoCompactUnwind.name })
	entries := map[*macSection][]*macUnwindEntry{}
	if i >= 0 {
		cu := obj.sections[i]
		fail := func(at int, format string, args ...any) error {
			return fmt.Errorf("linker: %s: section %s, at %#x: %s", obj.name(), cu, at, fmt.Sprintf(format, args...))
		}
		if cu.size%unwindEntryLen != 0 {
			return fail(0, "it is of %d bytes, and an entry is of %d", cu.size, unwindEntryLen)
		}
		relocs := map[uint64]*macReloc{}
		for i := range cu.relocs {
			r := &cu.relocs[i]
			if r.kind != machoRelUnsigned || r.size != 8 || r.minus != nil {
				return fail(int(r.offset), "%s of %d bytes, where an address is expected", machoRelName(r.kind), r.size)
			}
			relocs[r.offset] = r
		}
		// A weak definition that another file's replaced is code that
		// nothing calls. What its file says of it would be said of the
		// other one, which has its own.
		type place struct {
			sect *macSection
			off  uint64
		}
		replaced := map[place]bool{}
		for _, s := range obj.syms {
			if s.kind == macDefined && s.weakDef && s.global() && im.link.globals[s.name] != nil && im.link.globals[s.name].def != s {
				replaced[place{s.sect, s.value}] = true
			}
		}
		for at := 0; at < len(cu.data); at += unwindEntryLen {
			e := &macUnwindEntry{length: uint64(binary.LittleEndian.Uint32(cu.data[at+8:])),
				encoding: binary.LittleEndian.Uint32(cu.data[at+12:]) &^ (unwindPersonality | unwindHasLSDA)}
			switch r := relocs[uint64(at)]; {
			case r == nil:
				return fail(at, "the entry names no function")
			case r.sym == nil:
				e.sect, e.off = r.sect, uint64(r.addend)
			case r.sym.kind == macDefined:
				e.sect, e.off = r.sym.sect, r.sym.value+uint64(r.addend)
			default:
				return fail(at, "the entry is of '%s', which the file does not define", r.sym.name)
			}
			if e.sect.out == nil || replaced[place{e.sect, e.off}] {
				continue
			}
			if e.encoding&unwindModeMask == unwindModeDwarf {
				e.encoding = unwindModeDwarf // where in __eh_frame is added when that is known
			}
			if r := relocs[uint64(at+16)]; r != nil {
				// An assembler names a routine of the file's own by
				// its place.
				sym := r.sym
				if sym == nil {
					sym = obj.symbolAt(r.sect, uint64(r.addend))
				}
				if sym == nil {
					return fail(at, "the routine of the entry is no symbol")
				}
				ref, err := im.target(sym)
				if err != nil {
					return err
				}
				n := slices.Index(u.routines, ref)
				if n < 0 {
					n = len(u.routines)
					u.routines = append(u.routines, ref)
					im.got.add(ref)
				}
				e.encoding |= uint32(n+1) << 28
			}
			if e.lsda = relocs[uint64(at+24)]; e.lsda != nil {
				e.encoding |= unwindHasLSDA
				u.lsdas++
			}
			entries[e.sect] = append(entries[e.sect], e)
			u.entries = append(u.entries, e)
		}
	}
	// The code that no entry is of.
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
	return nil
}

// symbolAt is a symbol that the file defines off bytes into sect, one that
// other files see rather than one of its own; nil if it has none there.
func (obj *macObject) symbolAt(sect *macSection, off uint64) *macSymbol {
	var found *macSymbol
	for _, s := range obj.syms {
		if s.kind == macDefined && s.sect == sect && s.value == off && (found == nil || s.global() && !found.global()) {
			found = s
		}
	}
	return found
}

// collectUnwind finds what the table has, and makes its section with the size
// that follows. A program none of whose files says anything of a function
// has no table.
func (im *macImage) collectUnwind() error {
	u := &im.unwind
	for _, obj := range im.link.objects {
		if err := im.unwindOf(obj); err != nil {
			return err
		}
	}
	if !slices.ContainsFunc(u.entries, func(e *macUnwindEntry) bool { return e.encoding != 0 }) {
		u.entries = nil
		return nil
	}
	if len(u.routines) > macUnwindMaxRoutes {
		return fmt.Errorf("linker: the functions of the program have %d routines for their handlers ('%s' is one), and the table for the unwinder counts to %d",
			len(u.routines), u.routines[macUnwindMaxRoutes].name(), macUnwindMaxRoutes)
	}
	u.sec = im.section("__TEXT", "__unwind_info", machoSecRegular)
	if len(u.sec.parts) > 0 {
		return fmt.Errorf("linker: %s: section %s is the linker's to make", u.sec.parts[0].obj.name(), u.sec)
	}
	n := len(u.entries)
	pages := (n + macUnwindPage - 1) / macUnwindPage
	u.sec.align = 4
	u.sec.size = uint64(macUnwindHeaderLen + 4*len(u.routines) + 12*(pages+1) + 8*u.lsdas + 8*pages + 8*n)
	return nil
}

// addressOf is the address of the place of the program that r refers to.
func (im *macImage) addressOf(r *macReloc) (uint64, error) {
	if r.sym == nil {
		if r.sect.out == nil {
			return 0, fmt.Errorf("linker: %s: a reference into section %s, which is not part of a program", r.sect.obj.name(), r.sect)
		}
		return r.sect.out.addr + r.sect.outOff + uint64(r.addend), nil
	}
	ref, err := im.target(r.sym)
	if err != nil {
		return 0, err
	}
	addr, _, err := im.addrOf(ref)
	return addr + uint64(r.addend), err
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
			return fmt.Errorf("linker: %s: the function at %#x of section %s is said to be described in __TEXT,__eh_frame, and no entry there is of it",
				e.sect.obj.name(), e.off, e.sect)
		case at > unwindDwarfOffset:
			return fmt.Errorf("linker: __TEXT,__eh_frame is of more than %d bytes, and the table for the unwinder has 24 bits for a place in it", unwindDwarfOffset)
		}
		e.encoding |= uint32(at)
	}

	var b macBytes
	offset := func(addr uint64) uint32 { return uint32(addr - im.base) }
	pages := (len(u.entries) + macUnwindPage - 1) / macUnwindPage
	routinesAt := uint32(macUnwindHeaderLen)
	indexAt := routinesAt + 4*uint32(len(u.routines))
	lsdasAt := indexAt + 12*uint32(pages+1)
	pagesAt := lsdasAt + 8*uint32(u.lsdas)
	// No encoding is listed for several functions to share.
	b.u32(macUnwindVersion, macUnwindHeaderLen, 0, routinesAt, uint32(len(u.routines)), indexAt, uint32(pages+1))
	for _, ref := range u.routines {
		b.u32(offset(im.got.addr(ref, macPtrLen)))
	}
	var lsdas macBytes
	for p := range pages {
		in := u.entries[p*macUnwindPage : min((p+1)*macUnwindPage, len(u.entries))]
		b.u32(offset(in[0].addr), pagesAt+uint32(8*p+8*macUnwindPage*p), lsdasAt+uint32(len(lsdas)))
		for _, e := range in {
			if e.lsda == nil {
				continue
			}
			table, err := im.addressOf(e.lsda)
			if err != nil {
				return err
			}
			lsdas.u32(offset(e.addr), offset(table))
		}
	}
	b.u32(offset(end), 0, lsdasAt+uint32(len(lsdas)))
	b = append(b, lsdas...)
	for p := range pages {
		in := u.entries[p*macUnwindPage : min((p+1)*macUnwindPage, len(u.entries))]
		b.u32(macUnwindRegular, 8|uint32(len(in))<<16) // the entries begin after these 8 bytes
		for _, e := range in {
			b.u32(offset(e.addr), e.encoding)
		}
	}
	if uint64(len(b)) != u.sec.size {
		return fmt.Errorf("linker: the table for the unwinder is of %d bytes, and %d were laid out for it", len(b), u.sec.size)
	}
	copy(u.sec.data, b)
	return nil
}

// frameEntries finds the entries of __TEXT,__eh_frame that are of functions:
// for the address of each function, where its entry is in the section.
//
// The section is made of records: a length, a word that is 0 in a record
// which several functions share (a CIE), and in the record of a function
// (an FDE) the distance back to the one it shares; then, in an FDE, where the
// function begins. How that is written the CIE says, and every compiler for
// macOS writes it as a distance of 8 bytes from the word itself.
func (im *macImage) frameEntries() (map[uint64]uint32, error) {
	found := map[uint64]uint32{}
	eh := im.byName[[2]string{machoEHFrame.seg, machoEHFrame.name}]
	if eh == nil {
		return found, nil
	}
	for _, p := range eh.parts {
		data := eh.data[p.outOff : p.outOff+p.size]
		fail := func(at int, format string, args ...any) (map[uint64]uint32, error) {
			return nil, fmt.Errorf("linker: %s: section %s, at %#x: %s", p.obj.name(), p, at, fmt.Sprintf(format, args...))
		}
		for at := 0; at+8 <= len(data); {
			n := int(binary.LittleEndian.Uint32(data[at:]))
			if n == 0 {
				break // the end, where a file marks it
			}
			next := at + 4 + n
			if n < 4 || next > len(data) {
				return fail(at, "a record of %d bytes, which does not fit", n)
			}
			back := int(binary.LittleEndian.Uint32(data[at+4:]))
			if back == 0 {
				at = next
				continue
			}
			cie := at + 4 - back
			if cie < 0 || cie+12 > len(data) || binary.LittleEndian.Uint32(data[cie+4:]) != 0 {
				return fail(at, "the record of a function refers to none that it shares")
			}
			if enc, err := ehPointerEncoding(data[cie:]); err != nil || enc != ehPCRel8 {
				return fail(cie, "the places of functions are not written as distances of 8 bytes (encoding %#x): %v", enc, err)
			}
			if at+16 > next {
				return fail(at, "the record of a function is cut short")
			}
			word := eh.addr + p.outOff + uint64(at) + 8
			fn := word + binary.LittleEndian.Uint64(data[at+8:])
			// A record that is of a function of another file is of a weak
			// definition that the other file's replaced.
			if slices.ContainsFunc(p.obj.sections, func(s *macSection) bool {
				return s.out != nil && fn >= s.out.addr+s.outOff && fn < s.out.addr+s.outOff+s.size
			}) {
				found[fn] = uint32(p.outOff) + uint32(at)
			}
			at = next
		}
	}
	return found, nil
}

// ehPCRel8 is how a CIE of macOS says that the places in its FDEs are
// written: as a distance from the word itself, in 8 bytes.
const ehPCRel8 = 0x10

// ehPointerEncoding reads from a CIE how the FDEs that refer to it write
// where their functions begin.
func ehPointerEncoding(cie []byte) (byte, error) {
	cut := fmt.Errorf("the record is cut short")
	if len(cie) < 10 {
		return 0, cut
	}
	version, rest := cie[8], cie[9:]
	end := slices.Index(rest, 0)
	if end < 0 {
		return 0, cut
	}
	letters, rest := string(rest[:end]), rest[end+1:]
	if version != 1 && version != 3 || letters == "" || letters[0] != 'z' {
		return 0, fmt.Errorf("version %d with the letters %q is not one that is read", version, letters)
	}
	// Four numbers come before what the letters stand for: the two
	// factors, the register of the return address, and the length. The
	// register is one byte in version 1, which is the same for any
	// register that there is.
	for range 4 {
		i := slices.IndexFunc(rest, func(b byte) bool { return b&0x80 == 0 })
		if i < 0 {
			return 0, cut
		}
		rest = rest[i+1:]
	}
	for _, l := range letters[1:] {
		if len(rest) == 0 {
			return 0, cut
		}
		switch l {
		case 'R':
			return rest[0], nil
		case 'L':
			rest = rest[1:]
		case 'P':
			// The routine: how its address is written, and the address.
			size := map[byte]int{0: 8, 2: 2, 3: 4, 4: 8, 0xa: 2, 0xb: 4, 0xc: 8}[rest[0]&0xf]
			if size == 0 || len(rest) < 1+size {
				return 0, fmt.Errorf("the address of the routine is written in a way that is not read (%#x)", rest[0])
			}
			rest = rest[1+size:]
		default:
			return 0, fmt.Errorf("the letter %q is not one that is read", l)
		}
	}
	return 0, fmt.Errorf("it does not say how places are written")
}
