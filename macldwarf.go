package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// macldwarf.go: what a debugger reads, in the link of a program for macOS.
//
// The linker of a Mac leaves the debug information in the object files and
// writes their names into the program, where lldb finds them or dsymutil
// collects what they have into a bundle beside the program (.dSYM). gaston
// links a program from objects that are never files, so the information goes
// into the program: the segment __DWARF, behind what the program reads and
// before __LINKEDIT, with the sections of the object files joined. lldb reads
// it there. No dsymutil is needed, and the object files may go. -s and -Wl,-S
// leave the segment out.
//
// The sections cannot just be put after each other. One says where something
// is in another by a distance from its start, and an object file of macOS has
// no relocation for that: its linker joins no such sections. So the linker
// reads the information as far as it has to to find those distances
// (dwarfOffsets), and adds to each where the object's part of the other
// section begins. The addresses of the program have relocations, as in any
// section.
//
// The indexes of names that clang writes (__debug_names, __apple_names and the
// like) stay out: lldb makes its own where there is none. So do the macros of
// -fdebug-macro.

const (
	machoDwarfSegment  = "__DWARF"
	machoDebugAbbrev   = "__debug_abbrev"
	machoDebugAddr     = "__debug_addr"
	machoDebugAranges  = "__debug_aranges"
	machoDebugFrame    = "__debug_frame"
	machoDebugInfo     = "__debug_info"
	machoDebugLine     = "__debug_line"
	machoDebugLineStr  = "__debug_line_str"
	machoDebugLoc      = "__debug_loc"
	machoDebugLoclists = "__debug_loclists"
	machoDebugMacinfo  = "__debug_macinfo"
	machoDebugRanges   = "__debug_ranges"
	machoDebugRnglists = "__debug_rnglists"
	machoDebugStr      = "__debug_str"
	machoDebugStrOffs  = "__debug_str_offs" // the name is cut at 16 bytes
)

// macKeptDebug are the sections that the linker joins, in the order in which
// it writes them.
var macKeptDebug = []string{
	machoDebugAbbrev, machoDebugInfo, machoDebugLine, machoDebugLineStr, machoDebugStr, machoDebugStrOffs, machoDebugAddr,
	machoDebugAranges, machoDebugRnglists, machoDebugRanges, machoDebugLoclists, machoDebugLoc, machoDebugMacinfo, machoDebugFrame,
}

// macDebugPart is the debug information of one object.
type macDebugPart struct {
	obj  *macObject
	secs map[string]*macSection
	base map[string]uint64 // where each of secs begins in the program's section
	refs []dwarfOffset
}

// dwarfOffset is a place in a debug section that holds the distance of
// something from the start of the section to.
type dwarfOffset struct {
	sec   string
	at    uint64
	width int // in bytes
	to    string
}

// collectDebug makes the sections of the segment __DWARF of the objects that
// have debug information. An object whose information the linker cannot read
// goes without, and the user is told: the program is none the worse.
func (im *macImage) collectDebug() {
	if im.opts.strip || im.opts.stripDebug {
		return
	}
	size := map[string]uint64{}
	for _, obj := range im.link.objects {
		part := &macDebugPart{obj: obj, secs: map[string]*macSection{}, base: map[string]uint64{}}
		for _, s := range obj.sections {
			if s.seg == machoDwarfSegment && s.size > 0 && !s.zerofill() {
				part.secs[s.name] = s
			}
		}
		if part.secs[machoDebugInfo] == nil {
			continue
		}
		refs, err := dwarfOffsets(func(name string) []byte {
			if s := part.secs[name]; s != nil {
				return s.data
			}
			return nil
		})
		if err == nil {
			err = part.checkRelocs()
		}
		if err != nil {
			if im.opts.warn != nil {
				im.opts.warn("linker: %s: its debug information is left out: %v", obj.name(), err)
			}
			continue
		}
		part.refs = refs
		for _, name := range macKeptDebug {
			if s := part.secs[name]; s != nil {
				part.base[name] = alignUp64(size[name], s.align)
				size[name] = part.base[name] + s.size
			}
		}
		im.debug = append(im.debug, part)
	}
	for _, name := range macKeptDebug {
		if size[name] > 0 {
			im.section(machoDwarfSegment, name, machoSecAttrDebug).size = size[name]
		}
	}
}

