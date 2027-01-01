package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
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

// machoDwarfSegment is the segment that the sections are in, in an object file
// and in the program.
const machoDwarfSegment = "__DWARF"

// dwarfSec is a debug section that the linker joins, in the order in which it
// writes them.
type dwarfSec uint8

const (
	dwarfNone dwarfSec = iota
	dwarfAbbrev
	dwarfInfo
	dwarfLine
	dwarfLineStr
	dwarfStr
	dwarfStrOffs
	dwarfAddr
	dwarfAranges
	dwarfRnglists
	dwarfRanges
	dwarfLoclists
	dwarfLoc
	dwarfMacinfo
	dwarfFrame
	dwarfSecs // how many
)

// The names of an object file of macOS, which are cut at 16 bytes.
var dwarfSecNames = [dwarfSecs]string{
	dwarfAbbrev: "__debug_abbrev", dwarfInfo: "__debug_info", dwarfLine: "__debug_line", dwarfLineStr: "__debug_line_str",
	dwarfStr: "__debug_str", dwarfStrOffs: "__debug_str_offs", dwarfAddr: "__debug_addr", dwarfAranges: "__debug_aranges",
	dwarfRnglists: "__debug_rnglists", dwarfRanges: "__debug_ranges", dwarfLoclists: "__debug_loclists", dwarfLoc: "__debug_loc",
	dwarfMacinfo: "__debug_macinfo", dwarfFrame: "__debug_frame",
}

// What is left for the program's own in a file with debug information: room
// for the tables that the linker makes, which are not there yet.
const (
	macMostSections = 255 - 15
	macMostBytes    = math.MaxUint32 - 1<<28
)

func (s dwarfSec) String() string { return dwarfSecNames[s] }

// macDebugPart is the debug information of one object.
type macDebugPart struct {
	obj  *macObject
	secs [dwarfSecs]*macSection
	refs []dwarfOffset
}

// dwarfOffset is a place in the debug section sec that holds, in width bytes,
// the distance of something from the start of the section to.
type dwarfOffset struct {
	at      uint64
	sec, to dwarfSec
	width   uint8
}

// collectDebug adds the debug sections of the objects to the program. An
// object whose information the linker cannot read goes without, and the user is
// told: the program is none the worse.
func (im *macImage) collectDebug() {
	if im.opts.strip || im.opts.stripDebug {
		return
	}
	for _, obj := range im.link.objects {
		part := &macDebugPart{obj: obj}
		for _, s := range obj.sections {
			if i := slices.Index(dwarfSecNames[:], s.name); i > 0 && s.seg == machoDwarfSegment && s.size > 0 && !s.zerofill() {
				part.secs[i] = s
			}
		}
		if part.secs[dwarfInfo] == nil {
			continue
		}
		if err := part.read(); err != nil {
			if im.opts.warn != nil {
				im.opts.warn("%s: its debug information is left out: %v", obj.name(), err)
			}
			continue
		}
		im.debug = append(im.debug, part)
	}
	// A file has up to 255 sections and 4 GiB. The program comes first.
	size := uint64(0)
	for _, o := range im.order {
		for _, p := range o.parts {
			if !p.zerofill() {
				size += p.size
			}
		}
	}
	for _, part := range im.debug {
		for _, s := range part.secs {
			if s != nil {
				size += s.size
			}
		}
	}
	if len(im.debug) > 0 && (len(im.order)+int(dwarfSecs) > macMostSections || size > macMostBytes) {
		if im.opts.warn != nil {
			im.opts.warn("the debug information is left out: the file has no room for it")
		}
		im.debug = nil
	}
	for sec, name := range dwarfSecNames {
		for _, part := range im.debug {
			if s := part.secs[sec]; s != nil {
				s.out = im.section(machoDwarfSegment, name, machoSecAttrDebug)
				s.out.parts = append(s.out.parts, s)
				s.out.align = max(s.out.align, s.align)
			}
		}
	}
}

