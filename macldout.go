// macldout.go — the linker for macOS lays a program out and writes it
// (GAST-154).
//
// macResolve (macldresolve.go) says what the program is made of. Here it gets
// its shape, which is the one that dyld, the loader of macOS, takes:
//
//	__PAGEZERO   4 GiB with nothing in them, so that a null pointer and
//	             every address of 32 bits is a fault
//	__TEXT       read and execute. It begins with the header of the file
//	             and the load commands; then the code, the stubs through
//	             which the program calls a library, and the constants
//	__DATA_CONST the table of addresses (GOT) and the constants that hold
//	             addresses: dyld writes them when the program starts and
//	             then makes them read-only
//	__DATA       what the program writes: variables, the descriptors and the
//	             first values of thread-local variables, and at the end
//	             what begins as zeros and is not in the file
//	__LINKEDIT   what only dyld and tools read: where the addresses are
//	             that it has to set (macldfixup.go), the symbols
//	             (macldsyms.go) and the signature (macldsign.go)
//
// Each begins at a multiple of 16 KiB, the size of a page on Apple's
// processors. A program has no start-up code of its own and no fixed address:
// dyld puts it somewhere, sets the addresses in it, and calls main, which
// LC_MAIN names by its place in the file.
//
// Nothing of a library is in the program. A call to a function of one goes to
// a stub of three instructions that jumps through the GOT; the address of a
// variable of one is read from the GOT. Everything else is direct, since the
// distance between two places of the program is the same wherever dyld puts
// it.
//
// The sections of the object files are joined whole, in the order of the
// command: nothing is merged (two equal string literals stay two) and nothing
// that is not referred to is left out. What a debugger reads is a segment of
// its own, __DWARF, before __LINKEDIT (macldwarf.go). What the unwinder reads
// is made into one table (macldunwind.go).
//
// A library that programs are linked with (-dylib) and a plug-in that a
// program loads when it runs (-bundle) are the same file with three
// differences (GAST-156). They have no __PAGEZERO and begin at address 0,
// since dyld puts them where there is room beside the program. They have no
// main, and so no LC_MAIN and no loader of their own. And a library says the
// name that a program is to name it by (LC_ID_DYLIB, the install name), with
// its two versions; a plug-in has no name, since nothing is linked with it.
// What a plug-in leaves undefined it finds in the program that loads it:
// -bundle_loader names that program, and the plug-in's references to it have
// a number of their own where a library's number would be.
package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/bits"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Numbers of a Mach-O program (<mach-o/loader.h>).
const (
	machoTypeExecute = 2 // MH_EXECUTE; MH_DYLIB and MH_BUNDLE are in maclddylib.go
	machoPageSize    = 0x4000
	machoImageBase   = 0x100000000 // where __TEXT is when nothing moves the program
	machoHeaderLen   = 32
	machoSegmentLen  = 72
	machoSectionLen  = 80
	// machoHeaderPad is the room that is left after the load commands, for
	// a tool that adds one to the finished program (install_name_tool).
	machoHeaderPad = 32

	machoFlagNoUndefs = 0x1
	machoFlagDyldLink = 0x4
	machoFlagTwoLevel = 0x80
	machoFlagPIE      = 0x200000
	// machoFlagNoReexports is, for a library, that it hands no other
	// library on: dyld then need not look.
	machoFlagNoReexports = 0x100000
	machoFlagHasTLV      = 0x800000

	machoLCLoadDylib         = 0xc
	machoLCLoadDylinker      = 0xe
	machoLCUUID              = 0x1b
	machoLCCodeSignature     = 0x1d
	machoLCFunctionStarts    = 0x26
	machoLCDataInCode        = 0x29
	machoLCSourceVersion     = 0x2a
	machoLCLoadWeakDylib     = 0x80000018
	machoLCRpath             = 0x8000001c
	machoLCMain              = 0x80000028
	machoLCDyldChainedFixups = 0x80000034

	machoSecNonLazyPointers = 0x6
	machoSecSymbolStubs     = 0x8
	machoSegReadOnly        = 0x10 // SG_READ_ONLY: read-only once dyld has set the addresses

	machoProtRead  = 1
	machoProtWrite = 2
	machoProtExec  = 4

	macDyldPath = "/usr/lib/dyld"
)

// macOutSection is a section of the program: the sections of that name of the
// object files one after the other, or a table that the linker makes.
type macOutSection struct {
	seg, name string
	flags     uint32
	align     uint64
	addr      uint64
	size      uint64
	offset    uint64 // in the file
	parts     []*macSection
	data      []byte // what the file has of it
	// reserved1 is, for a table of stubs or of addresses, where its
	// entries begin in the table of indirect symbols; reserved2 the size
	// of a stub.
	reserved1, reserved2 uint32
	// index is its number in the file, from 1; 0 for one that is empty,
	// which is not written.
	index int
}

func (s *macOutSection) kind() uint32 { return s.flags & machoSecTypeMask }

func (s *macOutSection) zerofill() bool { return machoZeroType(s.flags) }