// checkRelocs is an error if a relocation of the debug information is of a
// kind that fillDebug does not apply.
func (p *macDebugPart) checkRelocs() error {
	for _, name := range macKeptDebug {
		s := p.secs[name]
		if s == nil {
			continue
		}
		for _, r := range s.relocs {
			if r.kind != machoRelUnsigned || r.minus != nil || r.sect != nil && r.sect.debug() || r.sym != nil && r.sym.sect != nil && r.sym.sect.debug() {
				return fmt.Errorf("section %s has %s at %#x", s, machoRelName(r.kind), r.offset)
			}
		}
	}
	return nil
}

// fillDebug makes the contents of the sections that collectDebug made.
func (im *macImage) fillDebug() error {
	le := binary.LittleEndian
	for _, p := range im.debug {
		out := func(name string) []byte { // the object's part of a section
			return im.byName[[2]string{machoDwarfSegment, name}].data[p.base[name]:]
		}
		for name := range p.base {
			s, data := p.secs[name], out(name)
			copy(data, s.data)
			for _, r := range s.relocs {
				addr := im.debugAddr(&r)
				if r.size == 8 {
					le.PutUint64(data[r.offset:], addr)
				} else {
					le.PutUint32(data[r.offset:], uint32(addr))
				}
			}
		}
		for _, r := range p.refs {
			data, add := out(r.sec)[r.at:], p.base[r.to]
			if r.width == 8 {
				le.PutUint64(data, le.Uint64(data)+add)
				continue
			}
			v := uint64(le.Uint32(data)) + add
			if v > math.MaxUint32 {
				return fmt.Errorf("linker: the debug information of the program is larger than 4 GiB; -Wl,-S leaves it out")
			}
			le.PutUint32(data, uint32(v))
		}
	}
	return nil
}

// debugAddr is the address that a relocation of the debug information is to,
// and 0 for what is not in the program.
func (im *macImage) debugAddr(r *macReloc) uint64 {
	if r.sym == nil {
		if r.sect.out == nil {
			return 0
		}
		return r.sect.out.addr + r.sect.outOff + uint64(r.addend)
	}
	ref, err := im.target(r.sym)
	if err != nil || ref.imported() {
		return 0
	}
	addr, _, err := im.addrOf(ref)
	if err != nil {
		return 0
	}
	return addr + uint64(r.addend)
}

// ── reading ───────────────────────────────────────────────────────────────

// dwarfReader reads a debug section. After a read past the end bad is set, and
// every read gives 0.
type dwarfReader struct {
	data []byte
	at   uint64
	bad  bool
	wide bool // the unit is of DWARF for 64 bits
}

func (r *dwarfReader) done() bool { return r.bad || r.at >= uint64(len(r.data)) }

// skip passes n bytes and returns them.
func (r *dwarfReader) skip(n uint64) []byte {
	if r.bad || n > uint64(len(r.data))-r.at {
		r.bad = true
		return nil
	}
	b := r.data[r.at : r.at+n]
	r.at += n
	return b
}

func (r *dwarfReader) uint(n uint64) uint64 {
	var v uint64
	for i, b := range r.skip(n) {
		v |= uint64(b) << (8 * i)
	}
	return v
}

func (r *dwarfReader) uleb() uint64 {
	var v uint64
	for shift := 0; ; shift += 7 {
		b := r.uint(1)
		if shift < 64 {
			v |= b & 0x7f << shift
		}
		if b&0x80 == 0 {
			return v
		}
	}
}

// str passes a string that ends with a zero.
func (r *dwarfReader) str() {
	if !r.bad {
		if n := bytes.IndexByte(r.data[r.at:], 0); n >= 0 {
			r.at += uint64(n) + 1
			return
		}
	}
	r.bad = true
}