// read finds the references between the sections, and is an error if one of
// the others is of a kind that relocateDebug does not apply.
func (p *macDebugPart) read() (err error) {
	var data [dwarfSecs][]byte
	for i, s := range p.secs {
		if s == nil {
			continue
		}
		data[i] = s.data
		for _, r := range s.relocs {
			if r.kind != machoRelUnsigned || r.minus != nil || r.sect != nil && r.sect.debug() || r.sym != nil && r.sym.sect != nil && r.sym.sect.debug() {
				return fmt.Errorf("section %s has %s at %#x", s, machoRelName(r.kind), r.offset)
			}
		}
	}
	p.refs, err = dwarfOffsets(data)
	return err
}

// relocateDebug sets the addresses in the debug section s of an object file in
// out, which is its bytes in the program. What is not in the program has the
// address 0. dyld does not change them when it loads the program elsewhere, and
// a debugger knows that. replaced are the variables of the object that the
// program does not use, by their places.
func (im *macImage) relocateDebug(s *macSection, out []byte, replaced map[macDebugPlace]*macSymbol) {
	for i := range s.relocs {
		r := &s.relocs[i]
		if r.sym == nil {
			if sym := replaced[macDebugPlace{r.sect, uint64(r.addend)}]; sym != nil {
				named := *r
				named.sect, named.sym, named.addend = nil, sym, 0
				r = &named
			}
		}
		ref, addr, _, err := im.resolve(s, r)
		if err != nil || ref.imported() {
			addr = 0
		}
		if r.size == 8 {
			binary.LittleEndian.PutUint64(out[r.offset:], addr)
		} else {
			binary.LittleEndian.PutUint32(out[r.offset:], uint32(addr))
		}
	}
}

type macDebugPlace struct {
	sect *macSection
	off  uint64
}

// replaced finds the weak variables of an object that another file's
// definition replaced. clang refers to them by the place where they are.
func (im *macImage) replaced(obj *macObject) map[macDebugPlace]*macSymbol {
	var found map[macDebugPlace]*macSymbol
	for _, s := range obj.syms {
		if s.kind != macDefined || !s.global() || s.sect.code() {
			continue
		}
		if g := im.link.globals[s.name]; g != nil && g.def != nil && g.def != s {
			if found == nil {
				found = map[macDebugPlace]*macSymbol{}
			}
			found[macDebugPlace{s.sect, s.value}] = s
		}
	}
	if found != nil {
		// Another name of the same place may be one that the program uses.
		for _, s := range obj.syms {
			if s.kind == macDefined && (!s.global() || im.link.globals[s.name] != nil && im.link.globals[s.name].def == s) && !macPrivateLabel(s.name) {
				delete(found, macDebugPlace{s.sect, s.value})
			}
		}
	}
	return found
}

// joinDebug makes the contents of the debug sections: the addresses, and the
// references between the sections, each to the part of its object.
func (im *macImage) joinDebug() {
	le := binary.LittleEndian
	for _, p := range im.debug {
		var out [dwarfSecs][]byte
		replaced := im.replaced(p.obj)
		for i, s := range p.secs {
			if s != nil {
				out[i] = s.out.data[s.outOff:]
				switch dwarfSec(i) {
				case dwarfAranges, dwarfRnglists, dwarfRanges:
					im.relocateDebug(s, out[i], nil) // spans of the object's own
				default:
					im.relocateDebug(s, out[i], replaced)
				}
			}
		}
		for _, r := range p.refs {
			data, add := out[r.sec][r.at:], p.secs[r.to].outOff
			if r.width == 8 {
				le.PutUint64(data, le.Uint64(data)+add)
				continue
			}
			le.PutUint32(data, le.Uint32(data)+uint32(add))
		}
	}
}

// ── reading ───────────────────────────────────────────────────────────────

// dwarfReader reads a debug section. After a read past the end bad is set, and
// every read gives 0.
type dwarfReader struct {
	data []byte
	at   uint64
	bad  bool

	sec dwarfSec
	// Of the unit:
	wide              bool // it is of DWARF for 64 bits
	version, addrSize uint64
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
	return &dwarfReader{data: r.data[:r.at], at: start, sec: r.sec, wide: wide}
}