func (s *macOutSection) String() string { return s.seg + "," + s.name }

func (s *macOutSection) is(k machoSectionKind) bool { return s.seg == k.seg && s.name == k.name }

// macOutSegment is a segment of the program.
type macOutSegment struct {
	name              string
	addr, vmsize      uint64
	fileoff, filesize uint64
	prot, flags       uint32
	all               []*macOutSection // in their order
	sections          []*macOutSection // those of all that are written
}

// macRef is what a reference of the program is to, once the symbols are
// resolved: a definition in the program, or a symbol that a library has or
// the linker defines.
type macRef struct {
	sym *macSymbol
	g   *macGlobal
}

// imported reports whether the program gets the address when it starts.
func (r macRef) imported() bool { return r.g != nil && !r.g.linker }

func (r macRef) name() string {
	if r.sym != nil {
		return r.sym.name
	}
	return r.g.name
}

// macSlots is a table that the linker makes with one entry for each thing
// that needs one: the GOT, the stubs.
type macSlots struct {
	sec  *macOutSection
	refs []macRef
	at   map[macRef]int
}

func (t *macSlots) add(r macRef) {
	if t.at == nil {
		t.at = map[macRef]int{}
	}
	if _, ok := t.at[r]; !ok {
		t.at[r] = len(t.refs)
		t.refs = append(t.refs, r)
	}
}

// addr is where the entry of r is.
func (t *macSlots) addr(r macRef, size uint64) uint64 { return t.sec.addr + uint64(t.at[r])*size }

// macImage is a program that is being laid out.
type macImage struct {
	opts     macLinkOptions
	link     *macLink
	segs     []*macOutSegment // those that are written, without __PAGEZERO and __LINKEDIT
	secs     []*macOutSection // those that are written, in the order of the file
	order    []*macOutSection // all, in the order in which they were first seen
	byName   map[[2]string]*macOutSection
	common   map[*macSymbol]uint64 // a tentative definition: where it is in __common
	commons  *macOutSection
	got      macSlots // 8 bytes each
	stubs    macSlots // 12 bytes each
	tlvPtrs  macSlots // 8 bytes each: the descriptors of thread-local variables of libraries
	fixups   []macFixup
	tlvStart uint64 // where the first values of thread-local variables begin
	ordinals map[string]int
	entry    uint64
	// base is the address of the start of the file: 4 GiB for a program,
	// which has __PAGEZERO below it, and 0 for a library or a plug-in.
	base uint64
	// exportOnly and exportNot are the lists of the command that say what
	// is exported (macldexport.go).
	exportOnly, exportNot macNameSet
	linkedit              macOutSegment
	edit                  macEdit
	unwind                macUnwind       // the table for the unwinder (macldunwind.go)
	debug                 []*macDebugPart // the objects with debug information (macldwarf.go)
}

const (
	macStubLen = 12
	macPtrLen  = 8
)

// macLinkProgram links the program that opts describes and returns the file.
//
// A library or a plug-in is linked here too: opts.kind says which.
func macLinkProgram(opts macLinkOptions) ([]byte, error) {
	opts, err := opts.settled()
	if err != nil {
		return nil, err
	}
	if opts.entry != "" && !slices.Contains(opts.roots, opts.entry) {
		opts.roots = append(slices.Clone(opts.roots), opts.entry)
	}
	link, err := macResolve(opts)
	if err != nil {
		// The symbol that every program needs, with what it is for.
		if msg := err.Error(); opts.kind == macProgramFile && strings.Contains(msg, "'"+opts.entry+"' (referenced by the command)") {
			return nil, fmt.Errorf("%s\n  ('%s' is where the program starts; -e names another symbol)", msg, opts.entry)
		}
		return nil, err
	}
	return macWriteProgram(link, opts)
}

// macWriteProgram lays out the program that link is and returns the file.
func macWriteProgram(link *macLink, opts macLinkOptions) ([]byte, error) {
	_, data, err := macBuildProgram(link, opts)
	return data, err
}

// macBuildProgram is macWriteProgram, and returns the layout with the file,
// for the tests that check one against the other.
func macBuildProgram(link *macLink, opts macLinkOptions) (*macImage, []byte, error) {
	opts, err := opts.settled()
	if err != nil {
		return nil, nil, err
	}
	im := &macImage{opts: opts, link: link, byName: map[[2]string]*macOutSection{},
		common: map[*macSymbol]uint64{}, ordinals: map[string]int{}}
	if opts.kind == macProgramFile {
		im.base = machoImageBase
	}
	if err := im.exportLists(); err != nil {
		return nil, nil, err
	}
	for i, lib := range link.libraries {
		im.ordinals[lib.installName] = i + 1
	}
	if len(link.libraries) >= machoDynamicLookupOrdinal-1 {
		return nil, nil, fmt.Errorf("linker: the program names %d libraries, and a program for macOS can name %d",
			len(link.libraries), machoDynamicLookupOrdinal-2)
	}
	if err := im.collect(); err != nil {
		return nil, nil, err
	}
	if err := im.layout(); err != nil {
		return nil, nil, err
	}
	if err := im.fill(); err != nil {
		return nil, nil, err
	}
	data, err := im.file()
	return im, data, err
}

