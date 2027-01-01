package main

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// dynout.go: the layout and the file of a dynamic link (dynlink.go).
//
// The file has three segments that are loaded: the headers, the PLT and the
// code; what is only read, which begins with the tables of the loader; and the
// data. The data begins with what the loader writes and then makes read-only
// (RELRO), and that part ends at a page boundary, whatever the size of a page
// is, up to 64 KiB. Each segment begins on a page of its own, at the place in
// the page that its first byte has in the file.

// outSection is a section of the output.
type outSection struct {
	name    string
	typ     elf.SectionType
	flags   elf.SectionFlag
	align   uint64
	size    uint64
	entsize uint64
	link    string // the section that sh_link names
	info    uint32
	addr    uint64
	off     uint64
	data    []byte
	chunks  []*dataChunk
	class   sectionClass
	index   uint16
}

// sectionClass is the part of the output that a section belongs to, in the
// order of the addresses.
type sectionClass int

const (
	classRead   sectionClass = iota // only read
	classThread                     // the template of the thread-local storage
	classRelro                      // written by the loader and then only read
	classData
	classZero
)

const (
	pltHeader    = 32
	pltEntrySize = 16
	gotPltHeader = 24
	dynPageSize  = 0x10000
)

// layoutState is what the layout adds to a link.
type layoutState struct {
	phdrs      []elf.Prog64
	headerSize uint64
	pageSize   uint64
	base       uint64
	codeOff    uint64
	symbols    []*dynSym // the dynamic symbol table, without its null entry
	hashed     int       // index of the first one that a hash table finds
	buckets    int
	strs       []byte
	strOff     map[string]uint32
	needs      []*libNeed
	verdefs    []string // of the library: its own name and then its versions
	parents    map[string][]string
	ehFDEs     int // entries of .eh_frame_hdr, or -1 for no such section
	relroEnd   uint64
}

// libNeed is a library with the versions of its symbols that the output uses.
type libNeed struct {
	lib      *sharedLib
	versions []string
	index    []uint16
}

func (l *dynLinker) str(s string) uint32 {
	if off, ok := l.strOff[s]; ok {
		return off
	}
	off := uint32(len(l.strs))
	l.strs = append(append(l.strs, s...), 0)
	l.strOff[s] = off
	return off
}

// section returns an output section, which it makes if there is none.
func (l *dynLinker) section(name string, class sectionClass, typ elf.SectionType, flags elf.SectionFlag, align uint64) *outSection {
	o := l.byName[name]
	if o == nil {
		o = &outSection{name: name, class: class, typ: typ, flags: elf.SHF_ALLOC | flags, align: 1}
		l.byName[name] = o
		l.secs = append(l.secs, o)
	}
	o.align = max(o.align, align)
	return o
}

// chunkSection says where a section of an object goes.
func chunkSection(ch *dataChunk) (name string, class sectionClass) {
	under := func(prefix string) bool {
		return ch.section == prefix || strings.HasPrefix(ch.section, prefix+".")
	}
	name, _ = chunkOutput(ch.section)
	switch {
	case ch.tls && ch.zero:
		return ".tbss", classThread
	case ch.tls:
		return ".tdata", classThread
	case ch.zero:
		return ".bss", classZero
	case isPointerArray(name):
		return name, classRelro
	case under(relroSection) || ch.relro && under(stdRodata):
		return relroSection, classRelro
	case ch.relro && ch.readOnly:
		return name, classRelro
	case under(stdRodata):
		return stdRodata, classRead
	case ch.readOnly:
		return name, classRead
	case under(".data"):
		return ".data", classData
	}
	return name, classData
}

// placeChunks makes the output sections of the objects' data.
func (l *dynLinker) placeChunks() {
	const write = elf.SHF_WRITE
	var all []*dataChunk
	for _, obj := range l.objs {
		all = append(all, obj.chunks...)
	}
	for _, s := range l.order {
		// Tentative definitions, and copies of objects of a library, each of
		// which has all the names of the object.
		if (s.common || s.obj == nil && s.chunk != nil && s.chunk != l.lseFlag) && s.chunk.out == nil {
			all = append(all, s.chunk)
			s.chunk.out = &outSection{} // set below
		}
	}
	if l.lseFlag != nil {
		all = append(all, l.lseFlag)
	}
	// The sections of one name are one section: writable if any of them is.
	classes := map[string]sectionClass{}
	for _, ch := range all {
		name, class := chunkSection(ch)
		if c, ok := classes[name]; !ok || class > c {
			classes[name] = class
		}
	}
	for _, ch := range all {
		name, _ := chunkSection(ch)
		class := classes[name]
		typ, flags := elf.SHT_PROGBITS, elf.SectionFlag(0)
		switch {
		case class == classThread:
			flags = write | elf.SHF_TLS
		case class != classRead:
			flags = write
		}
		if ch.zero {
			typ = elf.SHT_NOBITS
		}
		for _, a := range pointerArraySections {
			if a.name == name {
				typ = a.typ
			}
		}
		o := l.section(name, class, typ, flags, ch.align)
		if typ == elf.SHT_INIT_ARRAY || typ == elf.SHT_FINI_ARRAY || typ == elf.SHT_PREINIT_ARRAY {
			o.entsize = 8
		}
		ch.out = o
		o.chunks = append(o.chunks, ch)
	}
	for _, o := range l.secs {
		slices.SortStableFunc(o.chunks, func(a, b *dataChunk) int {
			_, pa := chunkOutput(a.section)
			_, pb := chunkOutput(b.section)
			return cmp.Compare(pa, pb)
		})
		for _, ch := range o.chunks {
			ch.off = alignUp64(o.size, ch.align)
			o.size = ch.off + ch.size
		}
		if o.typ != elf.SHT_NOBITS {
			o.data = make([]byte, o.size)
			for _, ch := range o.chunks {
				copy(o.data[ch.off:], ch.data)
			}
		}
	}
}