// Forms and attributes of DWARF, by their names without DW_FORM_ and DW_AT_.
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
var dwarfSectionOfAttr = map[uint64][2]dwarfSec{
	0x10:   {dwarfLine},                  // stmt_list
	0x55:   {dwarfRnglists, dwarfRanges}, // ranges
	0x2c:   {dwarfRnglists, dwarfRanges}, // start_scope
	0x79:   {dwarfNone},                  // macros, which are left out
	0x2119: {dwarfNone},                  // GNU_macros, the same before version 5
	0x2137: {dwarfLoclists, dwarfLoc},    // GNU_locviews
	0x43:   {dwarfMacinfo},               // macro_info
	0x72:   {dwarfStrOffs},               // str_offsets_base
	0x73:   {dwarfAddr},                  // addr_base
	0x74:   {dwarfRnglists},              // rnglists_base
	0x8c:   {dwarfLoclists},              // loclists_base
	0x02:   {dwarfLoclists, dwarfLoc},    // location
	0x19:   {dwarfLoclists, dwarfLoc},    // string_length
	0x2a:   {dwarfLoclists, dwarfLoc},    // return_addr
	0x38:   {dwarfLoclists, dwarfLoc},    // data_member_location
	0x40:   {dwarfLoclists, dwarfLoc},    // frame_base
	0x46:   {dwarfLoclists, dwarfLoc},    // segment
	0x48:   {dwarfLoclists, dwarfLoc},    // static_link
	0x4a:   {dwarfLoclists, dwarfLoc},    // use_location
	0x4d:   {dwarfLoclists, dwarfLoc},    // vtable_elem_location
}

// dwarfAttr is an attribute of an abbreviation: its number, and the form of its
// value.
type dwarfAttr struct{ attr, form uint64 }

// readAbbrevs reads the abbreviation table at a place of its section.
func readAbbrevs(data []byte, at uint64) (map[uint64][]dwarfAttr, error) {
	table := map[uint64][]dwarfAttr{}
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
		var attrs []dwarfAttr
		for {
			a := dwarfAttr{r.uleb(), r.uleb()}
			if a.form == dwFormImplicitConst {
				r.uleb() // the value, which is signed and as long
			}
			if a == (dwarfAttr{}) {
				break
			}
			attrs = append(attrs, a)
		}
		table[code] = attrs
	}
}

// dwarfOffsets finds every place of an object's debug sections, which data
// has, that holds a distance in another one.
func dwarfOffsets(data [dwarfSecs][]byte) ([]dwarfOffset, error) {
	f := &offsetFinder{data: data, tables: map[uint64]map[uint64][]dwarfAttr{}}
	for _, part := range []struct {
		sec  dwarfSec
		unit func(r *dwarfReader) error
	}{
		{dwarfInfo, f.infoUnit},
		{dwarfLine, f.lineUnit},
		{dwarfAranges, func(r *dwarfReader) error {
			r.skip(2)
			f.offset(r, dwarfInfo)
			return nil
		}},
		{dwarfStrOffs, func(r *dwarfReader) error {
			for r.skip(4); !r.done(); {
				f.offset(r, dwarfStr)
			}
			return nil
		}},
		{dwarfFrame, func(r *dwarfReader) error {
			at := *r
			if id := r.uint(r.width()); id != 0xffffffff && id != math.MaxUint64 {
				f.offset(&at, dwarfFrame) // of a function: where its CIE is
			}
			return nil
		}},
	} {
		for all := (&dwarfReader{data: data[part.sec], sec: part.sec}); !all.done(); {
			r := all.unit()
			if !r.bad {
				if err := part.unit(r); err != nil {
					return nil, err
				}
			}
			if r.bad {
				return nil, fmt.Errorf("section %s ends early", part.sec)
			}
		}
	}
	return f.refs, nil
}

// offsetFinder is the state of dwarfOffsets.
type offsetFinder struct {
	data   [dwarfSecs][]byte
	refs   []dwarfOffset
	tables map[uint64]map[uint64][]dwarfAttr // of abbreviations, by their places
}

// offset passes a distance in the section to.
func (f *offsetFinder) offset(r *dwarfReader, to dwarfSec) uint64 {
	at, width := r.at, r.width()
	v := r.uint(width)
	if !r.bad && len(f.data[to]) > 0 {
		f.refs = append(f.refs, dwarfOffset{at: at, sec: r.sec, to: to, width: uint8(width)})
	}
	return v
}