// macLinked reports whether a section of an object file is part of the
// program like all others. What a debugger reads is joined by itself
// (macldwarf.go). __LD,__compact_unwind is not there, whatever its attributes:
// the linker makes the table for the unwinder of it (macldunwind.go).
func macLinked(s *macSection) bool { return !s.debug() && !s.is(machoCompactUnwind) }

// macOutName is the segment and the name that a section of an object file has
// in the program. The constants that hold addresses are of __DATA in an
// object file and of __DATA_CONST in a program.
func macOutName(s *macSection) (seg, name string) {
	if s.seg == "__DATA" {
		switch s.name {
		case "__const", "__mod_init_func", "__mod_term_func", "__cfstring", "__got":
			return "__DATA_CONST", s.name
		}
		if k := s.kind(); k == machoSecModInit || k == machoSecModTerm {
			return "__DATA_CONST", s.name
		}
	}
	if s.seg == "__TEXT" {
		switch s.name {
		case "__StaticInit", "__textcoal_nt":
			// Code that a compiler keeps apart in an object file, as the
			// functions that register destructors (macinit.go): one section
			// of code in the program, as with the linker of a Mac.
			return "__TEXT", "__text"
		}
	}
	return s.seg, s.name
}

// section is the section of the program with that name, which it makes if
// there is none.
func (im *macImage) section(seg, name string, flags uint32) *macOutSection {
	key := [2]string{seg, name}
	o := im.byName[key]
	if o == nil {
		o = &macOutSection{seg: seg, name: name, flags: flags, align: 1}
		im.byName[key] = o
		im.order = append(im.order, o)
	}
	return o
}

// collect finds what the program has: the sections of its object files, its
// tentative definitions, and the entries of the tables that its references
// need.
func (im *macImage) collect() error {
	for _, obj := range im.link.objects {
		for _, s := range obj.sections {
			if !macLinked(s) {
				continue
			}
			seg, name := macOutName(s)
			if len(seg) > 16 || len(name) > 16 {
				return fmt.Errorf("linker: %s: the name of section %s is longer than 16 bytes", obj.name(), s)
			}
			o := im.section(seg, name, s.flags)
			if o.zerofill() != s.zerofill() {
				return fmt.Errorf("linker: %s: section %s is of zeros in one file and has contents in another (%s)",
					obj.name(), s, o.parts[0].obj.name())
			}
			o.parts = append(o.parts, s)
			o.align = max(o.align, s.align)
			// A section of addresses is aligned as an address is,
			// whatever the object file says: clang gives the
			// descriptors of thread-local variables no alignment.
			o.align = max(o.align, macSectionAlign(o))
			s.out = o
		}
	}

	// Tentative definitions get their place, in the order in which the
	// link saw them.
	for _, name := range im.link.names {
		g := im.link.globals[name]
		if g.def == nil || g.def.kind != macCommon {
			continue
		}
		if im.commons == nil {
			im.commons = im.section("__DATA", "__common", machoSecZerofill)
		}
		align := max(g.def.align, 1)
		at := alignUp64(im.commons.size, align)
		im.common[g.def] = at
		im.commons.size = at + g.def.value
		im.commons.align = max(im.commons.align, align)
	}

	for _, obj := range im.link.objects {
		for _, s := range obj.sections {
			if s.out == nil {
				continue
			}
			for i := range s.relocs {
				if err := im.scan(s, &s.relocs[i]); err != nil {
					return err
				}
			}
		}
	}
	// The table for the unwinder, whose routines have entries in the GOT.
	if err := im.collectUnwind(); err != nil {
		return err
	}
	if n := len(im.stubs.refs); n > 0 {
		im.stubs.sec = im.section("__TEXT", "__stubs", machoSecSymbolStubs|machoSecCode)
		im.stubs.sec.align, im.stubs.sec.size, im.stubs.sec.reserved2 = 4, uint64(n)*macStubLen, macStubLen
	}
	if n := len(im.got.refs); n > 0 {
		im.got.sec = im.section("__DATA_CONST", "__got", machoSecNonLazyPointers)
		im.got.sec.align, im.got.sec.size = macPtrLen, uint64(n)*macPtrLen
	}
	if n := len(im.tlvPtrs.refs); n > 0 {
		im.tlvPtrs.sec = im.section("__DATA", "__thread_ptrs", machoSecTLVPointers)
		im.tlvPtrs.sec.align, im.tlvPtrs.sec.size = macPtrLen, uint64(n)*macPtrLen
	}
	im.collectDebug()
	for _, t := range []*macSlots{&im.stubs, &im.got, &im.tlvPtrs} {
		if t.sec != nil && len(t.sec.parts) > 0 {
			return fmt.Errorf("linker: %s: section %s is the linker's to make", t.sec.parts[0].obj.name(), t.sec)
		}
	}
	return nil
}