// layout gives everything an address.
func (l *dynLinker) layout() error {
	d := l.d
	l.pageSize = max(dynPageSize, d.pageSize)
	l.strs, l.strOff = []byte{0}, map[string]uint32{"": 0}
	if d.kind == kindExec {
		l.base = linkerLoadBase
	}
	l.placeChunks()

	const write = elf.SHF_WRITE
	l.dynamicSec = l.section(".dynamic", classRelro, elf.SHT_DYNAMIC, write, 8)
	l.dynamicSec.link, l.dynamicSec.entsize = ".dynstr", 16
	l.slot(0)
	l.gotSec = l.section(".got", classRelro, elf.SHT_PROGBITS, write, 8)
	l.gotSec.size, l.gotSec.entsize = l.gotSize, 8
	if len(l.pltSyms) > 0 {
		class := classData
		if d.now {
			class = classRelro
		}
		l.gotPlt = l.section(".got.plt", class, elf.SHT_PROGBITS, write, 8)
		l.gotPlt.size, l.gotPlt.entsize = gotPltHeader+8*uint64(len(l.pltSyms)), 8
	}
	if err := l.dynamicTables(); err != nil {
		return err
	}
	l.countFDEs()

	// The code.
	thread := l.byName[".tdata"] != nil || l.byName[".tbss"] != nil
	phnum := 7 // PHDR, 3 LOAD, DYNAMIC, STACK, RELRO
	if d.noRelro {
		phnum--
	}
	if d.kind == kindShared {
		phnum--
	}
	for _, there := range []bool{d.interpreted(), thread, l.ehFDEs >= 0} {
		if there {
			phnum++
		}
	}
	l.headerSize = 64 + 56*uint64(phnum)
	l.codeOff = alignUp64(l.headerSize, 16)
	l.codeBase = l.base + l.codeOff
	l.layoutCode()

	// The sections in their order. .got.plt comes first behind the RELRO part,
	// as close to it as can be.
	front := map[string]int{
		".interp": 1, ".hash": 2, ".gnu.hash": 3, ".dynsym": 4, ".dynstr": 5, ".gnu.version": 6, ".gnu.version_d": 7,
		".gnu.version_r": 8, ".rela.dyn": 9, ".rela.plt": 10, stdRodata: 11,
		".tdata": 1, ".tbss": 2, ".preinit_array": 3, ".init_array": 4, ".fini_array": 5,
	}
	back := map[string]int{".eh_frame_hdr": 1, ".eh_frame": 2, ".gcc_except_table": 3, ".dynamic": 1, ".got": 2, ".got.plt": 3}
	place := func(o *outSection) int {
		if n := front[o.name]; n > 0 {
			return n - 100
		}
		if o.name == ".got.plt" && !d.now {
			return -100
		}
		return back[o.name]
	}
	slices.SortStableFunc(l.secs, func(a, b *outSection) int {
		classA, classB := a.class, b.class
		return cmp.Or(cmp.Compare(classA, classB), cmp.Compare(place(a), place(b)))
	})

	alignOf := func(lo, hi sectionClass) uint64 {
		align := uint64(16)
		for _, o := range l.secs {
			if o.class >= lo && o.class <= hi {
				align = max(align, o.align)
			}
		}
		return align
	}
	l.pageSize = max(l.pageSize, alignOf(classRead, classZero))
	off := l.codeOff + uint64(len(l.cb.instrs))*4
	put := func(addr uint64, lo, hi sectionClass) uint64 {
		for _, o := range l.secs {
			if o.class < lo || o.class > hi {
				continue
			}
			addr = alignUp64(addr, o.align)
			o.addr = addr
			if o.name != ".tbss" { // it is storage of no address
				addr += o.size
			}
		}
		return addr
	}
	// What is only read, on the next page, at the place in the page that it has
	// in the file.
	off = alignUp64(off, alignOf(classRead, classRead))
	addr := alignUp64(l.base+off, l.pageSize) + off%l.pageSize
	delta := addr - off
	end := put(addr, classRead, classRead)
	for _, o := range l.secs {
		if o.class == classRead {
			o.off = o.addr - delta
		}
	}
	off = end - delta

	// The data, so that the RELRO part ends with a page.
	relro := alignUp64(put(0, classThread, classRelro), 16)
	align := alignOf(classThread, classRelro)
	if d.noRelro {
		off = alignUp64(off, alignOf(classThread, classZero))
		addr = alignUp64(end, l.pageSize) + off%l.pageSize
	} else {
		addr = alignUp64(end+relro+align, l.pageSize)
		if addr-alignUp64(relro, align) < alignUp64(end, l.pageSize) {
			addr += l.pageSize
		}
		addr -= alignUp64(relro, align)
	}
	start := addr
	end = put(addr, classThread, classRelro)
	if l.relroEnd = alignUp64(end, l.pageSize); d.noRelro {
		l.relroEnd = 0
	} else {
		end = l.relroEnd
	}
	end = put(end, classData, classZero)
	if end >= 1<<47 {
		return fmt.Errorf("linker: the program needs %d bytes of memory", end)
	}
	off = alignUp64(off, 8)
	off += (start - off) % l.pageSize
	delta = start - off
	for _, o := range l.secs {
		if o.class > classRead {
			o.off = o.addr - delta
		}
	}
	if o := l.byName[".tdata"]; o != nil {
		l.tlsStart, l.tlsFile, l.tlsMem, l.tlsAlign = o.addr, o.size, o.size, o.align
	}
	if o := l.byName[".tbss"]; o != nil {
		if l.tlsMem == 0 {
			l.tlsStart = o.addr
		}
		l.tlsMem, l.tlsAlign = o.addr+o.size-l.tlsStart, max(l.tlsAlign, o.align)
	}

	// The numbers of the sections, for the symbols: .plt and .text come first.
	n := uint16(1)
	if len(l.pltSyms) > 0 {
		n++
	}
	n++
	for _, o := range l.secs {
		o.index = n
		n++
	}
	return nil
}

func (d *dynOptions) interpreted() bool { return d.kind == kindPIE || d.kind == kindExec }

// PLT is the code of the PLT of the ABI: its header, for a loader that binds a
// function when it is called first, and an entry. The words that need an
// address are completed by finishPLT.
var (
	pltHeaderCode = [pltHeader / 4]uint32{
		0xa9bf7bf0, // stp x16, x30, [sp, #-16]!
		0x90000010, // adrp x16, .got.plt+16
		0xf9400211, // ldr x17, [x16, #:lo12:.got.plt+16]
		0x91000210, // add x16, x16, #:lo12:.got.plt+16
		0xd61f0220, // br x17
		0xd503201f, 0xd503201f, 0xd503201f,
	}
	pltEntryCode = [pltEntrySize / 4]uint32{
		0x90000010, // adrp x16, slot
		0xf9400211, // ldr x17, [x16, #:lo12:slot]
		0x91000210, // add x16, x16, #:lo12:slot
		0xd61f0220, // br x17
	}
)