// form passes the value of an attribute.
func (f *offsetFinder) form(r *dwarfReader, a dwarfAttr) error {
	switch a.form {
	case dwFormFlagPresent, dwFormImplicitConst:
	case dwFormAddr:
		r.skip(r.addrSize)
	case dwFormData1, dwFormFlag, dwFormRef1, dwFormStrx1, dwFormAddrx1:
		r.skip(1)
	case dwFormData2, dwFormRef2, dwFormStrx2, dwFormAddrx2:
		r.skip(2)
	case dwFormStrx3, dwFormAddrx3:
		r.skip(3)
	case dwFormData4, dwFormData8:
		size := uint64(4)
		if a.form == dwFormData8 {
			size = 8
		}
		if r.version < 4 && size == r.width() && dwarfSectionOfAttr[a.attr][0] != dwarfNone && a.attr != 0x38 {
			return f.form(r, dwarfAttr{a.attr, dwFormSecOffset}) // what version 3 has for it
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
		f.offset(r, dwarfStr)
	case dwFormLineStrp:
		f.offset(r, dwarfLineStr)
	case dwFormRefAddr:
		wide := r.wide
		if r.version < 3 {
			r.wide = r.addrSize == 8 // version 2 has an address
		}
		f.offset(r, dwarfInfo)
		r.wide = wide
	case dwFormSecOffset:
		to, ok := dwarfSectionOfAttr[a.attr]
		if !ok {
			return fmt.Errorf("attribute %#x is a distance in a section that is not known", a.attr)
		}
		if r.version < 5 && to[1] != dwarfNone {
			to[0] = to[1]
		}
		f.offset(r, to[0])
	case dwFormIndirect:
		return f.form(r, dwarfAttr{a.attr, r.uleb()})
	default:
		return fmt.Errorf("form %#x of an attribute is unknown", a.form)
	}
	return nil
}

// infoUnit passes a unit of the entries.
func (f *offsetFinder) infoUnit(r *dwarfReader) error {
	var table uint64
	switch r.version = r.uint(2); {
	case r.version == 5:
		kind := r.uint(1)
		r.addrSize = r.uint(1)
		table = f.offset(r, dwarfAbbrev)
		switch kind {
		case dwUnitSkeleton, dwUnitSplitCompile:
			r.skip(8)
		case dwUnitType, dwUnitSplitType:
			r.skip(8 + r.width())
		}
	case r.version >= 2 && r.version <= 4:
		table = f.offset(r, dwarfAbbrev)
		r.addrSize = r.uint(1)
	case !r.bad:
		return fmt.Errorf("version %d of DWARF", r.version)
	}
	abbrevs, ok := f.tables[table]
	if !ok && !r.bad {
		var err error
		if abbrevs, err = readAbbrevs(f.data[dwarfAbbrev], table); err != nil {
			return err
		}
		f.tables[table] = abbrevs
	}
	for !r.done() {
		code := r.uleb()
		if code == 0 {
			continue // the end of the children of an entry
		}
		attrs, ok := abbrevs[code]
		if !ok {
			return fmt.Errorf("the entry before %#x of %s has no abbreviation", r.at, r.sec)
		}
		for _, a := range attrs {
			if err := f.form(r, a); err != nil {
				return err
			}
		}
	}
	return nil
}

// lineUnit passes the header of a table of lines.
func (f *offsetFinder) lineUnit(r *dwarfReader) error {
	if r.version = r.uint(2); r.version < 5 {
		return nil // the names are in the table itself
	}
	r.addrSize = r.uint(1)
	r.skip(1)         // the size of a segment's number
	r.skip(r.width()) // the length of the header
	r.skip(5)
	r.skip(max(r.uint(1), 1) - 1) // how many operands each opcode has
	for range 2 {                 // the directories, and then the files
		formats := make([]dwarfAttr, r.uint(1))
		for i := range formats {
			r.uleb() // what it is
			formats[i].form = r.uleb()
		}
		for n := min(r.uleb(), uint64(len(r.data))); n > 0 && !r.bad && len(formats) > 0; n-- {
			for _, a := range formats {
				if err := f.form(r, a); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