// target is what a reference to the symbol s of an object file is to.
func (im *macImage) target(s *macSymbol) (macRef, error) {
	if !s.global() {
		if s.kind == macUndefined {
			return macRef{}, fmt.Errorf("linker: %s: the symbol '%s' is local to the file and not defined in it", s.obj.name(), s.name)
		}
		return macRef{sym: s}, nil
	}
	g := im.link.globals[s.name]
	switch {
	case g == nil:
		return macRef{}, fmt.Errorf("linker: %s: the symbol '%s' was not resolved", s.obj.name(), s.name)
	case g.def != nil:
		return macRef{sym: g.def}, nil
	}
	return macRef{g: g}, nil
}

// scan finds what the reference r of section s needs of the tables.
func (im *macImage) scan(s *macSection, r *macReloc) error {
	fail := func(format string, args ...any) error { return s.errorf(r.offset, format, args...) }
	if r.sym == nil {
		// A reference into a section that the program does not have is
		// an error, which resolve has.
		_, _, _, err := im.resolve(s, r)
		return err
	}
	ref, err := im.target(r.sym)
	if err != nil {
		return err
	}
	if r.minus != nil {
		m, err := im.target(r.minus)
		if err != nil {
			return err
		}
		if ref.imported() || m.imported() {
			return fail("the distance between '%s' and '%s', of which one is in a library", ref.name(), m.name())
		}
		return nil
	}
	switch r.kind {
	case machoRelBranch26:
		if ref.imported() {
			im.stubs.add(ref)
			im.got.add(ref)
		}
	case machoRelGotPage21, machoRelGotPageOff12:
		if !im.direct(ref) {
			im.got.add(ref)
		}
	case machoRelPointerToGot:
		im.got.add(ref)
	case machoRelTLVPage21, machoRelTLVPageOff12:
		if ref.imported() {
			im.tlvPtrs.add(ref)
		}
	case machoRelPage21, machoRelPageOff12:
		if ref.imported() {
			return fail("%s to '%s', which is in a library (%s): its address is known when the program starts, "+
				"and the code has to read it from the table of addresses", machoRelName(r.kind), ref.name(), macWhere(ref.g))
		}
	}
	return nil
}

// direct reports whether code that reads the address of ref from the table of
// addresses can compute it instead: the symbol is a place of the program, so
// its distance from the code is known. The compiler could not know that, and
// wrote the load for any symbol that another file may define.
func (im *macImage) direct(ref macRef) bool {
	return !ref.imported() && (ref.sym == nil || ref.sym.kind != macAbsolute)
}

// macWhere names the library that a symbol is found in.
func macWhere(g *macGlobal) string {
	if g.lib != nil {
		return g.lib.installName
	}
	return "looked for when the program runs"
}

// macSectionAlign is the least alignment of each part of a section of the
// program: that of an address, for a section that is a list of them.
func macSectionAlign(o *macOutSection) uint64 {
	switch o.kind() {
	case machoSecTLVVariables, machoSecTLVPointers, machoSecModInit, machoSecModTerm, machoSecLiteralPtrs, machoSecNonLazyPointers:
		return macPtrLen
	}
	return 1
}

// macSectionRank orders the sections of a segment. What has no bytes in the
// file is last, since the file holds the start of a segment and no more; the
// first values of thread-local variables are together, those that are zeros
// after the others, as dyld copies them in one piece.
func macSectionRank(o *macOutSection) int {
	switch {
	case o.seg == "__TEXT" && o.name == "__text":
		return -3
	case o.seg == "__TEXT" && o.flags&machoSecCode == machoSecCode && o.kind() == machoSecRegular:
		return -2
	case o.kind() == machoSecSymbolStubs, o.kind() == machoSecNonLazyPointers:
		return -1
	case o.is(machoUnwindInfo):
		return 1 // after the constants, as the linker of a Mac has them
	case o.is(machoEHFrame):
		return 2
	case o.kind() == machoSecTLVVariables:
		return 1
	case o.kind() == machoSecTLVPointers:
		return 2
	case o.kind() == machoSecTLVRegular:
		return 3
	case o.kind() == machoSecTLVZerofill:
		return 4
	case o.zerofill():
		return 5
	}
	return 0
}

func macSegmentRank(name string) int {
	switch name {
	case "__TEXT":
		return 0
	case "__DATA_CONST":
		return 1
	case "__DATA":
		return 2
	case machoDwarfSegment:
		return 4
	}
	return 3
}