// pltSize is the length of the PLT.
func (l *dynLinker) pltSize() uint64 {
	if len(l.pltSyms) == 0 {
		return 0
	}
	return pltHeader + pltEntrySize*uint64(len(l.pltSyms))
}

// layoutCode puts the code together: the PLT, the linker's routines and the
// code of the objects, and room for the veneers of erratum.go.
func (l *dynLinker) layoutCode() {
	cb := newCodeBuilder(nil)
	l.cb = cb
	if len(l.pltSyms) > 0 {
		cb.instrs = append(cb.instrs, pltHeaderCode[:]...)
		for range l.pltSyms {
			cb.instrs = append(cb.instrs, pltEntryCode[:]...)
		}
	}
	for _, p := range l.prims {
		cb.defineLabel(p.name)
		for _, alias := range p.aliases {
			cb.defineLabel(alias)
		}
		p.emit(cb)
	}
	l.own = cb.routines()
	for _, obj := range l.objs {
		for (l.codeBase+uint64(len(cb.instrs))*4)%max(obj.textAlign, 4) != 0 {
			cb.instrs = append(cb.instrs, encNOP())
		}
		obj.textBaseWord = len(cb.instrs)
		text := padText(obj.textData, 4)
		for i := 0; i < len(text); i += 4 {
			cb.instrs = append(cb.instrs, binary.LittleEndian.Uint32(text[i:]))
		}
	}
	l.veneers = len(cb.instrs)
	if l.a53 != a53Off {
		sites := erratumSites(cb.instrs, l.codeBase, l.objs)
		cb.instrs = append(cb.instrs, make([]uint32, veneerWords*len(sites))...)
	}
}

// ── the tables of the loader ──────────────────────────────────────────────

func sysvHash(name string) uint32 {
	h := uint32(0)
	for i := range len(name) {
		h = h<<4 + uint32(name[i])
		h ^= h >> 24 & 0xf0
	}
	return h & 0x0fffffff
}

func gnuHash(name string) uint32 {
	h := uint32(5381)
	for i := range len(name) {
		h = h*33 + uint32(name[i])
	}
	return h
}

// dynamicTables decides what the dynamic symbol table holds and makes the
// tables that go with it, those whose contents need an address with their size
// alone.
func (l *dynLinker) dynamicTables() error {
	d := l.d
	read := func(name string, typ elf.SectionType, align, size uint64) *outSection {
		o := l.section(name, classRead, typ, 0, align)
		o.size = size
		return o
	}
	if d.interpreted() {
		read(".interp", elf.SHT_PROGBITS, 1, uint64(len(d.interp))+1).data = append([]byte(d.interp), 0)
	}

	// The symbols that another file defines come first, then those that are to
	// be found here, in the order of the buckets of .gnu.hash.
	var found []*dynSym
	for _, s := range l.order {
		switch {
		case !s.dynamic:
		case s.here():
			found = append(found, s)
		default:
			l.symbols = append(l.symbols, s)
		}
	}
	l.hashed = len(l.symbols) + 1
	l.buckets = 1
	for _, n := range []int{3, 17, 37, 67, 97, 131, 197, 263, 521, 1031, 2053, 4099, 8209, 16411, 32771} {
		if len(found) > n {
			l.buckets = n
		}
	}
	slices.SortStableFunc(found, func(a, b *dynSym) int {
		return cmp.Compare(gnuHash(a.name)%uint32(l.buckets), gnuHash(b.name)%uint32(l.buckets))
	})
	l.symbols = append(l.symbols, found...)
	for i, s := range l.symbols {
		s.dynIndex = uint32(i + 1)
		l.str(s.name)
	}
	n := uint64(len(l.symbols)) + 1
	sym := read(".dynsym", elf.SHT_DYNSYM, 8, 24*n)
	sym.link, sym.info, sym.entsize = ".dynstr", 1, 24

	if !d.noHash {
		var b []uint32
		buckets := l.buckets
		b = append(b, uint32(buckets), uint32(n))
		table := make([]uint32, buckets+int(n))
		for i := len(l.symbols); i > 0; i-- {
			h := sysvHash(l.symbols[i-1].name) % uint32(buckets)
			table[buckets+i], table[h] = table[h], uint32(i)
		}
		o := read(".hash", elf.SHT_HASH, 8, 4*uint64(len(b)+len(table)))
		o.link, o.entsize, o.data = ".dynsym", 4, wordBytes(append(b, table...))
	}
	if !d.noGNU {
		o := read(".gnu.hash", elf.SHT_GNU_HASH, 8, 0)
		o.link, o.data = ".dynsym", l.gnuHashTable(found)
		o.size = uint64(len(o.data))
	}
	if err := l.versionTables(read); err != nil {
		return err
	}
	if len(l.pltSyms) > 0 {
		o := read(".rela.plt", elf.SHT_RELA, 8, 24*uint64(len(l.pltSyms)))
		o.link, o.entsize = ".dynsym", 24
	}
	if len(l.rels) > 0 {
		o := read(".rela.dyn", elf.SHT_RELA, 8, 24*uint64(len(l.rels)))
		o.link, o.entsize = ".dynsym", 24
	}
	entries := l.dynamicEntries()
	l.dynamicSec.size = 16 * uint64(len(entries))
	strs := read(".dynstr", elf.SHT_STRTAB, 1, uint64(len(l.strs)))
	strs.data = l.strs
	return nil
}

func wordBytes(words []uint32) []byte {
	b := make([]byte, 0, 4*len(words))
	for _, w := range words {
		b = binary.LittleEndian.AppendUint32(b, w)
	}
	return b
}

// gnuHashTable makes .gnu.hash: a Bloom filter of two bits a symbol, for each
// bucket its first symbol, and for each symbol its hash with the lowest bit
// set at the end of a bucket.
func (l *dynLinker) gnuHashTable(found []*dynSym) []byte {
	const wordBits = 64
	// Some 12 bits a symbol.
	logWords := 0
	if n := len(found) * 12 / wordBits; n > 1 {
		logWords = bits.Len(uint(n - 1))
	}
	shift := uint32(6 + logWords)
	bloom := make([]uint64, 1<<logWords)
	buckets := make([]uint32, l.buckets)
	chain := make([]uint32, len(found))
	for i, s := range found {
		h := gnuHash(s.name)
		bloom[h/wordBits%uint32(len(bloom))] |= 1<<(h%wordBits) | 1<<(h>>shift%wordBits)
		b := h % uint32(l.buckets)
		if buckets[b] == 0 {
			buckets[b] = uint32(l.hashed + i)
		}
		chain[i] = h &^ 1
		if i+1 == len(found) || gnuHash(found[i+1].name)%uint32(l.buckets) != b {
			chain[i] |= 1
		}
	}
	out := wordBytes([]uint32{uint32(l.buckets), uint32(l.hashed), uint32(len(bloom)), shift})
	for _, w := range bloom {
		out = binary.LittleEndian.AppendUint64(out, w)
	}
	return append(append(out, wordBytes(buckets)...), wordBytes(chain)...)
}