// width is the size of a distance in another section.
func (r *dwarfReader) width() uint64 {
	if r.wide {
		return 8
	}
	return 4
}

// unit reads the length that a unit begins with and returns a reader of this
// unit alone, and passes the unit. The places of the two are the same.
func (r *dwarfReader) unit() *dwarfReader {
	n := r.uint(4)
	wide := n == 0xffffffff
	if wide {
		n = r.uint(8)
	}
	start := r.at
	r.skip(n)
	if r.bad {
		return &dwarfReader{bad: true}
	}
	return &dwarfReader{data: r.data[:r.at], at: start, wide: wide}
}

// Forms and attributes of DWARF, by their names without DW_FORM_ and DW_AT_.
// dwarf5.go writes some of them.
const (
	dwFormAddr          = 0x01
	dwFormBlock2        = 0x03
	dwFormBlock4        = 0x04
	dwFormData2         = 0x05
	dwFormData4         = 0x06
	dwFormData8         = 0x07
	dwFormString        = 0x08
	dwFormBlock         = 0x09
	dwFormBlock1        = 0x0a
	dwFormData1         = 0x0b
	dwFormFlag          = 0x0c
	dwFormSdata         = 0x0d
	dwFormStrp          = 0x0e
	dwFormUdata         = 0x0f
	dwFormRefAddr       = 0x10
	dwFormRef1          = 0x11
	dwFormRef2          = 0x12
	dwFormRef4          = 0x13
	dwFormRef8          = 0x14
	dwFormRefUdata      = 0x15
	dwFormIndirect      = 0x16
	dwFormSecOffset     = 0x17
	dwFormExprloc       = 0x18
	dwFormFlagPresent   = 0x19
	dwFormStrx          = 0x1a
	dwFormAddrx         = 0x1b
	dwFormData16        = 0x1e
	dwFormLineStrp      = 0x1f
	dwFormRefSig8       = 0x20
	dwFormImplicitConst = 0x21
	dwFormLoclistx      = 0x22
	dwFormRnglistx      = 0x23
	dwFormStrx1         = 0x25
	dwFormStrx2         = 0x26
	dwFormStrx3         = 0x27
	dwFormStrx4         = 0x28
	dwFormAddrx1        = 0x29
	dwFormAddrx2        = 0x2a
	dwFormAddrx3        = 0x2b
	dwFormAddrx4        = 0x2c

	dwUnitType         = 0x02 // DW_UT_type
	dwUnitSkeleton     = 0x04
	dwUnitSplitCompile = 0x05
	dwUnitSplitType    = 0x06
)

// dwarfSectionOfAttr is the section that an attribute is a distance in, by the
// number of the attribute: in version 5, and before it where that is another.
var dwarfSectionOfAttr = map[uint64][2]string{
	0x10: {machoDebugLine},                       // stmt_list
	0x55: {machoDebugRnglists, machoDebugRanges}, // ranges
	0x2c: {machoDebugRnglists, machoDebugRanges}, // start_scope
	0x43: {machoDebugMacinfo},                    // macro_info
	0x72: {machoDebugStrOffs},                    // str_offsets_base
	0x73: {machoDebugAddr},                       // addr_base
	0x74: {machoDebugRnglists},                   // rnglists_base
	0x8c: {machoDebugLoclists},                   // loclists_base
	0x02: {machoDebugLoclists, machoDebugLoc},    // location
	0x19: {machoDebugLoclists, machoDebugLoc},    // string_length
	0x2a: {machoDebugLoclists, machoDebugLoc},    // return_addr
	0x38: {machoDebugLoclists, machoDebugLoc},    // data_member_location
	0x40: {machoDebugLoclists, machoDebugLoc},    // frame_base
	0x46: {machoDebugLoclists, machoDebugLoc},    // segment
	0x48: {machoDebugLoclists, machoDebugLoc},    // static_link
	0x4a: {machoDebugLoclists, machoDebugLoc},    // use_location
	0x4d: {machoDebugLoclists, machoDebugLoc},    // vtable_elem_location
}