// layout gives every section its address and its place in the file.
func (im *macImage) layout() error {
	// The sizes, and where each part is in its section.
	var tlvAlign uint64 = 1
	for _, o := range im.order {
		if len(o.parts) > 0 {
			var size uint64
			for _, p := range o.parts {
				size = alignUp64(size, max(p.align, macSectionAlign(o)))
				p.outOff = size
				size += p.size
			}
			o.size = size
		}
		if k := o.kind(); k == machoSecTLVRegular || k == machoSecTLVZerofill {
			tlvAlign = max(tlvAlign, o.align)
		}
	}
	// The values and the zeros of thread-local variables are one block
	// for dyld, which gives it the alignment of its first section.
	for _, o := range im.order {
		if k := o.kind(); k == machoSecTLVRegular || k == machoSecTLVZerofill {
			o.align = tlvAlign
		}
	}

	// The segments, and in each its sections.
	text := &macOutSegment{name: "__TEXT", prot: machoProtRead | machoProtExec}
	segs := []*macOutSegment{text}
	for _, o := range im.order {
		i := slices.IndexFunc(segs, func(s *macOutSegment) bool { return s.name == o.seg })
		if i < 0 {
			seg := &macOutSegment{name: o.seg, prot: machoProtRead | machoProtWrite}
			if o.seg == "__DATA_CONST" {
				seg.flags = machoSegReadOnly
			}
			if o.seg == machoDwarfSegment {
				seg.prot = machoProtRead
			}
			segs, i = append(segs, seg), len(segs)
		}
		segs[i].all = append(segs[i].all, o)
	}
	slices.SortStableFunc(segs, func(a, b *macOutSegment) int { return cmp.Compare(macSegmentRank(a.name), macSegmentRank(b.name)) })
	for _, seg := range segs {
		slices.SortStableFunc(seg.all, func(a, b *macOutSection) int { return cmp.Compare(macSectionRank(a), macSectionRank(b)) })
		for _, o := range seg.all {
			if o.size > 0 {
				seg.sections = append(seg.sections, o)
			}
		}
		if seg == text || len(seg.sections) > 0 {
			im.segs = append(im.segs, seg)
			for _, o := range seg.sections {
				im.secs = append(im.secs, o)
				o.index = len(im.secs)
			}
		}
	}
	if len(im.secs) > 255 {
		return fmt.Errorf("linker: the program has %d sections, and a program for macOS can have 255", len(im.secs))
	}

	// The addresses. The header and the load commands are the start of
	// __TEXT, so their size comes first; it does not depend on any address.
	pad := max(im.opts.headerPad, machoHeaderPad)
	if im.opts.headerPadNames {
		pad = max(pad, im.roomForNames())
	}
	header := machoHeaderLen + uint64(len(im.commands())) + pad
	addr, fileoff := im.base, uint64(0)
	for _, seg := range segs {
		seg.addr, seg.fileoff = addr, fileoff
		at := addr
		if seg == text {
			at += header
		}
		inFile := at
		for _, o := range seg.all {
			at = alignUp64(at, o.align)
			o.addr = at
			if !o.zerofill() {
				o.offset = seg.fileoff + at - seg.addr
			}
			at += o.size
			if !o.zerofill() && o.size > 0 {
				inFile = at
			}
		}
		if seg != text && len(seg.sections) == 0 {
			continue // not written: what follows begins where it would
		}
		seg.filesize = alignUp64(inFile-seg.addr, machoPageSize)
		seg.vmsize = alignUp64(at-seg.addr, machoPageSize)
		addr, fileoff = addr+seg.vmsize, fileoff+seg.filesize
	}
	im.linkedit = macOutSegment{name: "__LINKEDIT", addr: addr, fileoff: fileoff, prot: machoProtRead}

	// The first values of thread-local variables: where they begin.
	for _, o := range im.secs {
		if k := o.kind(); k == machoSecTLVRegular || k == machoSecTLVZerofill {
			im.tlvStart = o.addr
			break
		}
	}

	if im.opts.kind != macProgramFile {
		return nil
	}
	g := im.link.globals[im.opts.entry]
	if g == nil || g.def == nil || g.def.kind != macDefined {
		return fmt.Errorf("linker: the program has no '%s', which is where it starts (-e names another symbol)", im.opts.entry)
	}
	entry, _, err := im.addrOf(macRef{sym: g.def})
	if err != nil {
		return err
	}
	if entry < text.addr || entry >= text.addr+text.vmsize {
		return fmt.Errorf("linker: '%s', where the program starts, is not code (it is in section %s)", im.opts.entry, g.def.sect)
	}
	im.entry = entry
	return nil
}

// addrOf is the address of what r refers to; abs is set for a number that is
// no place of the program.
func (im *macImage) addrOf(r macRef) (addr uint64, abs bool, err error) {
	if s := r.sym; s != nil {
		switch s.kind {
		case macDefined:
			if s.sect.out == nil {
				return 0, false, fmt.Errorf("linker: %s: '%s' is in section %s, which is not part of a program", s.obj.name(), s.name, s.sect)
			}
			return s.sect.out.addr + s.sect.outOff + s.value, false, nil
		case macCommon:
			return im.commons.addr + im.common[s], false, nil
		case macAbsolute:
			return s.value, true, nil
		}
		return 0, false, fmt.Errorf("linker: %s: '%s' is not defined", s.obj.name(), s.name)
	}
	if !r.g.linker {
		return 0, false, fmt.Errorf("linker: '%s' is in a library and has no address before the program runs", r.g.name)
	}
	return im.linkerSymbol(r.g.name)
}