// versionTables makes .gnu.version, .gnu.version_d and .gnu.version_r, if
// there are versions.
func (l *dynLinker) versionTables(read func(string, elf.SectionType, uint64, uint64) *outSection) error {
	d := l.d
	if d.versions != nil && d.kind == kindShared {
		l.parents = map[string][]string{}
		for _, n := range d.versions.nodes {
			if n.name != "" {
				if len(l.verdefs) == 0 {
					l.verdefs = []string{cmp.Or(d.soname, filepath.Base(l.out))}
				}
				l.verdefs = append(l.verdefs, n.name)
				l.parents[n.name] = n.parents
			}
		}
	}
	for _, s := range l.symbols {
		s.verIndex = versymGlobal
		if s.here() && s.lib == nil {
			if s.version == "" {
				continue
			}
			i := slices.Index(l.verdefs, s.version)
			if i < 1 {
				if d.kind == kindShared {
					return fmt.Errorf("linker: version %s of '%s' is not in a version script", s.version, s.name)
				}
				continue
			}
			s.verIndex = uint16(i + 1)
			if s.hidden {
				s.verIndex |= versymHidden
			}
			continue
		}
		if s.lib == nil || s.lib.version == "" {
			continue
		}
		i := slices.IndexFunc(l.needs, func(n *libNeed) bool { return n.lib == s.lib.lib })
		if i < 0 {
			i = len(l.needs)
			l.needs = append(l.needs, &libNeed{lib: s.lib.lib})
		}
		if n := l.needs[i]; !slices.Contains(n.versions, s.lib.version) {
			n.versions = append(n.versions, s.lib.version)
		}
	}
	next := uint16(max(len(l.verdefs), 1) + 1)
	for _, n := range l.needs {
		for range n.versions {
			n.index = append(n.index, next)
			next++
		}
	}
	if len(l.verdefs) == 0 && len(l.needs) == 0 {
		return nil
	}
	versym := []uint16{versymLocal}
	for _, s := range l.symbols {
		if s.lib != nil && s.lib.version != "" {
			for _, n := range l.needs {
				if n.lib == s.lib.lib {
					s.verIndex = n.index[slices.Index(n.versions, s.lib.version)]
				}
			}
		}
		versym = append(versym, s.verIndex)
	}
	o := read(".gnu.version", elf.SHT_GNU_VERSYM, 2, 2*uint64(len(versym)))
	o.link, o.entsize = ".dynsym", 2
	for _, v := range versym {
		o.data = binary.LittleEndian.AppendUint16(o.data, v)
	}
	le := binary.LittleEndian
	if len(l.verdefs) > 0 {
		var b []byte
		for i, name := range l.verdefs {
			names := append([]string{name}, l.parents[name]...)
			flags := uint16(0)
			if i == 0 {
				names, flags = names[:1], 1 // VER_FLG_BASE
			}
			size := 20 + 8*uint32(len(names))
			next := size
			if i+1 == len(l.verdefs) {
				next = 0
			}
			b = le.AppendUint16(b, 1)
			b = le.AppendUint16(b, flags)
			b = le.AppendUint16(b, uint16(i+1))
			b = le.AppendUint16(b, uint16(len(names)))
			b = le.AppendUint32(b, sysvHash(name))
			b = le.AppendUint32(b, 20)
			b = le.AppendUint32(b, next)
			for j, n := range names {
				b = le.AppendUint32(b, l.str(n))
				next := uint32(8)
				if j+1 == len(names) {
					next = 0
				}
				b = le.AppendUint32(b, next)
			}
		}
		o := read(".gnu.version_d", elf.SHT_GNU_VERDEF, 8, uint64(len(b)))
		o.link, o.info, o.data = ".dynstr", uint32(len(l.verdefs)), b
	}
	if len(l.needs) > 0 {
		var b []byte
		for i, n := range l.needs {
			next := 16 + 16*uint32(len(n.versions))
			if i+1 == len(l.needs) {
				next = 0
			}
			b = le.AppendUint16(b, 1)
			b = le.AppendUint16(b, uint16(len(n.versions)))
			b = le.AppendUint32(b, l.str(n.lib.name))
			b = le.AppendUint32(b, 16)
			b = le.AppendUint32(b, next)
			for j, v := range n.versions {
				next := uint32(16)
				if j+1 == len(n.versions) {
					next = 0
				}
				b = le.AppendUint32(b, sysvHash(v))
				b = le.AppendUint16(b, 0)
				b = le.AppendUint16(b, n.index[j])
				b = le.AppendUint32(b, l.str(v))
				b = le.AppendUint32(b, next)
			}
		}
		o := read(".gnu.version_r", elf.SHT_GNU_VERNEED, 8, uint64(len(b)))
		o.link, o.info, o.data = ".dynstr", uint32(len(l.needs)), b
	}
	return nil
}

// DF_ and DF_1_ bits.
const (
	dfOrigin, dfSymbolic, dfBindNow, dfStaticTLS                               = 1, 2, 8, 16
	df1Now, df1Global, df1NoDelete, df1InitFirst, df1NoOpen, df1Origin, df1PIE = 1, 2, 8, 0x20, 0x40, 0x80, 0x8000000
	df1NoDefLib                                                                = 0x800
)

// Tags that debug/elf has no names for.
const (
	dtRelaCount = 0x6ffffff9
	dtFlags1    = 0x6ffffffb
)