// dwarfAbbrev is an entry of an abbreviation table.
type dwarfAbbrev struct{ attrs [][2]uint64 } // attribute, form

// readAbbrevs reads the abbreviation table at a place of its section.
func readAbbrevs(data []byte, at uint64) (map[uint64]dwarfAbbrev, error) {
	table := map[uint64]dwarfAbbrev{}
	r := &dwarfReader{data: data, at: min(at, uint64(len(data)))}
	for {
		code := r.uleb()
		if r.bad {
			return nil, fmt.Errorf("the abbreviation table at %#x has no end", at)
		}
		if code == 0 {
			return table, nil
		}
		r.uleb()  // the tag
		r.uint(1) // whether it has children
		var a dwarfAbbrev
		for {
			attr, form := r.uleb(), r.uleb()
			if form == dwFormImplicitConst {
				r.uleb() // the value, which is signed and as long
			}
			if attr == 0 && form == 0 {
				break
			}
			a.attrs = append(a.attrs, [2]uint64{attr, form})
		}
		table[code] = a
	}
}

// dwarfOffsets finds every place of an object's debug sections that holds a
// distance in another one.
func dwarfOffsets(section func(name string) []byte) ([]dwarfOffset, error) {
	var refs []dwarfOffset
	// offset passes a distance in the section to.
	offset := func(r *dwarfReader, sec, to string) uint64 {
		at, width := r.at, r.width()
		v := r.uint(width)
		if !r.bad && to != "" && section(to) != nil {
			refs = append(refs, dwarfOffset{sec, at, int(width), to})
		}
		return v
	}
	// form passes the value of an attribute.
	var form func(r *dwarfReader, sec string, attr, f, version, addrSize uint64) error
	form = func(r *dwarfReader, sec string, attr, f, version, addrSize uint64) error {
		switch f {
		case dwFormFlagPresent, dwFormImplicitConst:
		case dwFormAddr:
			r.skip(addrSize)
		case dwFormData1, dwFormFlag, dwFormRef1, dwFormStrx1, dwFormAddrx1:
			r.skip(1)
		case dwFormData2, dwFormRef2, dwFormStrx2, dwFormAddrx2:
			r.skip(2)
		case dwFormStrx3, dwFormAddrx3:
			r.skip(3)
		case dwFormData4, dwFormData8:
			size := uint64(4)
			if f == dwFormData8 {
				size = 8
			}
			if version < 4 && size == r.width() && dwarfSectionOfAttr[attr][0] != "" && attr != 0x38 {
				return form(r, sec, attr, dwFormSecOffset, version, addrSize) // what version 3 has for it
			}
			r.skip(size)
		case dwFormRef4, dwFormStrx4, dwFormAddrx4:
			r.skip(4)
		case dwFormRef8, dwFormRefSig8:
			r.skip(8)
		case dwFormData16:
			r.skip(16)
		case dwFormSdata, dwFormUdata, dwFormRefUdata, dwFormStrx, dwFormAddrx, dwFormLoclistx, dwFormRnglistx:
			r.uleb()
		case dwFormString:
			r.str()
		case dwFormBlock1:
			r.skip(r.uint(1))
		case dwFormBlock2:
			r.skip(r.uint(2))
		case dwFormBlock4:
			r.skip(r.uint(4))
		case dwFormBlock, dwFormExprloc:
			r.skip(r.uleb())
		case dwFormStrp:
			offset(r, sec, machoDebugStr)
		case dwFormLineStrp:
			offset(r, sec, machoDebugLineStr)
		case dwFormRefAddr:
			if version < 3 {
				r.wide = addrSize == 8
				offset(r, sec, machoDebugInfo)
				r.wide = false
				break
			}
			offset(r, sec, machoDebugInfo)
		case dwFormSecOffset:
			to := dwarfSectionOfAttr[attr]
			if version < 5 && to[1] != "" {
				offset(r, sec, to[1])
			} else {
				offset(r, sec, to[0])
			}
		case dwFormIndirect:
			return form(r, sec, attr, r.uleb(), version, addrSize)
		default:
			return fmt.Errorf("form %#x of an attribute is unknown", f)
		}
		return nil
	}

	tables := map[uint64]map[uint64]dwarfAbbrev{}
	for all := (&dwarfReader{data: section(machoDebugInfo)}); !all.done(); {
		r := all.unit()
		version := r.uint(2)
		var table, addrSize uint64
		switch {
		case version == 5:
			kind := r.uint(1)
			addrSize = r.uint(1)
			table = offset(r, machoDebugInfo, machoDebugAbbrev)
			switch kind {
			case dwUnitSkeleton, dwUnitSplitCompile:
				r.skip(8)
			case dwUnitType, dwUnitSplitType:
				r.skip(8 + r.width())
			}
		case version >= 2 && version <= 4:
			table = offset(r, machoDebugInfo, machoDebugAbbrev)
			addrSize = r.uint(1)
		case !r.bad:
			return nil, fmt.Errorf("version %d of DWARF", version)
		}
		abbrevs, ok := tables[table]
		if !ok && !r.bad {
			var err error
			if abbrevs, err = readAbbrevs(section(machoDebugAbbrev), table); err != nil {
				return nil, err
			}
			tables[table] = abbrevs
		}
		for !r.done() {
			code := r.uleb()
			if code == 0 {
				continue // the end of the children of an entry
			}
			a, ok := abbrevs[code]
			if !ok {
				return nil, fmt.Errorf("the entry before %#x of %s has no abbreviation", r.at, machoDebugInfo)
			}
			for _, attr := range a.attrs {
				if err := form(r, machoDebugInfo, attr[0], attr[1], version, addrSize); err != nil {
					return nil, err
				}
			}
		}
		if r.bad {
			return nil, fmt.Errorf("section %s ends early", machoDebugInfo)
		}
	}

	for all := (&dwarfReader{data: section(machoDebugLine)}); !all.done(); {
		r := all.unit()
		version := r.uint(2)
		if version < 5 {
			continue // the names are in the table itself
		}
		addrSize := r.uint(1)
		r.skip(1)         // the size of a segment's number
		r.skip(r.width()) // the length of the header
		r.skip(5)
		r.skip(max(r.uint(1), 1) - 1) // how many operands each opcode has
		for range 2 {                 // the directories, and then the files
			formats := make([][2]uint64, r.uint(1))
			for i := range formats {
				formats[i] = [2]uint64{r.uleb(), r.uleb()}
			}
			for n := min(r.uleb(), uint64(len(r.data))); n > 0 && !r.bad && len(formats) > 0; n-- {
				for _, f := range formats {
					if err := form(r, machoDebugLine, 0, f[1], version, addrSize); err != nil {
						return nil, err
					}
				}
			}
		}
		if r.bad {
			return nil, fmt.Errorf("a header of section %s ends early", machoDebugLine)
		}
	}

	for all := (&dwarfReader{data: section(machoDebugAranges)}); !all.done(); {
		r := all.unit()
		r.skip(2)
		offset(r, machoDebugAranges, machoDebugInfo)
	}
	for all := (&dwarfReader{data: section(machoDebugStrOffs)}); !all.done(); {
		r := all.unit()
		for r.skip(4); !r.done(); {
			offset(r, machoDebugStrOffs, machoDebugStr)
		}
	}
	for all := (&dwarfReader{data: section(machoDebugFrame)}); !all.done(); {
		r := all.unit()
		at := *r
		if id := r.uint(r.width()); id != 0xffffffff && id != math.MaxUint64 {
			offset(&at, machoDebugFrame, machoDebugFrame) // of a function: where its CIE is
		}
	}
	for _, name := range []string{machoDebugAranges, machoDebugStrOffs, machoDebugFrame} {
		all := &dwarfReader{data: section(name)}
		for !all.done() {
			if all.unit().bad {
				return nil, errors.New("section " + name + " ends early")
			}
		}
	}
	return refs, nil
}