// linkerSymbol is the address of a symbol that the linker defines: the start
// of the file, and the bounds of a section or of a segment, which are what
// __start_ and __stop_ are with GNU's linker.
func (im *macImage) linkerSymbol(name string) (uint64, bool, error) {
	if name == macKinds[im.opts.kind].header || name == "___dso_handle" {
		return im.base, false, nil
	}
	parts := strings.Split(name, "$")
	end := len(parts) > 1 && parts[1] == "end"
	switch {
	case parts[0] == "section" && len(parts) == 4:
		o := im.byName[[2]string{parts[2], parts[3]}]
		if o == nil {
			return 0, false, fmt.Errorf("linker: '%s': the program has no section %s,%s", name, parts[2], parts[3])
		}
		if end {
			return o.addr + o.size, false, nil
		}
		return o.addr, false, nil
	case parts[0] == "segment" && len(parts) == 3:
		for _, seg := range im.segs {
			if seg.name != parts[2] {
				continue
			}
			if end {
				return seg.addr + seg.vmsize, false, nil
			}
			return seg.addr, false, nil
		}
		return 0, false, fmt.Errorf("linker: '%s': the program has no segment %s", name, parts[2])
	}
	return 0, false, fmt.Errorf("linker: '%s' is not a symbol that the linker defines", name)
}

// fill makes the contents of the sections: those of the object files with
// their references set, and the tables.
func (im *macImage) fill() error {
	for _, o := range im.secs {
		if o.zerofill() {
			continue
		}
		o.data = make([]byte, o.size)
		for _, p := range o.parts {
			copy(o.data[p.outOff:], p.data)
			if p.debug() {
				im.relocateDebug(p, o.data[p.outOff:p.outOff+p.size])
				continue
			}
			if err := im.relocate(p, o.data[p.outOff:p.outOff+p.size]); err != nil {
				return err
			}
		}
	}
	// A stub: the address of its entry of the GOT, the address that is
	// there, and the jump.
	for i, ref := range im.stubs.refs {
		at := im.stubs.sec.addr + uint64(i)*macStubLen
		slot := im.got.addr(ref, macPtrLen)
		code := im.stubs.sec.data[i*macStubLen:]
		binary.LittleEndian.PutUint32(code, 0x90000010)     // adrp x16, slot
		binary.LittleEndian.PutUint32(code[4:], 0xf9400210) // ldr x16, [x16, slot]
		binary.LittleEndian.PutUint32(code[8:], 0xd61f0200) // br x16
		if err := patchPage21(code, at, slot); err != nil {
			return fmt.Errorf("linker: the stub of '%s': %w", ref.name(), err)
		}
		if err := patchPageOff12(code[4:], slot); err != nil {
			return fmt.Errorf("linker: the stub of '%s': %w", ref.name(), err)
		}
	}
	for _, t := range []*macSlots{&im.got, &im.tlvPtrs} {
		for i, ref := range t.refs {
			at := t.sec.addr + uint64(i)*macPtrLen
			if ref.imported() {
				im.fixups = append(im.fixups, macFixup{addr: at, g: ref.g})
				continue
			}
			addr, abs, err := im.addrOf(ref)
			if err != nil {
				return err
			}
			if abs {
				binary.LittleEndian.PutUint64(t.sec.data[i*macPtrLen:], addr)
				continue
			}
			im.fixups = append(im.fixups, macFixup{addr: at, target: addr})
		}
	}
	if err := im.joinDebug(); err != nil {
		return err
	}
	return im.fillUnwind()
}

// sectionAt is the written section that has the address addr.
func (im *macImage) sectionAt(addr uint64) *macOutSection {
	i := sort.Search(len(im.secs), func(i int) bool { return im.secs[i].addr+im.secs[i].size > addr })
	if i < len(im.secs) && im.secs[i].addr <= addr {
		return im.secs[i]
	}
	return nil
}

// segmentOf is the segment that the section o is in.
func (im *macImage) segmentOf(o *macOutSection) *macOutSegment {
	for _, seg := range im.segs {
		if seg.name == o.seg {
			return seg
		}
	}
	return nil
}

// macBytes is a part of the file while it is being written, in the byte order
// of the machine that it is for.
type macBytes []byte

func (b *macBytes) u32(vs ...uint32) {
	for _, v := range vs {
		*b = binary.LittleEndian.AppendUint32(*b, v)
	}
}

func (b *macBytes) u64(vs ...uint64) {
	for _, v := range vs {
		*b = binary.LittleEndian.AppendUint64(*b, v)
	}
}

func (b *macBytes) name16(s string) {
	var n [16]byte
	copy(n[:], s)
	*b = append(*b, n[:]...)
}

// pad adds zeros until the length is a multiple of align.
func (b *macBytes) pad(align int) {
	for len(*b)%align != 0 {
		*b = append(*b, 0)
	}
}

func (b *macBytes) uleb(v uint64) {
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			c |= 0x80
		}
		*b = append(*b, c)
		if v == 0 {
			return
		}
	}
}