// dynamicEntries makes the contents of .dynamic: pairs of a tag and a value.
// Before the layout only their number and the strings are right.
func (l *dynLinker) dynamicEntries() [][2]uint64 {
	d := l.d
	var out [][2]uint64
	add := func(tag elf.DynTag, value uint64) { out = append(out, [2]uint64{uint64(tag), value}) }
	addr := func(tag elf.DynTag, name string) {
		if o := l.byName[name]; o != nil {
			add(tag, o.addr)
		}
	}
	size := func(tag elf.DynTag, name string) {
		if o := l.byName[name]; o != nil {
			add(tag, o.size)
		}
	}
	for _, lib := range l.allLibs {
		if !lib.indirect {
			add(elf.DT_NEEDED, uint64(l.str(lib.name)))
		}
	}
	if d.soname != "" && d.kind == kindShared {
		add(elf.DT_SONAME, uint64(l.str(d.soname)))
	}
	if len(d.rpath) > 0 {
		tag := elf.DT_RUNPATH
		if d.oldTags {
			tag = elf.DT_RPATH
		}
		add(tag, uint64(l.str(strings.Join(d.rpath, ":"))))
	}
	for _, a := range []struct {
		name     string
		tag, len elf.DynTag
	}{
		{".preinit_array", elf.DT_PREINIT_ARRAY, elf.DT_PREINIT_ARRAYSZ},
		{".init_array", elf.DT_INIT_ARRAY, elf.DT_INIT_ARRAYSZ},
		{".fini_array", elf.DT_FINI_ARRAY, elf.DT_FINI_ARRAYSZ},
	} {
		if o := l.byName[a.name]; o != nil && o.size > 0 {
			addr(a.tag, a.name)
			size(a.len, a.name)
		}
	}
	addr(elf.DT_HASH, ".hash")
	addr(elf.DT_GNU_HASH, ".gnu.hash")
	add(elf.DT_STRTAB, 0)
	add(elf.DT_SYMTAB, 0)
	add(elf.DT_STRSZ, uint64(len(l.strs)))
	add(elf.DT_SYMENT, 24)
	if d.executable() {
		add(elf.DT_DEBUG, 0)
	}
	if len(l.pltSyms) > 0 {
		addr(elf.DT_PLTGOT, ".got.plt")
		size(elf.DT_PLTRELSZ, ".rela.plt")
		add(elf.DT_PLTREL, uint64(elf.DT_RELA))
		addr(elf.DT_JMPREL, ".rela.plt")
	}
	if len(l.rels) > 0 {
		addr(elf.DT_RELA, ".rela.dyn")
		size(elf.DT_RELASZ, ".rela.dyn")
		add(elf.DT_RELAENT, 24)
	}
	flags, flags1 := uint64(0), d.flags1
	if d.origin {
		flags, flags1 = flags|dfOrigin, flags1|df1Origin
	}
	if d.symbolic && d.kind == kindShared {
		add(elf.DT_SYMBOLIC, 0)
		flags |= dfSymbolic
	}
	if d.now {
		flags, flags1 = flags|dfBindNow, flags1|df1Now
	}
	if l.staticTLS {
		flags |= dfStaticTLS
	}
	if d.kind == kindPIE || d.kind == kindStaticPIE {
		flags1 |= df1PIE
	}
	if flags != 0 {
		add(elf.DT_FLAGS, flags)
	}
	if flags1 != 0 {
		add(dtFlags1, flags1)
	}
	if len(l.verdefs) > 0 {
		addr(elf.DT_VERDEF, ".gnu.version_d")
		add(elf.DT_VERDEFNUM, uint64(len(l.verdefs)))
	}
	if len(l.needs) > 0 {
		addr(elf.DT_VERNEED, ".gnu.version_r")
		add(elf.DT_VERNEEDNUM, uint64(len(l.needs)))
	}
	if l.byName[".gnu.version"] != nil {
		addr(elf.DT_VERSYM, ".gnu.version")
	}
	relative := uint64(0)
	for _, r := range l.rels {
		if r.typ == rAArch64Relative {
			relative++
		}
	}
	if relative > 0 {
		add(dtRelaCount, relative)
	}
	add(elf.DT_NULL, 0)
	for i := range out {
		switch elf.DynTag(out[i][0]) {
		case elf.DT_STRTAB:
			if o := l.byName[".dynstr"]; o != nil {
				out[i][1] = o.addr
			}
		case elf.DT_SYMTAB:
			out[i][1] = l.byName[".dynsym"].addr
		}
	}
	return out
}

// special returns the value of a symbol that stands for a place of the layout,
// or nil if the name is not one.
func (l *dynLinker) special(name string) func() uint64 {
	start := func(section string) func() uint64 {
		return func() uint64 {
			if o := l.byName[section]; o != nil {
				return o.addr
			}
			return l.dynamicSec.addr // an empty array may be anywhere
		}
	}
	end := func(section string) func() uint64 {
		return func() uint64 {
			if o := l.byName[section]; o != nil {
				return o.addr + o.size
			}
			return l.dynamicSec.addr
		}
	}
	last := func(class sectionClass) func() uint64 { // the end of the data up to a class
		return func() uint64 {
			end := l.relroEnd
			for _, o := range l.secs {
				if o.class <= class && o.name != ".tbss" {
					end = max(end, o.addr+o.size)
				}
			}
			return end
		}
	}
	switch name {
	case "_DYNAMIC":
		return start(".dynamic")
	case "_GLOBAL_OFFSET_TABLE_":
		return start(".got")
	case "__ehdr_start", "__executable_start", "__dso_handle":
		return func() uint64 { return l.base }
	case "_etext", "etext", "__etext":
		return func() uint64 { return l.codeBase + uint64(len(l.cb.instrs))*4 }
	case "_edata", "edata", "__bss_start", "__bss_start__":
		return last(classData)
	case "_end", "end", "__end__", "__bss_end__":
		return last(classZero)
	}
	for _, a := range pointerArraySections {
		switch which, _ := strings.CutPrefix(name, "__"+a.name[1:]); which {
		case "_start":
			return start(a.name)
		case "_end":
			return end(a.name)
		}
	}
	for prefix, f := range map[string]func(string) func() uint64{"__start_": start, "__stop_": end} {
		section, ok := strings.CutPrefix(name, prefix)
		if ok && slices.ContainsFunc(l.objs, func(obj *objFile) bool {
			return slices.ContainsFunc(obj.chunks, func(ch *dataChunk) bool { return ch.section == section })
		}) {
			return f(section)
		}
	}
	return nil
}

// ── apply ─────────────────────────────────────────────────────────────────