// command adds a load command whose fields after the two that every one has
// are body, and after them a string where the command has one.
func (b *macBytes) command(cmd uint32, body []uint32, text string) {
	size := 8 + 4*len(body)
	if text != "" {
		size = (size + len(text) + 1 + 7) &^ 7
	}
	start := len(*b)
	b.u32(cmd, uint32(size))
	b.u32(body...)
	*b = append(*b, text...)
	*b = append(*b, make([]byte, start+size-len(*b))...)
}

// macEdit is where the parts of __LINKEDIT are in the file, for the load
// commands that name them.
type macEdit struct {
	// Where each is, and how many bytes it has.
	fixups, exports, starts, dataInCode, names, signature [2]uint32
	// Where each is, and how many entries it has.
	symbols, indirect [2]uint32
	// How many symbols each group of the symbol table has.
	locals, defined, undefined uint32
	uuid                       [16]byte
}

// commands are the load commands of the program. Called before the layout,
// they have the right size and no addresses in them.
func (im *macImage) commands() []byte {
	var b macBytes
	segment := func(seg *macOutSegment, maxprot uint32) {
		b.u32(machoLCSegment64, uint32(machoSegmentLen+machoSectionLen*len(seg.sections)))
		b.name16(seg.name)
		b.u64(seg.addr, seg.vmsize, seg.fileoff, seg.filesize)
		b.u32(maxprot, seg.prot, uint32(len(seg.sections)), seg.flags)
		for _, o := range seg.sections {
			b.name16(o.name)
			b.name16(o.seg)
			b.u64(o.addr, o.size)
			b.u32(uint32(o.offset), uint32(bits.TrailingZeros64(o.align)), 0, 0, o.flags, o.reserved1, o.reserved2, 0)
		}
	}
	if im.opts.kind == macProgramFile {
		segment(&macOutSegment{name: "__PAGEZERO", vmsize: machoImageBase}, 0)
	}
	for _, seg := range im.segs {
		segment(seg, seg.prot)
	}
	segment(&im.linkedit, machoProtRead)

	e := &im.edit
	if im.opts.kind == macDylibFile {
		// 1 where a time would be: the linker of a Mac writes that.
		b.command(machoLCIDDylib, []uint32{24, 1, im.opts.currentVersion, im.opts.compatVersion}, im.opts.installName)
	}
	b.command(machoLCDyldChainedFixups, []uint32{e.fixups[0], e.fixups[1]}, "")
	b.command(machoLCDyldExportsTrie, []uint32{e.exports[0], e.exports[1]}, "")
	b.command(machoLCSymtab, []uint32{e.symbols[0], e.symbols[1], e.names[0], e.names[1]}, "")
	dysymtab := make([]uint32, 18)
	copy(dysymtab, []uint32{0, e.locals, e.locals, e.defined, e.locals + e.defined, e.undefined})
	dysymtab[12], dysymtab[13] = e.indirect[0], e.indirect[1]
	b.command(machoLCDysymtab, dysymtab, "")
	if im.opts.kind == macProgramFile {
		b.command(machoLCLoadDylinker, []uint32{12}, macDyldPath)
	}
	b.u32(machoLCUUID, 24)
	b = append(b, e.uuid[:]...)
	sdk := im.opts.sdk
	if sdk == (osVersion{}) {
		sdk = im.opts.minOS
	}
	b.command(machoLCBuildVersion, []uint32{machoPlatformMacOS, machoVersion(im.opts.minOS), machoVersion(sdk), 0}, "")
	b.command(machoLCSourceVersion, []uint32{0, 0}, "")
	if im.opts.kind == macProgramFile {
		entry := im.entry - im.base // __TEXT begins the file, so it is where main is in the file too
		if im.entry == 0 {
			entry = 0
		}
		b.command(machoLCMain, []uint32{uint32(entry), uint32(entry >> 32), uint32(im.opts.stackSize), uint32(im.opts.stackSize >> 32)}, "")
	}
	for _, lib := range im.link.libraries {
		cmd := uint32(machoLCLoadDylib)
		if im.weakLibrary(lib) {
			cmd = machoLCLoadWeakDylib
		}
		// 2 where a time would be: the linker of a Mac writes that.
		b.command(cmd, []uint32{24, 2, lib.currentVersion, lib.compatVersion}, lib.installName)
	}
	for _, path := range im.opts.rpaths {
		b.command(machoLCRpath, []uint32{12}, path)
	}
	b.command(machoLCFunctionStarts, []uint32{e.starts[0], e.starts[1]}, "")
	b.command(machoLCDataInCode, []uint32{e.dataInCode[0], e.dataInCode[1]}, "")
	if !im.opts.noSignature {
		b.command(machoLCCodeSignature, []uint32{e.signature[0], e.signature[1]}, "")
	}
	return b
}

// macMaxPath is the longest that a path is on macOS (MAXPATHLEN).
const macMaxPath = 1024

// roomForNames is the room after the load commands that lets a tool make
// every name of a library in them as long as a path can be
// (-headerpad_max_install_names, for install_name_tool).
func (im *macImage) roomForNames() uint64 {
	var room uint64
	grow := func(name string) { room += uint64(max(macMaxPath-len(name), 0)) }
	for _, path := range im.opts.rpaths {
		grow(path)
	}
	if im.opts.kind == macDylibFile {
		grow(im.opts.installName)
	}
	for _, lib := range im.link.libraries {
		grow(lib.installName)
	}
	return alignUp64(room, 8)
}

// ordinal is the number that stands for where the symbol g is found when the
// program runs: that of its library, from 1, or one of the two numbers that
// are no library's.
func (im *macImage) ordinal(g *macGlobal) int {
	switch {
	case g.lib == nil:
		return machoDynamicLookupOrdinal
	case g.lib.loader:
		return machoLoaderOrdinal
	}
	return im.ordinals[g.lib.installName]
}

// weakLibrary reports whether the program is to start without lib: the
// command linked it weakly, or everything that the program has of it may be
// missing.
func (im *macImage) weakLibrary(lib *macLibrary) bool {
	for l, weak := range im.link.weakLibs {
		if weak && l.installName == lib.installName {
			return true
		}
	}
	used, all := false, true
	for _, name := range im.link.names {
		if g := im.link.globals[name]; g.lib != nil && g.lib.installName == lib.installName {
			used, all = true, all && g.weakImport
		}
	}
	return used && all
}

// file puts the program together.
func (im *macImage) file() ([]byte, error) {
	// __LINKEDIT, in the order in which the tools of a Mac expect its
	// parts, each at a multiple of 8.
	le := &im.linkedit
	var edit macBytes
	part := func(data []byte) [2]uint32 {
		edit.pad(8)
		at := uint32(le.fileoff) + uint32(len(edit))
		edit = append(edit, data...)
		return [2]uint32{at, uint32(len(data))}
	}
	e := &im.edit
	fixups, err := im.chainedFixups()
	if err != nil {
		return nil, err
	}
	e.fixups = part(fixups)
	syms, err := im.symbols()
	if err != nil {
		return nil, err
	}
	e.exports = part(syms.exports)
	e.starts = part(syms.starts)
	e.dataInCode = part(nil) // none: the compiler puts no data among the code
	e.symbols = part(syms.table)
	e.symbols[1] = uint32(len(syms.table) / machoNlistLen)
	e.locals, e.defined, e.undefined = syms.locals, syms.defined, syms.undefined
	e.indirect = part(syms.indirect)
	e.indirect[1] = uint32(len(syms.indirect) / 4)
	e.names = part(syms.names)
	edit.pad(8)

	// The signature is the end of the file, at a multiple of 16. Its size
	// follows from where it is, and it is of what is before it, so it is
	// made last.
	ident := filepath.Base(im.opts.output)
	if !im.opts.noSignature {
		edit.pad(16)
		at := le.fileoff + uint64(len(edit))
		e.signature = [2]uint32{uint32(at), uint32(macSignatureLen(at, ident))}
		edit = append(edit, make([]byte, e.signature[1])...)
	}
	le.filesize = uint64(len(edit))
	le.vmsize = alignUp64(le.filesize, machoPageSize)
	total := le.fileoff + le.filesize
	if total > 1<<32-1 {
		return nil, fmt.Errorf("linker: the program is of %d bytes, and a place in a Mach-O file is a number of 32 bits", total)
	}

	out := make([]byte, total)
	write := func() {
		cmds := im.commands()
		var h macBytes
		kind := macKinds[im.opts.kind]
		flags := machoFlagNoUndefs | machoFlagDyldLink | machoFlagTwoLevel | kind.flags
		if slices.ContainsFunc(im.secs, func(o *macOutSection) bool { return o.kind() == machoSecTLVVariables }) {
			flags |= machoFlagHasTLV
		}
		h.u32(machoMagic64, machoCPUArm64, 0, kind.typ, macCommandCount(cmds), uint32(len(cmds)), flags, 0)
		copy(out, h)
		copy(out[machoHeaderLen:], cmds)
	}
	write()
	for _, o := range im.secs {
		if !o.zerofill() {
			copy(out[o.offset:], o.data)
		}
	}
	copy(out[le.fileoff:], edit)

	// LC_UUID names the program for a debugger and for crash reports. It
	// is a digest of the program, so that the same link gives the same
	// file, and it is taken before the signature, which covers it.
	signed := total
	if !im.opts.noSignature {
		signed = uint64(e.signature[0])
	}
	sum := sha256.Sum256(out[:signed])
	copy(e.uuid[:], sum[:])
	e.uuid[6] = e.uuid[6]&0x0f | 0x80 // version 8: made in a way of one's own
	e.uuid[8] = e.uuid[8]&0x3f | 0x80 // of RFC 9562
	write()
	if !im.opts.noSignature {
		text := im.segs[0]
		copy(out[signed:], macSign(out[:signed], ident, text.fileoff, text.filesize, im.opts.kind == macProgramFile))
	}
	return out, nil
}

// macCommandCount counts the load commands in cmds.
func macCommandCount(cmds []byte) uint32 {
	var n uint32
	for at := 0; at+8 <= len(cmds); n++ {
		at += int(binary.LittleEndian.Uint32(cmds[at+4:]))
	}
	return n
}