func (l *dynLinker) apply() error {
	for _, o := range l.secs {
		if o.data == nil && o.typ != elf.SHT_NOBITS {
			o.data = make([]byte, o.size)
		}
	}
	// The code of the linker.
	addrs := map[string]uint64{"_DYNAMIC": l.dynamicSec.addr}
	if l.lseFlag != nil {
		addrs[lseFlagName] = l.lseFlag.out.addr + l.lseFlag.off
	} else if s := l.syms[lseFlagName]; s != nil && s.here() {
		addrs[lseFlagName] = l.addr(s)
	}
	if s := l.syms["getauxval"]; s != nil && s.got != 0 {
		addrs["GOT:getauxval"] = l.gotSec.addr + s.got
	}
	if err := l.cb.resolveAddrs(l.codeBase, addrs); err != nil {
		return fmt.Errorf("linker: runtime: %w", err)
	}
	for _, p := range l.prims {
		for _, ref := range p.refs {
			if _, ok := l.cb.labels[ref]; ok {
				continue
			}
			s := l.syms[ref]
			at := l.addr(s)
			if !s.here() {
				at = l.pltEntry(s)
			}
			l.cb.labels[ref] = int((at - l.codeBase) / 4)
		}
	}
	if err := l.cb.applyFixups(); err != nil {
		return fmt.Errorf("linker: fixups: %w", err)
	}
	if err := l.finishPLT(); err != nil {
		return err
	}
	if err := l.walk(); err != nil {
		return err
	}
	if l.a53 != a53Off {
		size := len(l.cb.instrs)
		code, err := fixErratum843419(l.cb.instrs, l.codeBase, l.objs, l.veneers, l.a53)
		if err != nil {
			return fmt.Errorf("linker: %w", err)
		}
		// What follows has its place already.
		for len(code) < size {
			code = append(code, encNOP())
		}
		l.cb.instrs = code
	}

	le := binary.LittleEndian
	le.PutUint64(l.gotSec.data, l.dynamicSec.addr)
	for _, g := range l.gotFill {
		le.PutUint64(l.gotSec.data[g.off:], g.value())
	}
	for i, e := range l.dynamicEntries() {
		le.PutUint64(l.dynamicSec.data[16*i:], e[0])
		le.PutUint64(l.dynamicSec.data[16*i+8:], e[1])
	}
	l.fillSymbols()

	// The relocations: those that need no symbol first, and of one symbol
	// together. The copies come last, but the order means nothing to them.
	type rela struct {
		at, info, addend uint64
		relative         bool
	}
	var out []rela
	for _, r := range l.rels {
		index := uint64(0)
		if r.sym != nil {
			index = uint64(r.sym.dynIndex)
		}
		out = append(out, rela{r.at(), index<<32 | uint64(r.typ), r.addend(), r.typ == rAArch64Relative})
	}
	slices.SortStableFunc(out, func(a, b rela) int {
		if a.relative != b.relative {
			if a.relative {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.info>>32, b.info>>32), cmp.Compare(a.at, b.at))
	})
	if o := l.byName[".rela.dyn"]; o != nil {
		for i, r := range out {
			le.PutUint64(o.data[24*i:], r.at)
			le.PutUint64(o.data[24*i+8:], r.info)
			le.PutUint64(o.data[24*i+16:], r.addend)
		}
	}
	return l.fillEhFrameHdr()
}

// finishPLT completes the PLT and fills the part of the GOT that belongs to it.
// Until a function is bound its slot leads to the header.
func (l *dynLinker) finishPLT() error {
	if len(l.pltSyms) == 0 {
		return nil
	}
	le := binary.LittleEndian
	set := func(at int, slot uint64) error {
		for i, rtype := range []uint32{rAArch64AdrPrelPgHi21, rAArch64Ldst64AbsLo12NC, rAArch64AddAbsLo12NC} {
			insn, err := relocInsn(l.cb.instrs[at+i], rtype, l.codeBase+uint64(at+i)*4, slot)
			if err != nil {
				return fmt.Errorf("linker: the PLT: %w", err)
			}
			l.cb.instrs[at+i] = insn
		}
		return nil
	}
	if err := set(1, l.gotPlt.addr+16); err != nil {
		return err
	}
	rela := l.byName[".rela.plt"]
	rela.info = uint32(l.gotPlt.index)
	for i, s := range l.pltSyms {
		off := gotPltHeader + 8*uint64(i)
		if err := set((pltHeader+i*pltEntrySize)/4, l.gotPlt.addr+off); err != nil {
			return err
		}
		le.PutUint64(l.gotPlt.data[off:], l.codeBase)
		le.PutUint64(rela.data[24*i:], l.gotPlt.addr+off)
		le.PutUint64(rela.data[24*i+8:], uint64(s.dynIndex)<<32|rAArch64JumpSlot)
	}
	return nil
}

func (l *dynLinker) fillSymbols() {
	le := binary.LittleEndian
	o := l.byName[".dynsym"]
	text := uint16(1)
	if len(l.pltSyms) > 0 {
		text = 2
	}
	for i, s := range l.symbols {
		raw := o.data[24*(i+1):]
		bind, typ := elf.STB_GLOBAL, s.typ
		if s.weak {
			bind = elf.STB_WEAK
		}
		if s.thread {
			typ = elf.STT_TLS
		}
		shndx, value, size, other := uint16(elf.SHN_UNDEF), uint64(0), uint64(0), byte(0)
		if s.here() {
			value, size = l.addr(s), s.size
			switch {
			case s.abs:
				shndx = uint16(elf.SHN_ABS)
			case s.chunk != nil:
				shndx = s.chunk.out.index
			case s.pltAddr:
				size = 0 // the symbol stays undefined, with an address
			default:
				shndx = text
			}
			if s.thread {
				value -= l.tlsStart
			}
			if s.vis == elf.STV_PROTECTED {
				other = byte(elf.STV_PROTECTED)
			}
		}
		le.PutUint32(raw, l.strOff[s.name])
		raw[4], raw[5] = byte(bind)<<4|byte(typ), other
		le.PutUint16(raw[6:], shndx)
		le.PutUint64(raw[8:], value)
		le.PutUint64(raw[16:], size)
	}
}

// ── .eh_frame_hdr ─────────────────────────────────────────────────────────

// ehCIE is what a record of unwind information that others share (a CIE) says
// of how they are written.
type ehCIE struct {
	begins     byte // how the address of the code is written
	routine    byte // how the address of the routine for handlers is written
	hasRoutine bool
}

// What ehRecords does not read.
var (
	errEHCutShort = errors.New("a record is cut short")
	errEHNoShared = errors.New("the record of a function refers to none that it shares")
	errEHUnread   = errors.New("a shared record says what is not read")
)

// ehRecords goes through unwind information (.eh_frame, and __eh_frame of
// macOS) and calls f with the offsets of each FDE and of the address of the
// code in it. reads says of a CIE whether the caller reads the FDEs that are
// written as it says. An error is what is not understood, and where: the
// linker for ELF then leaves the section alone, and the one for macOS
// refuses the file.
func ehRecords(data []byte, reads func(ehCIE) bool, f func(fde, pc int)) (int, error) {
	le := binary.LittleEndian
	cies := map[int]bool{}
	for at := 0; at+4 <= len(data); {
		size := int(le.Uint32(data[at:]))
		if size == 0 {
			at += 4
			continue
		}
		if size < 4 || size > len(data)-at-4 {
			return at, fmt.Errorf("a record of %d bytes, which does not fit", size)
		}
		rec := data[at+4 : at+4+size]
		if id := int(le.Uint32(rec)); id != 0 {
			switch {
			case !cies[at+4-id]:
				return at, errEHNoShared
			case size < 12:
				return at, errEHCutShort
			}
			f(at, at+8)
		} else {
			// version, augmentation string, two LEB128 numbers and a register,
			// then the length of the augmentation data and the data.
			if size < 9 || rec[4] != 1 && rec[4] != 3 {
				return at, errEHUnread
			}
			aug, rest, ok := bytes.Cut(rec[5:], []byte{0})
			if !ok || len(aug) == 0 || aug[0] != 'z' {
				return at, errEHUnread
			}
			skip := func() {
				for len(rest) > 0 && rest[0]&0x80 != 0 {
					rest = rest[1:]
				}
				rest = rest[min(1, len(rest)):]
			}
			for range 4 { // alignment of code and data, return register, length
				skip()
			}
			var cie ehCIE
			good := false
			for _, c := range aug[1:] {
				if len(rest) == 0 {
					return at, errEHCutShort
				}
				switch c {
				case 'R':
					cie.begins, good = rest[0], true
					rest = rest[1:]
				case 'L':
					rest = rest[1:]
				case 'P':
					n := cfiPointerSize(rest[0])
					if n == 0 || len(rest) < 1+n {
						return at, errEHUnread
					}
					cie.routine, cie.hasRoutine = rest[0], true
					rest = rest[1+n:]
				case 'S', 'B':
				default:
					return at, errEHUnread
				}
			}
			if !good || !reads(cie) {
				return at, errEHUnread
			}
			cies[at] = true
		}
		at += 4 + size
	}
	return 0, nil
}

// elfReadsCIE: addresses that are relative to their place, in 32 bits, which
// is all that gcc writes.
func elfReadsCIE(c ehCIE) bool {
	return c.begins == 0x1b && (!c.hasRoutine || c.routine&0xf == 0xb) // DW_EH_PE_pcrel | DW_EH_PE_sdata4
}

// countFDEs makes .eh_frame_hdr if there is unwind information, and ends that.
func (l *dynLinker) countFDEs() {
	l.ehFDEs = -1
	eh := l.byName[".eh_frame"]
	if eh == nil || eh.size == 0 {
		return
	}
	eh.data = append(eh.data, 0, 0, 0, 0)
	eh.size += 4
	if l.d.noEhFrameHdr {
		return
	}
	n := 0
	if _, err := ehRecords(eh.data, elfReadsCIE, func(int, int) { n++ }); err != nil {
		return
	}
	l.ehFDEs = n
	l.section(".eh_frame_hdr", classRead, elf.SHT_PROGBITS, 0, 4).size = 12 + 8*uint64(n)
}

func (l *dynLinker) fillEhFrameHdr() error {
	if l.ehFDEs < 0 {
		return nil
	}
	le := binary.LittleEndian
	eh, hdr := l.byName[".eh_frame"], l.byName[".eh_frame_hdr"]
	type entry struct{ pc, fde int32 }
	var table []entry
	ehRecords(eh.data, elfReadsCIE, func(fde, pc int) {
		at := eh.addr + uint64(pc)
		start := at + uint64(int64(int32(le.Uint32(eh.data[pc:]))))
		table = append(table, entry{int32(start - hdr.addr), int32(eh.addr + uint64(fde) - hdr.addr)})
	})
	slices.SortFunc(table, func(a, b entry) int { return cmp.Compare(a.pc, b.pc) })
	b := []byte{1, 0x1b, 0x03, 0x3b} // the encodings of what follows
	b = le.AppendUint32(b, uint32(eh.addr-(hdr.addr+4)))
	b = le.AppendUint32(b, uint32(len(table)))
	for _, e := range table {
		b = le.AppendUint32(b, uint32(e.pc))
		b = le.AppendUint32(b, uint32(e.fde))
	}
	copy(hdr.data, b)
	return nil
}

// ── write ─────────────────────────────────────────────────────────────────

func (l *dynLinker) write() error {
	d := l.d
	codeSize := uint64(len(l.cb.instrs)) * 4

	entry := uint64(0)
	if name := cmp.Or(d.entry, muslEntry); d.entry != "" || d.executable() {
		if at, ok := l.cb.labels[name]; ok {
			entry = l.codeBase + uint64(at)*4
		} else if s := l.syms[name]; s != nil && s.here() {
			entry = l.addr(s)
		} else {
			return fmt.Errorf("linker: undefined symbol '%s' (the entry point)", name)
		}
	}

	// The program headers.
	prog := func(typ elf.ProgType, flags elf.ProgFlag, off, addr, file, mem, align uint64) {
		l.phdrs = append(l.phdrs, elf.Prog64{Type: uint32(typ), Flags: uint32(flags), Off: off, Vaddr: addr, Paddr: addr, Filesz: file, Memsz: mem, Align: align})
	}
	whole := func(typ elf.ProgType, flags elf.ProgFlag, name string) {
		if o := l.byName[name]; o != nil {
			prog(typ, flags, o.off, o.addr, o.size, o.size, o.align)
		}
	}
	// extent returns the first section of some classes, and the end of the last
	// in the file and in memory.
	extent := func(lo, hi sectionClass) (first *outSection, file, mem uint64) {
		for _, o := range l.secs {
			if o.class < lo || o.class > hi || o.name == ".tbss" && first != nil {
				continue
			}
			if first == nil {
				first = o
			}
			if o.name == ".tbss" {
				continue
			}
			mem = o.addr + o.size - first.addr
			if o.typ != elf.SHT_NOBITS {
				file = mem
			}
		}
		return first, file, mem
	}
	if d.executable() {
		prog(elf.PT_PHDR, elf.PF_R, 64, l.base+64, l.headerSize-64, l.headerSize-64, 8)
	}
	if d.interpreted() {
		whole(elf.PT_INTERP, elf.PF_R, ".interp")
	}
	prog(elf.PT_LOAD, elf.PF_R|elf.PF_X, 0, l.base, l.codeOff+codeSize, l.codeOff+codeSize, l.pageSize)
	first, file, mem := extent(classRead, classRead)
	prog(elf.PT_LOAD, elf.PF_R, first.off, first.addr, file, mem, l.pageSize)
	first, file, mem = extent(classThread, classZero)
	prog(elf.PT_LOAD, elf.PF_R|elf.PF_W, first.off, first.addr, file, mem, l.pageSize)
	fileEnd := first.off + file
	whole(elf.PT_DYNAMIC, elf.PF_R|elf.PF_W, ".dynamic")
	if l.tlsMem > 0 || l.byName[".tdata"] != nil || l.byName[".tbss"] != nil {
		prog(elf.PT_TLS, elf.PF_R, l.tlsStart-first.addr+first.off, l.tlsStart, l.tlsFile, l.tlsMem, max(l.tlsAlign, 1))
	}
	whole(elf.PT_GNU_EH_FRAME, elf.PF_R, ".eh_frame_hdr")
	prog(elf.PT_GNU_STACK, l.stackFlags(l.objs), 0, 0, 0, 0, 16)
	if !d.noRelro {
		// To the end of the page, where nothing else is.
		size := l.relroEnd - first.addr
		_, file, _ := extent(classThread, classRelro)
		prog(elf.PT_GNU_RELRO, elf.PF_R, first.off, first.addr, file, size, 1)
	}
	if n := l.headerSize - 64; uint64(len(l.phdrs))*56 != n {
		return fmt.Errorf("linker: internal error: %d program headers, not %d", len(l.phdrs), n/56)
	}

	// The section headers.
	names := []byte{0}
	headers := []elf.Section64{{}}
	header := func(o *outSection) {
		h := elf.Section64{Name: uint32(len(names)), Type: uint32(o.typ), Flags: uint64(o.flags), Addr: o.addr, Off: o.off,
			Size: o.size, Info: o.info, Addralign: o.align, Entsize: o.entsize}
		if o.link != "" {
			h.Link = uint32(l.byName[o.link].index)
		}
		if o.name == ".rela.plt" {
			h.Flags |= uint64(elf.SHF_INFO_LINK)
		}
		names = append(append(names, o.name...), 0)
		headers = append(headers, h)
	}
	const code = elf.SHF_ALLOC | elf.SHF_EXECINSTR
	plt := l.pltSize()
	if plt > 0 {
		header(&outSection{name: ".plt", typ: elf.SHT_PROGBITS, flags: code, addr: l.codeBase, off: l.codeOff, size: plt, align: 16, entsize: 16})
	}
	textAlign := uint64(4)
	for _, obj := range l.objs {
		for a := obj.textAlign; a > textAlign; a /= 2 {
			if (l.codeBase+plt)%a == 0 {
				textAlign = a
			}
		}
	}
	header(&outSection{name: ".text", typ: elf.SHT_PROGBITS, flags: code, addr: l.codeBase + plt, off: l.codeOff + plt, size: codeSize - plt, align: textAlign})
	for _, o := range l.secs {
		header(o)
	}
	// And what no segment loads: what a debugger reads, the symbol table and the headers themselves.
	var symbols *outSymtab
	if l.keepSyms != symNone {
		symbols = &outSymtab{syms: l.outSymbols(l.keepSyms), tlsStart: l.tlsStart}
	}
	var debug []*outDebug
	if !l.noDebug {
		var err error
		if debug, err = joinDebug(l.objs, func(obj *objFile, i int) (uint64, bool) {
			s := l.bySym[obj][i]
			return l.addr(s), s != nil && s.here()
		}); err != nil {
			return err
		}
	}
	tail, shoff, shnum, shstrndx := fileTail(headers, names, debug, symbols, fileEnd)

	file64 := elf.Header64{
		Type: uint16(elf.ET_DYN), Machine: uint16(elf.EM_AARCH64), Version: uint32(elf.EV_CURRENT),
		Entry: entry, Phoff: 64, Shoff: shoff, Ehsize: 64, Phentsize: 56, Phnum: uint16(len(l.phdrs)),
		Shentsize: 64, Shnum: shnum, Shstrndx: shstrndx,
	}
	if d.kind == kindExec {
		file64.Type = uint16(elf.ET_EXEC)
	}
	copy(file64.Ident[:], elf.ELFMAG)
	file64.Ident[elf.EI_CLASS], file64.Ident[elf.EI_DATA] = byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB)
	file64.Ident[elf.EI_VERSION] = byte(elf.EV_CURRENT)

	out := make([]byte, fileEnd+uint64(len(tail)))
	put := func(off uint64, v any) {
		var b bytes.Buffer
		binary.Write(&b, binary.LittleEndian, v) // to a buffer: no error
		copy(out[off:], b.Bytes())
	}
	put(0, file64)
	put(64, l.phdrs)
	put(l.codeOff, l.cb.instrs)
	for _, o := range l.secs {
		if o.typ != elf.SHT_NOBITS {
			copy(out[o.off:], o.data)
		}
	}
	copy(out[fileEnd:], tail)

	if l.mapFile != "" {
		if err := l.writeMap(); err != nil {
			return err
		}
	}
	// A program that runs, or that has the library loaded, keeps the old file.
	if st, err := os.Lstat(l.out); err == nil && st.Mode().IsRegular() {
		os.Remove(l.out)
	}
	if err := os.WriteFile(l.out, out, 0o777); err != nil {
		return fmt.Errorf("linker: %w", err)
	}
	return nil
}

// writeMap writes the link map (linkmap.go).
func (l *dynLinker) writeMap() error {
	symVA := map[string]uint64{}
	real, weak := map[string]*objFile{}, map[string]*objFile{}
	for key, s := range l.syms {
		if !s.here() || s.lib != nil {
			continue
		}
		symVA[key] = l.addr(s)
		switch {
		case s.obj == nil || s.common:
		case s.weak:
			weak[key] = s.obj
		default:
			real[key] = s.obj
		}
	}
	if at, ok := l.cb.labels[muslEntry]; ok {
		symVA[muslEntry] = l.codeBase + uint64(at)*4
	}
	return writeLinkMap(l.mapFile, l.objs, symVA, real, weak)
}
