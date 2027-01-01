package main

// macldout_test.go: tests of the linker for macOS writing a program
// (GAST-154) and signing it (GAST-155).
//
// No Linux runs a program for macOS, so on Linux the tests read what the
// linker wrote:
//
//   - a checker of their own (checkMacProgram), which reads the file with
//     debug/macho and by itself: the segments and sections, every word that
//     dyld is to set, every reference of every object file as the program
//     has it, the symbols, the exports and the signature;
//   - LLVM's tools, which read it too, and LLVM's linker, which links the
//     same files: the two programs name the same symbols of the same
//     libraries in the same sections.
//
// On a Mac the programs run, and Apple's tools read them
// (TestMacOSLinkRuns...).

import (
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// macLinkSDK is an SDK of the tests' own with the few symbols of libSystem
// that their programs need, handed on by libSystem as the real one does.
const macLinkSDK = "testdata/mac/ld/linksdk"

// featuresByGaston is where featureObjects takes an option of clang: the C
// files are then compiled by gaston.
const featuresByGaston = "gaston"

// featureObjects compiles the program of testdata/mac/ld/link_main.c: three
// object files and an archive of two members. opt is an option of clang,
// which compiles them, or featuresByGaston; the file of assembly is clang's
// either way (GAST-158 has gaston's assembler for macOS).
func featureObjects(t *testing.T, dir, opt string) []string {
	t.Helper()
	obj := func(name string, args ...string) string {
		out := filepath.Join(dir, strings.TrimSuffix(name, filepath.Ext(name))+".o")
		src := "testdata/mac/ld/" + name
		switch {
		case strings.HasSuffix(name, ".s"):
			clangMachO(t, src, out)
			return out
		case opt != featuresByGaston:
			clangMachO(t, src, out, append([]string{opt}, args...)...)
			return out
		}
		args = append([]string{macTarget, "-c", "-w", "-o", out, src}, args...)
		if out, err := exec.Command(driverBin(t), args...).CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("gaston %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	// -fcommon: the tentative definitions are to be tentative.
	inputs := []string{obj("link_main.c", "-fcommon"), obj("link_other.c", "-fcommon"), obj("link_asm.s")}
	archive := filepath.Join(dir, "liblink.a")
	if err := archiveCreate(archive, []string{obj("link_member.c"), obj("link_unused.c")}); err != nil {
		t.Fatal(err)
	}
	return append(inputs, archive)
}

// linkForTest links files against the SDK of the tests and returns the
// layout and the program.
func linkForTest(t *testing.T, opts macLinkOptions, files ...string) (*macImage, []byte) {
	t.Helper()
	for _, f := range files {
		opts.inputs = append(opts.inputs, macInput{file: f})
	}
	if opts.sysroot == "" {
		opts.sysroot = macLinkSDK
	}
	if opts.output == "" {
		opts.output = "prog"
	}
	opts, err := opts.settled()
	if err != nil {
		t.Fatal(err)
	}
	if opts.entry != "" {
		opts.roots = append(opts.roots, opts.entry)
	}
	link, err := macResolve(opts)
	if err != nil {
		t.Fatal(err)
	}
	im, data, err := macBuildProgram(link, opts)
	if err != nil {
		t.Fatal(err)
	}
	return im, data
}

// ── reading a program, without the linker's help ─────────────────────────────

// readFixup is a word that dyld sets, as the file says it.
type readFixup struct {
	bind    bool
	target  uint64 // of one that is an address of the program
	name    string // of one that is the address of a symbol of a library
	ordinal int
	weak    bool
	addend  int64
}

func (f readFixup) String() string {
	if !f.bind {
		return fmt.Sprintf("address %#x", f.target)
	}
	s := fmt.Sprintf("%s of library %d", f.name, f.ordinal)
	if f.addend != 0 {
		s += fmt.Sprintf(" + %d", f.addend)
	}
	if f.weak {
		s += " (weak)"
	}
	return s
}

// macProgram is a linked program as a test reads it.
type macProgram struct {
	data   []byte
	file   *macho.File
	segs   []*macho.Segment
	fixups map[uint64]readFixup
	edit   map[uint32][2]uint32 // of a load command that names a part of __LINKEDIT: where, and how much
	libs   []string
	// base is the address of the start of the file, and text which of segs
	// is __TEXT: a program has __PAGEZERO before it.
	base uint64
	text int
}

// validOrdinal reports whether n stands for where a symbol is found: one of
// the libraries that the file names, or one of the two numbers that are no
// library's.
func (p *macProgram) validOrdinal(n int) bool {
	return n == machoDynamicLookupOrdinal || n == machoLoaderOrdinal || n >= 1 && n <= len(p.libs)
}

func readMacProgram(t *testing.T, data []byte) *macProgram {
	t.Helper()
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("debug/macho does not read the program: %v", err)
	}
	p := &macProgram{data: data, file: f, fixups: map[uint64]readFixup{}, edit: map[uint32][2]uint32{}}
	if f.Type == macho.TypeExec {
		p.base, p.text = machoImageBase, 1
	}
	for _, l := range f.Loads {
		raw := l.Raw()
		cmd := binary.LittleEndian.Uint32(raw)
		switch cmd {
		case machoLCDyldChainedFixups, machoLCDyldExportsTrie, machoLCFunctionStarts, machoLCDataInCode, machoLCCodeSignature:
			p.edit[cmd] = [2]uint32{binary.LittleEndian.Uint32(raw[8:]), binary.LittleEndian.Uint32(raw[12:])}
		case machoLCLoadDylib, machoLCLoadWeakDylib:
			name := raw[binary.LittleEndian.Uint32(raw[8:]):]
			p.libs = append(p.libs, string(name[:bytes.IndexByte(name, 0)]))
		}
		if seg, ok := l.(*macho.Segment); ok {
			p.segs = append(p.segs, seg)
		}
	}
	p.readFixups(t)
	return p
}

// reserved is the two fields of section i that debug/macho does not read:
// where its indirect symbols begin, and the size of a stub.
func (p *macProgram) reserved(i int) (uint32, uint32) {
	for _, seg := range p.segs {
		if i >= int(seg.Nsect) {
			i -= int(seg.Nsect)
			continue
		}
		raw := seg.Raw()[machoSegmentLen+machoSectionLen*i:]
		return binary.LittleEndian.Uint32(raw[68:]), binary.LittleEndian.Uint32(raw[72:])
	}
	return 0, 0
}

// at is the bytes of the file that are at the address addr.
func (p *macProgram) at(t *testing.T, addr uint64, n int) []byte {
	t.Helper()
	for _, seg := range p.segs {
		if addr >= seg.Addr && addr+uint64(n) <= seg.Addr+seg.Filesz {
			off := seg.Offset + addr - seg.Addr
			return p.data[off : off+uint64(n)]
		}
	}
	t.Fatalf("the address %#x is in no segment's part of the file", addr)
	return nil
}

func (p *macProgram) u32(t *testing.T, addr uint64) uint32 {
	t.Helper()
	return binary.LittleEndian.Uint32(p.at(t, addr, 4))
}

func (p *macProgram) u64(t *testing.T, addr uint64) uint64 {
	t.Helper()
	return binary.LittleEndian.Uint64(p.at(t, addr, 8))
}

// readFixups follows the chains of LC_DYLD_CHAINED_FIXUPS.
func (p *macProgram) readFixups(t *testing.T) {
	t.Helper()
	where, ok := p.edit[machoLCDyldChainedFixups]
	if !ok {
		t.Fatal("the program has no LC_DYLD_CHAINED_FIXUPS")
	}
	blob := p.data[where[0] : where[0]+where[1]]
	u32 := func(at uint32) uint32 { return binary.LittleEndian.Uint32(blob[at:]) }
	u16 := func(at uint32) uint32 { return uint32(binary.LittleEndian.Uint16(blob[at:])) }
	if v := u32(0); v != 0 {
		t.Fatalf("the fix-ups are of version %d", v)
	}
	starts, importsAt, symbolsAt, count, format := u32(4), u32(8), u32(12), u32(16), u32(20)
	type imported struct {
		name    string
		ordinal int
		weak    bool
		addend  int64
	}
	var imports []imported
	for i := uint32(0); i < count; i++ {
		var imp imported
		var word uint32
		switch format {
		case machoChainedImport:
			word = u32(importsAt + 4*i)
		case machoChainedImportAddend:
			word = u32(importsAt + 8*i)
			imp.addend = int64(int32(u32(importsAt + 8*i + 4)))
		default:
			t.Fatalf("the imports are in the form %d", format)
		}
		name := blob[symbolsAt+word>>9:]
		imp.name, imp.ordinal, imp.weak = string(name[:bytes.IndexByte(name, 0)]), int(word&0xff), word&0x100 != 0
		imports = append(imports, imp)
	}
	if n := u32(starts); int(n) != len(p.segs) {
		t.Fatalf("the fix-ups speak of %d segments, and the program has %d", n, len(p.segs))
	}
	for i, seg := range p.segs {
		off := u32(starts + 4 + 4*uint32(i))
		if off == 0 {
			continue
		}
		s := starts + off
		pageSize, ptrFormat, pages := u16(s+4), u16(s+6), u16(s+20)
		segOff := binary.LittleEndian.Uint64(blob[s+8:])
		if pageSize != machoPageSize || segOff != seg.Addr-p.base {
			t.Errorf("segment %s: pages of %#x at %#x, want %#x at %#x", seg.Name, pageSize, segOff, machoPageSize, seg.Addr-p.base)
		}
		if ptrFormat != machoChainedPtr64Offset {
			t.Fatalf("segment %s: the words are in the form %d", seg.Name, ptrFormat)
		}
		for page := uint32(0); page < pages; page++ {
			start := u16(s + 22 + 2*page)
			if start == machoChainNone {
				continue
			}
			addr := seg.Addr + uint64(page)*machoPageSize + uint64(start)
			for {
				if addr/machoPageSize != (seg.Addr+uint64(page)*machoPageSize)/machoPageSize {
					t.Fatalf("segment %s: a chain leaves its page, at %#x", seg.Name, addr)
				}
				word := p.u64(t, addr)
				var fx readFixup
				if word>>63 != 0 {
					n := word & 0xffffff
					if n >= uint64(len(imports)) {
						t.Fatalf("at %#x: import %d of %d", addr, n, len(imports))
					}
					imp := imports[n]
					fx = readFixup{bind: true, name: imp.name, ordinal: imp.ordinal, weak: imp.weak, addend: imp.addend + int64(word>>24&0xff)}
				} else {
					if word>>36&0xff != 0 {
						t.Errorf("at %#x: the top byte of the address is %#x", addr, word>>36&0xff)
					}
					fx = readFixup{target: p.base + word&(1<<36-1)}
				}
				if _, twice := p.fixups[addr]; twice {
					t.Fatalf("at %#x: the word is in two chains", addr)
				}
				p.fixups[addr] = fx
				next := word >> 51 & 0xfff
				if next == 0 {
					break
				}
				addr += next * machoChainStride
			}
		}
	}
}

// uleb reads a number from b and returns it with what follows it.
func readULEB(t *testing.T, b []byte) (uint64, []byte) {
	t.Helper()
	var v uint64
	for i := 0; i < len(b); i++ {
		v |= uint64(b[i]&0x7f) << (7 * i)
		if b[i]&0x80 == 0 {
			return v, b[i+1:]
		}
	}
	t.Fatal("a number does not end")
	return 0, nil
}

// readTrie reads the exports of a program: for each name the flags and the
// place.
func readTrie(t *testing.T, trie []byte) map[string][2]uint64 {
	t.Helper()
	out := map[string][2]uint64{}
	var walk func(off uint64, name string, depth int)
	walk = func(off uint64, name string, depth int) {
		if depth > 256 || off >= uint64(len(trie)) {
			t.Fatalf("the trie of exports is wrong at %q", name)
		}
		size, rest := readULEB(t, trie[off:])
		if size != 0 {
			flags, r := readULEB(t, rest)
			addr, _ := readULEB(t, r)
			out[name] = [2]uint64{flags, addr}
		}
		rest = rest[size:]
		count := int(rest[0])
		rest = rest[1:]
		for i := 0; i < count; i++ {
			end := bytes.IndexByte(rest, 0)
			label := string(rest[:end])
			var child uint64
			child, rest = readULEB(t, rest[end+1:])
			walk(child, name+label, depth+1)
		}
	}
	if len(trie) > 0 {
		walk(0, "", 0)
	}
	return out
}

// ── the checker ──────────────────────────────────────────────────────────────

// adrpPage is the page that the adrp insn at place computes.
func adrpPage(t *testing.T, place uint64, insn uint32) uint64 {
	t.Helper()
	if insn&0x9f000000 != 0x90000000 {
		t.Fatalf("at %#x: %#08x is no adrp", place, insn)
	}
	imm := int64(insn>>5&0x7ffff)<<2 | int64(insn>>29&3)
	imm = imm << 43 >> 43
	return uint64(int64(place&^0xfff) + imm<<12)
}

// low12 is the 12 bits of an address that insn adds or reads at, and
// whether it reads.
func low12(t *testing.T, place uint64, insn uint32) (off uint64, load bool) {
	t.Helper()
	imm := uint64(insn >> 10 & 0xfff)
	switch {
	case insn&0x1f000000 == 0x11000000:
		if insn>>22&1 != 0 {
			t.Fatalf("at %#x: %#08x shifts its number", place, insn)
		}
		return imm, false
	case insn&0x3b000000 == 0x39000000:
		shift := insn >> 30
		if insn&0x04800000 == 0x04800000 {
			shift = 4
		}
		return imm << shift, true
	}
	t.Fatalf("at %#x: %#08x takes no 12 bits of an address", place, insn)
	return 0, false
}

// stubSlot is the entry of the table of addresses that the stub at addr jumps
// through.
func (p *macProgram) stubSlot(t *testing.T, addr uint64) uint64 {
	t.Helper()
	i0, i1, i2 := p.u32(t, addr), p.u32(t, addr+4), p.u32(t, addr+8)
	if i0&0x9f00001f != 0x90000010 || i1&0xffc003ff != 0xf9400210 || i2 != 0xd61f0200 {
		t.Fatalf("at %#x: %#08x %#08x %#08x is no stub", addr, i0, i1, i2)
	}
	return adrpPage(t, addr, i0) + uint64(i1>>10&0xfff)*8
}

// checkMacProgram checks the program data, which im is the layout of.
func checkMacProgram(t *testing.T, im *macImage, data []byte) *macProgram {
	t.Helper()
	p := readMacProgram(t, data)
	f := p.file
	kind := im.opts.kind
	wantType := [...]macho.Type{macho.TypeExec, macho.TypeDylib, macho.TypeBundle}[kind]
	if f.Type != wantType || uint32(f.Cpu) != machoCPUArm64 {
		t.Errorf("the file is of type %v for %v, want %v", f.Type, f.Cpu, wantType)
	}
	wantFlags := uint32(machoFlagNoUndefs|machoFlagDyldLink|machoFlagTwoLevel) |
		[...]uint32{machoFlagPIE, machoFlagNoReexports, 0}[kind]
	if got := uint32(f.Flags) &^ machoFlagHasTLV; got != wantFlags {
		t.Errorf("the flags are %#x, want %#x", got, wantFlags)
	}

	// The segments: pages, one after the other in memory and in the file,
	// to __LINKEDIT, which ends the file. A program begins with 4 GiB of
	// nothing; a library and a plug-in begin at 0.
	if len(p.segs) < p.text+2 || p.segs[p.text].Name != "__TEXT" || p.segs[len(p.segs)-1].Name != "__LINKEDIT" {
		t.Fatalf("the segments are %v", p.segs)
	}
	if kind == macProgramFile {
		if z := p.segs[0]; z.Name != "__PAGEZERO" || z.Addr != 0 || z.Memsz != machoImageBase || z.Filesz != 0 || z.Prot != 0 {
			t.Errorf("__PAGEZERO is %+v", z.SegmentHeader)
		}
	}
	if text := p.segs[p.text]; text.Addr != p.base || text.Offset != 0 {
		t.Errorf("__TEXT is at %#x, %#x in the file: want %#x and the start of the file", text.Addr, text.Offset, p.base)
	}
	// What says of the file which kind it is: where a program starts and
	// what loads it, and the name of a library.
	has := map[uint32]bool{}
	for _, l := range f.Loads {
		has[binary.LittleEndian.Uint32(l.Raw())] = true
	}
	for cmd, want := range map[uint32]bool{machoLCMain: kind == macProgramFile, machoLCLoadDylinker: kind == macProgramFile,
		machoLCIDDylib: kind == macDylibFile} {
		if has[cmd] != want {
			t.Errorf("a %s: that it has the load command %#x is %v", kind, cmd, has[cmd])
		}
	}
	for i, seg := range p.segs[1:] {
		prev := p.segs[i]
		if seg.Addr%machoPageSize != 0 || seg.Offset%machoPageSize != 0 || seg.Memsz%machoPageSize != 0 {
			t.Errorf("%s: at %#x, %#x in the file, of %#x bytes: not whole pages", seg.Name, seg.Addr, seg.Offset, seg.Memsz)
		}
		if seg.Addr != prev.Addr+prev.Memsz || seg.Offset != prev.Offset+prev.Filesz {
			t.Errorf("%s does not follow %s: at %#x and %#x in the file, after %#x and %#x", seg.Name, prev.Name,
				seg.Addr, seg.Offset, prev.Addr+prev.Memsz, prev.Offset+prev.Filesz)
		}
		if seg.Filesz > seg.Memsz || seg.Memsz == 0 {
			t.Errorf("%s: %#x bytes in the file and %#x in memory", seg.Name, seg.Filesz, seg.Memsz)
		}
		if seg.Prot&machoProtWrite != 0 && seg.Prot&machoProtExec != 0 {
			t.Errorf("%s can be written and run", seg.Name)
		}
	}
	if last := p.segs[len(p.segs)-1]; last.Offset+last.Filesz != uint64(len(data)) {
		t.Errorf("__LINKEDIT ends at %#x and the file at %#x", last.Offset+last.Filesz, len(data))
	}

	// The sections: each in its segment, in order, where the segment says
	// that the file has it, and what is zeros at the end.
	var prevEnd uint64
	for _, s := range f.Sections {
		seg := f.Segment(s.Seg)
		if seg == nil {
			t.Errorf("section %s,%s: no such segment", s.Seg, s.Name)
			continue
		}
		zeros := s.Flags&machoSecTypeMask == machoSecZerofill || s.Flags&machoSecTypeMask == machoSecTLVZerofill
		switch {
		case s.Addr < seg.Addr || s.Addr+s.Size > seg.Addr+seg.Memsz:
			t.Errorf("section %s,%s is outside its segment", s.Seg, s.Name)
		case s.Addr < prevEnd:
			t.Errorf("section %s,%s begins at %#x, before the end of the one before it (%#x)", s.Seg, s.Name, s.Addr, prevEnd)
		case s.Addr%(1<<s.Align) != 0:
			t.Errorf("section %s,%s is at %#x, not aligned to 2^%d", s.Seg, s.Name, s.Addr, s.Align)
		case zeros && s.Offset != 0:
			t.Errorf("section %s,%s is of zeros and at %#x in the file", s.Seg, s.Name, s.Offset)
		case !zeros && (uint64(s.Offset) != seg.Offset+s.Addr-seg.Addr || s.Addr+s.Size > seg.Addr+seg.Filesz):
			t.Errorf("section %s,%s: at %#x in the file, and its segment has %#x for it", s.Seg, s.Name, s.Offset, seg.Offset+s.Addr-seg.Addr)
		case s.Size == 0:
			t.Errorf("section %s,%s is empty", s.Seg, s.Name)
		}
		prevEnd = s.Addr + s.Size
	}

	// The parts of __LINKEDIT: in it, in the order of Apple's linker, at
	// multiples of 8 and not one in another.
	le := p.segs[len(p.segs)-1]
	type piece struct {
		name      string
		off, size uint64
	}
	var pieces []piece
	add := func(name string, cmd uint32) {
		if w, ok := p.edit[cmd]; ok {
			pieces = append(pieces, piece{name, uint64(w[0]), uint64(w[1])})
		} else if cmd != machoLCCodeSignature || !im.opts.noSignature {
			t.Errorf("the program has no load command for %s", name)
		}
	}
	add("the fix-ups", machoLCDyldChainedFixups)
	add("the exports", machoLCDyldExportsTrie)
	add("the starts of functions", machoLCFunctionStarts)
	add("the data in code", machoLCDataInCode)
	if f.Symtab == nil || f.Dysymtab == nil {
		t.Fatal("the program has no symbol table")
	}
	// debug/macho reads the symbols and not where they are.
	symtab := f.Symtab.Raw()
	pieces = append(pieces,
		piece{"the symbols", uint64(binary.LittleEndian.Uint32(symtab[8:])), uint64(binary.LittleEndian.Uint32(symtab[12:])) * machoNlistLen},
		piece{"the indirect symbols", uint64(f.Dysymtab.Indirectsymoff), uint64(f.Dysymtab.Nindirectsyms) * 4},
		piece{"the names", uint64(binary.LittleEndian.Uint32(symtab[16:])), uint64(binary.LittleEndian.Uint32(symtab[20:]))})
	add("the signature", machoLCCodeSignature)
	at := le.Offset
	for _, pc := range pieces {
		align := uint64(8)
		if pc.name == "the signature" {
			align = 16
		}
		if pc.off < at || pc.off%align != 0 || pc.off+pc.size > le.Offset+le.Filesz {
			t.Errorf("%s are at %#x, of %#x bytes: after %#x, in __LINKEDIT and aligned to %d is expected", pc.name, pc.off, pc.size, at, align)
		}
		at = pc.off + pc.size
	}

	// Every word that dyld sets: the linker meant it, it is in data that
	// the file has and that can be written, and what it is set to exists.
	want := map[uint64]string{}
	for _, fx := range im.fixups {
		w := readFixup{target: fx.target}
		if fx.g != nil {
			w = readFixup{bind: true, name: fx.g.name, ordinal: im.ordinal(fx.g), weak: fx.g.weakImport, addend: fx.addend}
		}
		want[fx.addr] = w.String()
	}
	got := map[uint64]string{}
	text := p.segs[p.text]
	for addr, fx := range p.fixups {
		got[addr] = fx.String()
		var in *macho.Segment
		for _, seg := range p.segs {
			if addr >= seg.Addr && addr+8 <= seg.Addr+seg.Filesz {
				in = seg
			}
		}
		switch {
		case in == nil:
			t.Errorf("a word to be set at %#x is in no segment's part of the file", addr)
		case in.Prot&machoProtWrite == 0:
			t.Errorf("a word to be set at %#x is in %s, which is not written to", addr, in.Name)
		case addr%machoChainStride != 0:
			t.Errorf("a word to be set at %#x is not at a multiple of 4", addr)
		case fx.bind && !p.validOrdinal(fx.ordinal):
			t.Errorf("at %#x: %s, and the program names %d libraries", addr, fx, len(p.libs))
		case !fx.bind && (fx.target < text.Addr || fx.target > le.Addr):
			t.Errorf("at %#x: %s, which is outside the program", addr, fx)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the file has %d words to be set, and the linker meant %d", len(got), len(want))
	}
	for addr, w := range want {
		if got[addr] != w {
			t.Errorf("at %#x the file says %q, and the linker meant %q", addr, got[addr], w)
		}
	}

	checkMacReferences(t, im, p)
	checkMacSymbols(t, im, p)
	checkMacUnwind(t, im, p) // macunwind_test.go
	if !im.opts.noSignature {
		checkMacSignature(t, im, p)
	}
	return p
}

// macLeads is what the reference r of section s is to: the address in the
// program, or the name of a symbol of a library; and what the file calls it,
// a section or a symbol.
func macLeads(t *testing.T, im *macImage, s *macSection, r *macReloc) (to uint64, name, what string) {
	t.Helper()
	ref, to, _, err := im.resolve(s, r)
	switch {
	case err != nil:
		t.Fatal(err)
	case r.sym == nil:
		return to, "", r.sect.String()
	case ref.imported():
		return 0, ref.g.name, ref.name()
	}
	return to, "", ref.name()
}

// checkMacReferences goes through every reference of every object file and
// reads, from the program, where it leads now.
func checkMacReferences(t *testing.T, im *macImage, p *macProgram) {
	t.Helper()
	checked := 0
	for _, obj := range im.link.objects {
		for _, s := range obj.sections {
			if s.out == nil || s.out.index == 0 {
				continue
			}
			pages := map[string]uint64{} // of the adrp of a pair, by what it refers to
			for _, r := range s.relocs {
				place := s.out.addr + s.outOff + r.offset
				fail := func(format string, args ...any) {
					t.Helper()
					t.Errorf("%s, section %s at %#x (%#x in the program), %s: %s", obj.name(), s, r.offset, place,
						machoRelName(r.kind), fmt.Sprintf(format, args...))
				}
				to, name, what := macLeads(t, im, s, &r)
				key := fmt.Sprint(what, " ", r.addend)
				// through says whether the entry slot of a table leads
				// to it.
				through := func(slot uint64) bool {
					fx, ok := p.fixups[slot]
					switch {
					case !ok:
						return name == "" && p.u64(t, slot) == to // a number that is no address
					case name != "":
						return fx.bind && fx.name == name
					}
					return !fx.bind && fx.target == to
				}
				checked++
				switch r.kind {
				case machoRelBranch26:
					insn := p.u32(t, place)
					dest := uint64(int64(place) + int64(int32(insn<<6))>>4)
					if name == "" {
						if dest != to {
							fail("the call goes to %#x, want %#x", dest, to)
						}
					} else if !through(p.stubSlot(t, dest)) {
						fail("the call goes to a stub that does not lead to %s", name)
					}
				case machoRelPage21:
					if got := adrpPage(t, place, p.u32(t, place)); got != to&^0xfff {
						fail("the page is %#x, want %#x", got, to&^0xfff)
					}
				case machoRelPageOff12:
					if got, _ := low12(t, place, p.u32(t, place)); got != to&0xfff {
						fail("the 12 bits are %#x, want %#x", got, to&0xfff)
					}
				case machoRelGotPage21, machoRelTLVPage21:
					pages[key] = adrpPage(t, place, p.u32(t, place))
				case machoRelGotPageOff12, machoRelTLVPageOff12:
					page, ok := pages[key]
					if !ok {
						fail("no adrp before it")
						break
					}
					off, load := low12(t, place, p.u32(t, place))
					switch addr := page + off; {
					case !load && name == "":
						// The address itself, computed.
						if addr != to {
							fail("the address computed is %#x, want %#x", addr, to)
						}
					case !load:
						fail("the address of %s, which a library has, is computed", name)
					case !through(addr):
						fail("the entry at %#x of the table does not lead to it", addr)
					}
				case machoRelPointerToGot:
					slot := uint64(int64(place) + int64(int32(p.u32(t, place))))
					if r.size == 8 {
						slot = p.fixups[place].target
					}
					if !through(slot) {
						fail("the entry at %#x of the table does not lead to it", slot)
					}
				case machoRelUnsigned:
					fx, set := p.fixups[place]
					value := p.u64(t, place&^7) // not read where it is not used
					if r.size == 4 {
						value = uint64(int64(int32(p.u32(t, place))))
					} else {
						value = p.u64(t, place)
					}
					tlv := s.kind() == machoSecTLVVariables && r.sym != nil && r.sym.kind == macDefined &&
						(r.sym.sect.kind() == machoSecTLVRegular || r.sym.sect.kind() == machoSecTLVZerofill)
					switch {
					case s.debug():
						// The address as it is linked, or 0 for what a
						// library has: dyld sets nothing.
						if set || value != to {
							fail("the value is %#x, want %#x (set by dyld: %v)", value, to, set)
						}
					case r.minus != nil:
						m, err := im.target(r.minus)
						if err != nil {
							t.Fatal(err)
						}
						from, _, _ := im.addrOf(m)
						if set || value != to-from {
							fail("the distance is %#x, want %#x", value, to-from)
						}
					case tlv:
						if set || value != to-im.tlvStart {
							fail("the place among the thread-local values is %#x, want %#x", value, to-im.tlvStart)
						}
					case name != "":
						if !set || !fx.bind || fx.name != name || fx.addend != r.addend {
							fail("dyld sets %v, want %s + %d", fx, name, r.addend)
						}
					case r.sym != nil && r.sym.kind == macAbsolute:
						if set || value != to {
							fail("the number is %#x, want %#x", value, to)
						}
					default:
						if !set || fx.bind || fx.target != to {
							fail("dyld sets %v, want the address %#x", fx, to)
						}
					}
				default:
					fail("not checked")
				}
			}
		}
	}
	if checked == 0 {
		t.Error("the program has no reference to check")
	}
	t.Logf("%d references, %d words that dyld sets", checked, len(p.fixups))
}

// checkMacSymbols checks the symbol table, the indirect symbols, the exports
// and the starts of the functions.
func checkMacSymbols(t *testing.T, im *macImage, p *macProgram) {
	t.Helper()
	f := p.file
	syms, err := machoSymtab(f, p.data)
	if err != nil {
		t.Fatal(err)
	}
	d := f.Dysymtab
	if d.Ilocalsym != 0 || d.Iextdefsym != d.Nlocalsym || d.Iundefsym != d.Iextdefsym+d.Nextdefsym || int(d.Iundefsym+d.Nundefsym) != len(syms) {
		t.Fatalf("the groups of symbols are %d+%d, %d+%d, %d+%d of %d", d.Ilocalsym, d.Nlocalsym, d.Iextdefsym, d.Nextdefsym,
			d.Iundefsym, d.Nundefsym, len(syms))
	}
	defined := map[string]uint64{}
	addrs := map[uint64]bool{}
	for i, s := range syms {
		group := "local"
		switch {
		case uint32(i) >= d.Iundefsym:
			group = "undefined"
		case uint32(i) >= d.Iextdefsym:
			group = "defined"
		}
		ext, typ := s.Type&machoNExt != 0, s.Type&machoNTypeMask
		switch {
		case group == "local" && (ext || typ == machoNUndf):
			t.Errorf("symbol %s is among the local ones, and is of type %#x", s.Name, s.Type)
		case group == "defined" && (!ext || typ == machoNUndf):
			t.Errorf("symbol %s is among the defined ones, and is of type %#x", s.Name, s.Type)
		case group == "undefined":
			ordinal := int(s.Desc >> 8)
			if !ext || typ != machoNUndf || !p.validOrdinal(ordinal) {
				t.Errorf("symbol %s is among the undefined ones: type %#x, library %d of %d", s.Name, s.Type, ordinal, len(p.libs))
			}
		}
		if group != "local" && i > 0 && group == func() string {
			if uint32(i-1) >= d.Iundefsym {
				return "undefined"
			} else if uint32(i-1) >= d.Iextdefsym {
				return "defined"
			}
			return "local"
		}() && syms[i-1].Name >= s.Name {
			t.Errorf("the %s symbols are not sorted: %s before %s", group, syms[i-1].Name, s.Name)
		}
		if typ == machoNSect {
			if s.Sect == 0 || int(s.Sect) > len(f.Sections) {
				t.Errorf("symbol %s is in section %d of %d", s.Name, s.Sect, len(f.Sections))
			} else if sec := f.Sections[s.Sect-1]; (s.Value < sec.Addr || s.Value > sec.Addr+sec.Size) && s.Name != "__mh_execute_header" {
				// (The start of the program is before every section,
				// and is said to be in the first.)
				t.Errorf("symbol %s is at %#x, outside its section %s,%s", s.Name, s.Value, sec.Seg, sec.Name)
			}
			addrs[s.Value] = true
		}
		if group == "defined" {
			defined[s.Name] = s.Value
		}
	}

	// The exports are the symbols that the program defines for all.
	exports := readTrie(t, p.data[p.edit[machoLCDyldExportsTrie][0]:][:p.edit[machoLCDyldExportsTrie][1]])
	if _, ok := exports["__mh_execute_header"]; ok != (im.opts.kind == macProgramFile) {
		t.Errorf("a %s: that it exports __mh_execute_header is %v", im.opts.kind, ok)
	}
	if !im.opts.strip {
		for name, addr := range defined {
			e, ok := exports[name]
			if !ok || e[0]&machoExportKindMask != machoExportKindAbsolute && e[1] != addr-p.base {
				t.Errorf("%s is at %#x and exported at %#x (%v)", name, addr, p.base+e[1], ok)
			}
		}
		if len(exports) != len(defined) {
			t.Errorf("%d exports and %d symbols that the program defines for all", len(exports), len(defined))
		}
	}

	// LC_MAIN names the entry by its place in the file.
	for _, l := range f.Loads {
		raw := l.Raw()
		if binary.LittleEndian.Uint32(raw) != machoLCMain {
			continue
		}
		// (The symbol of the entry is among those for all unless they
		// were taken away, or a list keeps it in.)
		named := !im.opts.strip && im.exported(im.link.globals[im.opts.entry].def)
		if got := machoImageBase + binary.LittleEndian.Uint64(raw[8:]); got != im.entry || named && defined[im.opts.entry] != got {
			t.Errorf("the program starts at %#x, and %s is at %#x", got, im.opts.entry, defined[im.opts.entry])
		}
	}

	// The indirect symbols: each stub's is the symbol that its entry of
	// the table is set to.
	indirect := func(i uint32) uint32 {
		return binary.LittleEndian.Uint32(p.data[d.Indirectsymoff+4*i:])
	}
	var count uint32
	for i, s := range f.Sections {
		reserve1, reserve2 := p.reserved(i)
		kind := s.Flags & machoSecTypeMask
		if kind != machoSecSymbolStubs && kind != machoSecNonLazyPointers && kind != machoSecTLVPointers {
			continue
		}
		size := uint64(macPtrLen)
		if kind == machoSecSymbolStubs {
			size = macStubLen
			if reserve2 != macStubLen {
				t.Errorf("section %s says that a stub is of %d bytes", s.Name, reserve2)
			}
		}
		n := uint32(s.Size / size)
		if reserve1 != count {
			t.Errorf("section %s: its indirect symbols begin at %d, want %d", s.Name, reserve1, count)
		}
		for i := uint32(0); i < n; i++ {
			slot := s.Addr + uint64(i)*size
			if kind == machoSecSymbolStubs {
				slot = p.stubSlot(t, slot)
			}
			fx := p.fixups[slot]
			switch sym := indirect(reserve1 + i); {
			case sym&machoIndirectLocal != 0:
				if fx.bind {
					t.Errorf("section %s, entry %d: for no symbol of a library, and dyld sets %v", s.Name, i, fx)
				}
			case int(sym) >= len(syms) || syms[sym].Name != fx.name || !fx.bind:
				t.Errorf("section %s, entry %d: symbol %d, and dyld sets %v", s.Name, i, sym, fx)
			}
		}
		count += n
	}
	if count != d.Nindirectsyms {
		t.Errorf("%d indirect symbols, and the tables have %d entries", d.Nindirectsyms, count)
	}

	// The starts of the functions: each is code, in rising order, and
	// where a symbol is unless the symbols were taken away.
	w := p.edit[machoLCFunctionStarts]
	rest := p.data[w[0] : w[0]+w[1]]
	addr, n := p.base, 0
	for len(rest) > 0 {
		var delta uint64
		if delta, rest = readULEB(t, rest); delta == 0 {
			break
		}
		addr += delta
		n++
		sec := im.sectionAt(addr)
		if sec == nil || sec.flags&machoSecCode != machoSecCode {
			t.Errorf("a function is said to start at %#x, which is no code", addr)
		} else if !im.opts.strip && !im.opts.discardAll && !addrs[addr] {
			t.Errorf("a function is said to start at %#x, where no symbol is", addr)
		}
	}
	if n == 0 {
		t.Error("the program says of no function where it starts")
	}
}

// checkMacSignature reads the signature and takes the digests again.
func checkMacSignature(t *testing.T, im *macImage, p *macProgram) {
	t.Helper()
	w, ok := p.edit[machoLCCodeSignature]
	if !ok {
		t.Fatal("the program has no signature")
	}
	if uint64(w[0])+uint64(w[1]) != uint64(len(p.data)) {
		t.Errorf("the signature ends at %#x and the file at %#x", w[0]+w[1], len(p.data))
	}
	sig := p.data[w[0]:]
	be := func(at int) uint32 { return binary.BigEndian.Uint32(sig[at:]) }
	if be(0) != machoSigSuperBlob || be(4) != w[1] || be(8) != 1 || be(12) != 0 || be(16) != 20 {
		t.Fatalf("the signature begins %x", sig[:20])
	}
	dir := sig[20:]
	bd := func(at int) uint32 { return binary.BigEndian.Uint32(dir[at:]) }
	if bd(0) != machoSigCodeDirectory || int(bd(4)) != len(dir) || bd(8) != machoSigVersion {
		t.Fatalf("the code directory begins %x", dir[:12])
	}
	if flags := bd(12); flags != machoSigAdhoc|machoSigLinkerSigned {
		t.Errorf("the flags of the signature are %#x, want ad hoc and signed by the linker", flags)
	}
	hashAt, identAt, special, pages, limit := bd(16), bd(20), bd(24), bd(28), bd(32)
	if special != 0 || limit != w[0] || dir[36] != sha256.Size || dir[37] != machoSigSHA256 || dir[39] != machoSigPageBits {
		t.Errorf("the code directory: %d special digests, %#x bytes covered (want %#x), digest %d of %d bytes, pages of 2^%d",
			special, limit, w[0], dir[37], dir[36], dir[39])
	}
	ident := dir[identAt:]
	if got := string(ident[:bytes.IndexByte(ident, 0)]); got != filepath.Base(im.opts.output) {
		t.Errorf("the signature names the program %q, want %q", got, filepath.Base(im.opts.output))
	}
	text := p.segs[p.text]
	var what uint64
	if im.opts.kind == macProgramFile {
		what = machoSigMainBinary
	}
	if base, size, flags := binary.BigEndian.Uint64(dir[64:]), binary.BigEndian.Uint64(dir[72:]), binary.BigEndian.Uint64(dir[80:]); base != text.Offset || size != text.Filesz || flags != what {
		t.Errorf("the signature says of __TEXT: at %#x, %#x bytes, flags %#x", base, size, flags)
	}
	if want := (limit + 4095) / 4096; pages != want {
		t.Fatalf("%d digests for %d pages", pages, want)
	}
	for i := uint32(0); i < pages; i++ {
		sum := sha256.Sum256(p.data[i*4096 : min((i+1)*4096, limit)])
		if !bytes.Equal(sum[:], dir[hashAt+i*sha256.Size:][:sha256.Size]) {
			t.Errorf("the digest of page %d is not the one of the page", i)
		}
	}
}

// ── what LLVM's tools say of the same program ────────────────────────────────

// dyldInfoLines is what llvm-objdump reads of the words that dyld sets in the
// program at path: for each the section and what it is set to, without the
// addresses, sorted. What only one of two linkers does is left out: a
// reference to a weak definition of the program itself, which LLVM's linker
// lets dyld resolve among all libraries, and its list of constructors, which
// it writes without addresses.
func dyldInfoLines(t *testing.T, path string) []string {
	t.Helper()
	out, err := exec.Command(llvmTool(t, "llvm-objdump"), "--macho", "--dyld-info", path).CombinedOutput()
	if err != nil {
		t.Fatalf("llvm-objdump --dyld-info %s: %v\n%s", path, err, out)
	}
	var lines []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 || !strings.HasPrefix(f[2], "0x") {
			continue
		}
		switch {
		case f[1] == "__mod_init_func" || f[1] == "__init_offsets":
		case f[4] == "rebase":
			lines = append(lines, f[0]+","+f[1]+" an address of the program")
		case len(f) >= 8 && f[6] != "weak":
			lines = append(lines, fmt.Sprintf("%s,%s %s of %s + %s", f[0], f[1], f[7], f[6], f[5]))
		}
	}
	sort.Strings(lines)
	return lines
}

// programSymbolLines is what llvm-nm says of the symbols of the program at
// path, without their addresses.
func programSymbolLines(t *testing.T, path string) []string {
	t.Helper()
	out, err := exec.Command(llvmTool(t, "llvm-nm"), "-m", path).CombinedOutput()
	if err != nil {
		t.Fatalf("llvm-nm -m %s: %v\n%s", path, err, out)
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		// dyld_stub_binder is what a stub of the old kind called;
		// LLVM's linker names it in every program, and nothing uses it.
		if at := strings.Index(line, "("); at >= 0 && !strings.Contains(line, " dyld_stub_binder ") {
			lines = append(lines, line[at:])
		}
	}
	sort.Strings(lines)
	return lines
}

// llvmReads has tools of LLVM read the file at path: each must take it without
// an error or a warning.
func llvmReads(t *testing.T, path string, tools ...[]string) {
	t.Helper()
	for _, tool := range tools {
		if out, err := exec.Command(llvmTool(t, tool[0]), append(tool[1:], path)...).CombinedOutput(); err != nil ||
			bytes.Contains(out, []byte("error:")) || bytes.Contains(out, []byte("warning:")) {
			t.Errorf("%s: %v\n%s", strings.Join(tool, " "), err, firstLines(string(out), 12))
		}
	}
}

// linkedPrograms are the programs that the tests link on Linux: what each is
// made of, compiled into dir.
func linkedPrograms(t *testing.T, dir string) map[string][]string {
	t.Helper()
	gaston := abiGastonMachO(t)
	made := map[string]bool{}
	one := func(cc abiCC, src string) string {
		obj := filepath.Join(dir, strings.ReplaceAll(src, "/", "_")+"-"+cc.name+".o")
		if made[obj] {
			return obj
		}
		if err := cc.compile(src, obj); err != nil {
			t.Fatal(err)
		}
		made[obj] = true
		return obj
	}
	programs := map[string][]string{
		"hello": {one(gaston, "testdata/mac/hello.c")},
	}
	for _, opt := range []string{"-O0", "-O2", featuresByGaston} {
		sub := filepath.Join(dir, "features"+opt)
		if err := os.Mkdir(sub, 0o777); err != nil {
			t.Fatal(err)
		}
		programs["features"+opt] = featureObjects(t, sub, opt)
	}
	// Programs of two files, one of gaston and one of clang, with the
	// helper that prints for them.
	clang := abiClangMachO("-O2", "GASTON")
	for _, name := range []string{"struct", "va", "hfa"} {
		programs["interop-"+name] = []string{one(abiClangMachO("-O0"), "testdata/abi/io.c"),
			one(gaston, "testdata/abi/"+name+"_caller.c"), one(clang, "testdata/abi/"+name+"_callee.c")}
	}
	// Thread-local variables (GAST-150), of gaston alone and shared with
	// clang's code in both directions.
	// So are constructors, destructors, sections of the program's own and
	// weak references (GAST-151).
	// And what a program has at run time without having written it
	// (GAST-152).
	for name, srcs := range map[string][]string{"threads": macThreadSources, "attrs": macAttrSources, "runtime": macRuntimeSources} {
		for suffix, ccs := range map[string][2]abiCC{"": {gaston, gaston}, "-clang-other": {gaston, clang}, "-clang-main": {clang, gaston}} {
			programs[name+suffix] = []string{one(ccs[0], srcs[0]), one(ccs[1], srcs[1])}
		}
	}
	return programs
}

// TestMacOSLinkPrograms links programs for macOS on any host, and checks
// each: by the checker of the tests, by LLVM's tools, and against LLVM's
// linker.
func TestMacOSLinkPrograms(t *testing.T) {
	llvmTool(t, "clang")
	dir := t.TempDir()
	programs := linkedPrograms(t, dir)
	names := make([]string, 0, len(programs))
	for name := range programs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		files := programs[name]
		t.Run(name, func(t *testing.T) {
			im, data := linkForTest(t, macLinkOptions{output: filepath.Join(dir, name+".prog")}, files...)
			checkMacProgram(t, im, data)
			prog := filepath.Join(dir, name+".prog")
			if err := os.WriteFile(prog, data, 0o777); err != nil {
				t.Fatal(err)
			}
			// The same link again is the same file.
			if _, again := linkForTest(t, macLinkOptions{output: prog}, files...); !bytes.Equal(again, data) {
				t.Error("the same link, a second time, gives another file")
			}

			// LLVM's tools read it, and LLVM's linker makes of the
			// same files a program with the same symbols of the same
			// libraries.
			llvmReads(t, prog, []string{"llvm-otool", "-l"}, []string{"llvm-objdump", "--macho", "--chained-fixups"},
				[]string{"llvm-objdump", "--macho", "--exports-trie"}, []string{"llvm-objdump", "--macho", "--function-starts"},
				[]string{"llvm-objdump", "--macho", "--indirect-symbols"}, []string{"llvm-objdump", "--macho", "-d"})
			ref := prog + ".lld"
			macLD(t, append([]string{"-syslibroot", macLinkSDK, "-fixup_chains", "-lSystem", "-o", ref}, files...)...)
			sameLines(t, "the words that dyld sets (gaston's linker, LLVM's)", dyldInfoLines(t, prog), dyldInfoLines(t, ref))
			sameLines(t, "the symbols (gaston's linker, LLVM's)", programSymbolLines(t, prog), programSymbolLines(t, ref))
		})
	}
}

// firstLines is the first n lines of s.
func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[:min(n, len(lines))], "\n")
}

// macKeptProgram is the digest of the program that the linker makes of the
// object files that Apple's clang wrote and the repository keeps
// (testdata/mac/ld/apple): nothing of a host is in it, so it is the same on
// every host, which is what the test says. It changes when the linker lays a
// program out in another way; the test prints the new one.
const macKeptProgram = "4062d3945d6ef582b89a726dfc935b1217e477575e48efc838329dec1246e0a0"

// TestMacOSLinkSameBytes: the same inputs give the same program, whatever
// host the linker runs on.
func TestMacOSLinkSameBytes(t *testing.T) {
	im, data := linkForTest(t, macLinkOptions{output: "kept"},
		appleInputs+"/clang-O1/ar_main.o", appleInputs+"/clang-O1/ar.a", appleInputs+"/lib_outer.o", appleInputs+"/lib_inner.o")
	checkMacProgram(t, im, data)
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != macKeptProgram {
		t.Errorf("the program has the digest %s, want %s", got, macKeptProgram)
	}
}

// TestMacOSLinkOptions: what the options of a link change in the program.
func TestMacOSLinkOptions(t *testing.T) {
	llvmTool(t, "clang")
	dir := t.TempDir()
	files := featureObjects(t, dir, "-O1")
	base := func() macLinkOptions { return macLinkOptions{output: filepath.Join(dir, "prog")} }
	symbols := func(data []byte) (local, defined, undefined []string) {
		p := readMacProgram(t, data)
		syms, err := machoSymtab(p.file, data)
		if err != nil {
			t.Fatal(err)
		}
		d := p.file.Dysymtab
		for i, s := range syms {
			switch {
			case uint32(i) >= d.Iundefsym:
				undefined = append(undefined, s.Name)
			case uint32(i) >= d.Iextdefsym:
				defined = append(defined, s.Name)
			default:
				local = append(local, s.Name)
			}
		}
		return
	}
	im, plain := linkForTest(t, base(), files...)
	checkMacProgram(t, im, plain)
	local, defined, undefined := symbols(plain)
	if !slices.Contains(local, "_at_exit") || !slices.Contains(local, "_other_hidden") || !slices.Contains(defined, "_main") ||
		slices.Contains(defined, "_other_hidden") || !slices.Contains(undefined, "_printf") {
		t.Errorf("the symbols are %v, %v and %v", local, defined, undefined)
	}
	for _, name := range append(local, defined...) {
		if macPrivateLabel(name) {
			t.Errorf("the program has the symbol %s, which is a label of the compiler", name)
		}
	}

	t.Run("x", func(t *testing.T) {
		opts := base()
		opts.discardAll = true
		im, data := linkForTest(t, opts, files...)
		checkMacProgram(t, im, data)
		l, d, u := symbols(data)
		if len(l) != 0 || !slices.Equal(d, defined) || !slices.Equal(u, undefined) {
			t.Errorf("with -x the symbols are %v, %v and %v", l, d, u)
		}
	})
	t.Run("s", func(t *testing.T) {
		opts := base()
		opts.strip = true
		im, data := linkForTest(t, opts, files...)
		checkMacProgram(t, im, data)
		l, d, u := symbols(data)
		if len(l) != 0 || !slices.Equal(d, []string{"__mh_execute_header"}) || !slices.Equal(u, undefined) {
			t.Errorf("with -s the symbols are %v, %v and %v", l, d, u)
		}
	})
	t.Run("no signature", func(t *testing.T) {
		opts := base()
		opts.noSignature = true
		im, data := linkForTest(t, opts, files...)
		p := checkMacProgram(t, im, data)
		if _, ok := p.edit[machoLCCodeSignature]; ok {
			t.Error("with -no_adhoc_codesign the program has a signature")
		}
	})
	t.Run("no table for the unwinder", func(t *testing.T) {
		im, data := linkForTest(t, base(), files...)
		if p := checkMacProgram(t, im, data); p.file.Section(machoUnwindInfo.name) == nil {
			t.Fatal("the program has no __unwind_info to leave out")
		}
		opts := base()
		opts.noUnwind = true
		im, data = linkForTest(t, opts, files...)
		if p := checkMacProgram(t, im, data); p.file.Section(machoUnwindInfo.name) != nil {
			t.Error("with -no_compact_unwind the program has __unwind_info")
		}
	})
	t.Run("entry", func(t *testing.T) {
		opts := base()
		opts.entry = "_other_add"
		im, data := linkForTest(t, opts, files...)
		checkMacProgram(t, im, data)
	})
	t.Run("load commands", func(t *testing.T) {
		opts := base()
		opts.rpaths, opts.stackSize, opts.headerPad = []string{"@loader_path/../lib", "/opt/lib"}, 0x800000, 0x400
		opts.minOS, opts.sdk = osVersion{14, 2, 0}, osVersion{15, 5, 0}
		im, data := linkForTest(t, opts, files...)
		p := checkMacProgram(t, im, data)
		var rpaths []string
		for _, l := range p.file.Loads {
			raw := l.Raw()
			switch binary.LittleEndian.Uint32(raw) {
			case machoLCRpath:
				path := raw[binary.LittleEndian.Uint32(raw[8:]):]
				rpaths = append(rpaths, string(path[:bytes.IndexByte(path, 0)]))
			case machoLCMain:
				if got := binary.LittleEndian.Uint64(raw[16:]); got != 0x800000 {
					t.Errorf("the stack is of %#x bytes, want 0x800000", got)
				}
			case machoLCBuildVersion:
				if platform, min, sdk := binary.LittleEndian.Uint32(raw[8:]), binary.LittleEndian.Uint32(raw[12:]), binary.LittleEndian.Uint32(raw[16:]); platform != machoPlatformMacOS || min != 0xe0200 || sdk != 0xf0500 {
					t.Errorf("the program is for platform %d, system %#x, SDK %#x", platform, min, sdk)
				}
			}
		}
		if !slices.Equal(rpaths, opts.rpaths) {
			t.Errorf("the program looks for libraries in %v, want %v", rpaths, opts.rpaths)
		}
		// The room after the load commands.
		text := p.file.Section("__text")
		if room := uint64(text.Offset) - (machoHeaderLen + uint64(p.file.Cmdsz)); room < 0x400 {
			t.Errorf("%#x bytes are free after the load commands, want 0x400", room)
		}
	})
	t.Run("a library", func(t *testing.T) {
		// Two libraries of the program's own build, the first linked
		// weakly: the program names both, the first as one that it
		// runs without, and what it has of that one may be missing.
		outer, inner := testDylibs(t, dir)
		main := filepath.Join(dir, "uses.o")
		src := filepath.Join(dir, "uses.c")
		os.WriteFile(src, []byte("extern int lib_fn(void), inner_fn(void); extern int lib_var;\n"+
			"int *at = &lib_var; int main(void) { return lib_fn() + inner_fn() + *at; }\n"), 0o666)
		clangMachO(t, src, main)
		opts := base()
		opts.noSystem = true
		opts.inputs = []macInput{{file: main}, {file: inner, weak: true}, {file: outer}}
		im, data := linkForTest(t, opts)
		p := checkMacProgram(t, im, data)
		if len(p.libs) != 2 {
			t.Fatalf("the program names %v", p.libs)
		}
		var weak []string
		for _, l := range p.file.Loads {
			raw := l.Raw()
			if binary.LittleEndian.Uint32(raw) == machoLCLoadWeakDylib {
				name := raw[binary.LittleEndian.Uint32(raw[8:]):]
				weak = append(weak, string(name[:bytes.IndexByte(name, 0)]))
			}
		}
		if len(weak) != 1 || weak[0] != p.libs[0] {
			t.Errorf("the libraries that the program runs without are %v, want %v", weak, p.libs[:1])
		}
		seen := map[string]string{}
		for _, fx := range p.fixups {
			if fx.bind {
				seen[fx.name] = fmt.Sprintf("library %d, weak %v", fx.ordinal, fx.weak)
			}
		}
		want := map[string]string{"_inner_fn": "library 1, weak true", "_lib_fn": "library 2, weak false", "_lib_var": "library 2, weak false"}
		for name, w := range want {
			if seen[name] != w {
				t.Errorf("%s: %s, want %s", name, seen[name], w)
			}
		}
	})
}

// TestMacOSLinkErrors: what the linker cannot make a program of, and what it
// says.
func TestMacOSLinkErrors(t *testing.T) {
	llvmTool(t, "clang")
	dir := t.TempDir()
	obj := func(name, src string, args ...string) string {
		path := filepath.Join(dir, name+".c")
		if strings.HasSuffix(name, ".s") {
			path = filepath.Join(dir, name)
		}
		if err := os.WriteFile(path, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, name+".o")
		clangMachO(t, path, out, args...)
		return out
	}
	for _, tt := range []struct {
		name  string
		files []string
		opts  macLinkOptions
		want  string
	}{
		{"no main", []string{obj("nomain", "int f(void) { return 1; }\n")}, macLinkOptions{},
			"'_main' is where the program starts"},
		{"main is data", []string{obj("data", "int main = 3;\n")}, macLinkOptions{},
			"'_main', where the program starts, is not code"},
		{"undefined", []string{obj("undef", "int nowhere(void); int main(void) { return nowhere(); }\n")}, macLinkOptions{},
			"undefined symbols:\n  '_nowhere'"},
		{"address in code", []string{obj("intext.s", ".text\n.globl _main\n_main: ret\n.quad _main\n")}, macLinkOptions{},
			"section __TEXT,__text holds an address"},
		{"direct reference to a library", []string{obj("direct.s", ".text\n.globl _main\n_main: adrp x0, _environ@PAGE\n add x0, x0, _environ@PAGEOFF\n ret\n")},
			macLinkOptions{}, "ARM64_RELOC_PAGE21 to '_environ', which is in a library (/usr/lib/libSystem.B.dylib)"},
		{"odd address", []string{obj("odd", "extern int environ; struct __attribute__((packed)) { char c; int *p; } s = { 1, &environ };\nint main(void) { return s.c; }\n")},
			macLinkOptions{}, "is not at a multiple of 4 bytes"},
		{"linker's section", []string{obj("got.s", ".text\n.globl _main\n_main: bl _puts\n ret\n.section __TEXT,__stubs\n.long 0\n")}, macLinkOptions{},
			"section __TEXT,__stubs is the linker's to make"},
		{"no such section", []string{obj("bounds", "extern char start __asm(\"section$start$__DATA$__none\");\nint main(void) { return start; }\n")},
			macLinkOptions{}, "the program has no section __DATA,__none"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := tt.opts
			for _, f := range tt.files {
				opts.inputs = append(opts.inputs, macInput{file: f})
			}
			opts.sysroot, opts.output = macLinkSDK, filepath.Join(dir, "prog")
			_, err := macLinkProgram(opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the error is %v, want one with %q", err, tt.want)
			}
		})
	}
}

// macCommandIn returns a function that runs gaston in dir with arguments
// after those that say the target and the SDK of the tests.
func macCommandIn(t *testing.T, dir string) func(args ...string) ran {
	t.Helper()
	return macCommandFor(t, dir, macTarget, macLinkSDKPath(t))
}

// macLinkSDKPath is the SDK of the tests for the programs that the linker
// writes, by its whole path.
func macLinkSDKPath(t *testing.T) string {
	t.Helper()
	sdk, err := filepath.Abs(macLinkSDK)
	if err != nil {
		t.Fatal(err)
	}
	return sdk
}

// macCommandFor is macCommandIn for a target and an SDK.
func macCommandFor(t *testing.T, dir, target, sdk string) func(args ...string) ran {
	t.Helper()
	bin := driverBin(t)
	return func(args ...string) ran {
		return runIn(t, dir, bin, append([]string{target, "-nostdinc", "-isysroot", sdk}, args...)...)
	}
}

// ranClean is the end of the test unless the command succeeded and had
// nothing to say.
func ranClean(t *testing.T, r ran) {
	t.Helper()
	if r.status != 0 || r.stderr != "" {
		t.Fatalf("status %d\n%s", r.status, r.stderr)
	}
}

// changedCopy writes a copy of the file from to the file to in which the
// first byte of text is another. It is a new file: the system remembers
// what it knew of a file that it ran.
func changedCopy(t *testing.T, from, to, text string) string {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.Index(b, []byte(text))
	if at < 0 {
		t.Fatalf("%s does not have its string", filepath.Base(from))
	}
	b[at] ^= 1
	if err := os.WriteFile(to, b, 0o777); err != nil {
		t.Fatal(err)
	}
	return to
}

// TestMacOSLinkCommand: the command links a program for macOS: from sources,
// from object files, and with the options of the linker of a Mac.
func TestMacOSLinkCommand(t *testing.T) {
	bin := driverBin(t)
	sdk, err := filepath.Abs(macLinkSDK)
	if err != nil {
		t.Fatal(err)
	}
	hello, err := filepath.Abs("testdata/mac/hello.c")
	if err != nil {
		t.Fatal(err)
	}
	dir := tree(t, map[string]string{
		"one.c": "int two(int);\nint main(void) { return two(40); }\n",
		"two.c": "int two(int x) { return x + 2; }\n",
		"lib.c": "int printf(const char *, ...);\nint main(void) { printf(\"x\\n\"); return 0; }\n",
	})
	run := macCommandIn(t, dir)
	read := func(name string) *macProgram {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		info, _ := os.Stat(filepath.Join(dir, name))
		if info.Mode()&0o111 == 0 {
			t.Errorf("%s is not executable: %v", name, info.Mode())
		}
		return readMacProgram(t, data)
	}
	ok := func(r ran) { t.Helper(); ranClean(t, r) }

	// A source, to a program, in one command; and a.out where no name is
	// given.
	ok(run(hello, "-o", "hello"))
	if p := read("hello"); !slices.Equal(p.libs, []string{"/usr/lib/libSystem.B.dylib"}) {
		t.Errorf("hello names the libraries %v", p.libs)
	}
	ok(run("one.c", "two.c"))
	read("a.out")
	// Object files, and gaston's own way of asking for a link.
	ok(run("-c", "one.c", "two.c"))
	ok(run("one.o", "two.o", "-o", "objs"))
	ok(run("-link", "one.o", "two.o", "-o", "linked"))
	// The two differ in the name that the signature gives the program,
	// which is where the UUID comes from too, and in nothing else.
	if a, b := read("objs"), read("linked"); len(a.data)-len("objs") != len(b.data)-len("linked") || len(a.fixups) != len(b.fixups) {
		t.Errorf("the two links of the same object files are of %d and %d bytes", len(a.data), len(b.data))
	}
	// An archive that gaston made, and -L and -l.
	ok(run("-ar", "two.o", "-o", "libtwo.a"))
	ok(run("one.o", "-L.", "-ltwo", "-o", "archived"))
	read("archived")

	// The options of the linker of a Mac.
	ok(run("lib.c", "-o", "opts", "-Wl,-dead_strip", "-Wl,-rpath,@loader_path/lib", "-Wl,-x", "-framework", "Tiny",
		"-F"+filepath.Join(filepath.Dir(sdk), "sdk/System/Library/Frameworks"), "-Wl,-headerpad_max_install_names"))
	if p := read("opts"); !slices.Equal(p.libs, []string{"/System/Library/Frameworks/Tiny.framework/Versions/A/Tiny", "/usr/lib/libSystem.B.dylib"}) {
		t.Errorf("the program names the libraries %v", p.libs)
	}
	ok(run("lib.c", "-o", "nostd", "-nostdlib", "-lSystem"))
	ok(run("lib.c", "-o", "lookup", "-nostdlib", "-Wl,-undefined,dynamic_lookup"))
	if p := read("lookup"); len(p.libs) != 0 {
		t.Errorf("with -nostdlib the program names the libraries %v", p.libs)
	}

	for _, tt := range []struct{ args, want string }{
		{"lib.c -nostdlib", "undefined symbols:\n  '_printf' (referenced by lib.c)"},
		{"one.c", "undefined symbols:\n  '_two' (referenced by one.c)"},
		{"two.c", "'_main' is where the program starts"},
		{"lib.c -Wl,--gc-sections", "linker option '--gc-sections': it is one of the linkers for Linux"},
		{"lib.c -Wl,-frob", "linker option '-frob': not one that gaston's linker for macOS knows"},
		{"lib.c -r", "-r: an object file is not made from others for macOS"},
		{"lib.c -Wl,-no_pie", "a program for arm64 macOS is always position independent"},
		{"lib.c -Wl,-undefined,suppress", "'-undefined suppress': only with -flat_namespace"},
		{"lib.c -Wl,-undefined,frob", "'-undefined frob': the value is error, dynamic_lookup"},
		{"lib.c -lnone", "library not found for -lnone"},
		{"lib.c -framework None", "framework not found for -framework None"},
		{"lib.c -Wl,-rpath", "linker option '-rpath' needs a value"},
		{"lib.c -Wl,-platform_version,macos,12.0,13.0", "macOS 12"},
	} {
		r := run(append(strings.Fields(tt.args), "-o", "bad")...)
		if r.status != 1 || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("%s: status %d and %q, want an error with %q", tt.args, r.status, r.stderr, tt.want)
		}
		if fileExists(filepath.Join(dir, "bad")) {
			t.Errorf("%s: a program was written", tt.args)
			os.Remove(filepath.Join(dir, "bad"))
		}
	}

	// Without an SDK there is no C library to name, and the message says
	// what is missing.
	if !checkMac() {
		r := runIn(t, dir, bin, macTarget, "-nostdinc", "lib.c", "-o", "bad")
		if r.status != 1 || !strings.Contains(r.stderr, "library not found for -lSystem") || !strings.Contains(r.stderr, "SDK") {
			t.Errorf("without an SDK: status %d and %q", r.status, r.stderr)
		}
	}
	// An option of the linker of a Mac is one for macOS only.
	if r := runIn(t, dir, bin, "lib.c", "-framework", "Tiny"); r.status != 1 || !strings.Contains(r.stderr, "only with the target for macOS") {
		t.Errorf("-framework for Linux: status %d and %q", r.status, r.stderr)
	}
}

// ── on a Mac ─────────────────────────────────────────────────────────────────

// gastonLinks links objs into prog with gaston's linker and the SDK of the
// Mac. Nothing of Apple's takes part.
func gastonLinks(t *testing.T, prog string, args ...string) {
	t.Helper()
	out, err := exec.Command(driverBin(t), append([]string{macTarget, "-o", prog}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("gaston links: %v\n%s", err, out)
	}
	if len(out) > 0 {
		t.Errorf("gaston links, and says:\n%s", out)
	}
}

// runProgram runs prog and returns what it prints.
func runProgram(t *testing.T, prog string, args ...string) string {
	t.Helper()
	cmd := exec.Command(prog, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v\nstdout: %s\nstderr: %s", filepath.Base(prog), err, out, stderr.String())
	}
	return string(out)
}

// runOnMacLinked is runOnMac with gaston's linker where that has the cc of
// the Mac.
func runOnMacLinked(t *testing.T, srcs []string, ccs []abiCC) string {
	t.Helper()
	dir, objs := machoObjects(t, srcs, ccs)
	prog := filepath.Join(dir, "prog")
	gastonLinks(t, prog, objs...)
	return runProgram(t, prog)
}

// appleReads has the tools of the Mac read the program: each must take it
// without a word of complaint. It returns what each printed.
func appleReads(t *testing.T, prog string) map[string]string {
	t.Helper()
	said := map[string]string{}
	for _, tool := range [][]string{{"otool", "-l"}, {"otool", "-tv"}, {"nm", "-m"}, {"size", "-m"}, {"dyld_info", "-fixups"},
		{"dyld_info", "-exports"}, {"dyld_info", "-segments"}, {"codesign", "--verify", "--verbose=4"}, {"codesign", "-dvvv"}} {
		name := strings.Join(tool, " ")
		r := runIn(t, filepath.Dir(prog), tool[0], append(tool[1:], prog)...)
		// codesign says what it has to say on the standard error.
		if r.status != 0 || tool[0] != "codesign" && r.stderr != "" {
			t.Errorf("%s: status %d\n%s%s", name, r.status, r.stdout, r.stderr)
		}
		said[name] = r.stdout + r.stderr
	}
	return said
}

// TestMacOSLinkRuns is M2 of GAST-144: gaston compiles and links a program
// with no tool of Apple's, and it runs. Apple's tools read it and take its
// signature, and the signature is one that the system checks.
func TestMacOSLinkRuns(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello")
	gastonLinks(t, hello, "testdata/mac/hello.c")
	if got, want := runProgram(t, hello), "hello\nhello from gaston on macOS: 42 1.5 alone\n"; got != want {
		t.Errorf("the program prints %q, want %q", got, want)
	}
	if got, want := runProgram(t, hello, "more"), "hello\nhello from gaston on macOS: 42 1.5 with arguments\n"; got != want {
		t.Errorf("with an argument the program prints %q, want %q", got, want)
	}
	said := appleReads(t, hello)
	for _, name := range []string{"otool -l", "nm -m", "dyld_info -fixups", "dyld_info -exports", "codesign -dvvv"} {
		t.Logf("%s:\n%s", name, said[name])
	}
	for _, want := range []string{"adhoc", "linker-signed", "Identifier=hello"} {
		if !strings.Contains(said["codesign -dvvv"], want) {
			t.Errorf("codesign -dvvv does not say %q", want)
		}
	}
	for _, want := range []string{"_printf", "_puts"} {
		if !strings.Contains(said["dyld_info -fixups"], want) {
			t.Errorf("dyld_info -fixups does not name %s", want)
		}
	}

	// The headers and the libraries of the SDK, in one command: the
	// program of TestMacOSResolveSDK, which the cc of the Mac links too.
	uses, ref := filepath.Join(dir, "uses"), filepath.Join(dir, "uses-cc")
	// -lm and -lpthread, which a build for Linux needs and gives here too:
	// in the SDK they are other names of libSystem.
	gastonLinks(t, uses, "testdata/mac/ld/sdk_uses.c", "-lm", "-lpthread", "-lc")
	if out, err := exec.Command("cc", "-o", ref, "testdata/mac/ld/sdk_uses.c").CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	if got, want := runProgram(t, uses), runProgram(t, ref); got != want || !strings.HasPrefix(got, "ok ") {
		t.Errorf("the program prints %q, and linked by cc %q", got, want)
	}
	appleReads(t, uses)

	// What the system makes of the signature, beside the same program
	// linked by the cc of the Mac: with one byte of a string changed, and
	// with no signature at all. Whether such a program runs is the
	// system's to say, and it does not say the same everywhere, so what is
	// asked is that it says of gaston's program what it says of cc's.
	ccHello := filepath.Join(dir, "hello-cc")
	if out, err := exec.Command("cc", "-o", ccHello, "testdata/mac/hello.c").CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	if r := runIn(t, dir, "csrutil", "status"); r.status == 0 {
		t.Logf("csrutil status: %s", strings.TrimSpace(r.stdout))
	}
	data, err := os.ReadFile(hello)
	if err != nil {
		t.Fatal(err)
	}
	tries := func(prog string) (bool, string) {
		out, err := exec.Command(prog).CombinedOutput()
		if err != nil {
			return false, fmt.Sprintf("does not run: %v", err)
		}
		return true, fmt.Sprintf("runs, and prints %q", out)
	}
	same := func(what, ours, theirs string) {
		t.Helper()
		ran, said := tries(ours)
		ccRan, ccSaid := tries(theirs)
		t.Logf("%s: linked by gaston the program %s; linked by cc it %s", what, said, ccSaid)
		if ran != ccRan {
			t.Errorf("%s: the system does not treat gaston's program as it treats cc's", what)
			for _, prog := range []string{ours, theirs} {
				r := runIn(t, dir, "codesign", "-dvvvvvv", prog)
				t.Logf("codesign -dvvvvvv %s:\n%s%s", filepath.Base(prog), r.stdout, r.stderr)
			}
		}
	}
	bad := changedCopy(t, hello, filepath.Join(dir, "changed"), "hello from")
	ccBad := changedCopy(t, ccHello, filepath.Join(dir, "changed-cc"), "hello from")
	same("with a byte changed", bad, ccBad)
	for _, prog := range []string{bad, ccBad} {
		if r := runIn(t, dir, "codesign", "--verify", prog); r.status == 0 {
			t.Errorf("codesign takes the signature of %s, which has a byte changed", filepath.Base(prog))
		}
	}
	bare, ccBare := filepath.Join(dir, "unsigned"), filepath.Join(dir, "unsigned-cc")
	gastonLinks(t, bare, "testdata/mac/hello.c", "-Wl,-no_adhoc_codesign")
	if out, err := exec.Command("cc", "-Wl,-no_adhoc_codesign", "-o", ccBare, "testdata/mac/hello.c").CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	same("with no signature", bare, ccBare)
	for _, prog := range []string{bare, ccBare} {
		if r := runIn(t, dir, "codesign", "--verify", prog); r.status == 0 {
			t.Errorf("codesign finds a signature in %s", filepath.Base(prog))
		}
	}

	// A signature can ask to be held to: the flags "hard", "kill" and
	// "enforcement" of the code directory tell the system to stop the
	// program when a page is not the one that was signed, whatever the
	// system does otherwise. Nothing signs the directory of an ad hoc
	// signature, so the test sets them in a copy; the digests stay the
	// linker's. That copy must run, and the same copy with a byte changed
	// must not: that is what shows that the system reads the digests.
	strict, ccStrict := strictSignature(t, hello, filepath.Join(dir, "strict")), strictSignature(t, ccHello, filepath.Join(dir, "strict-cc"))
	same("held to its signature", strict, ccStrict)
	for _, prog := range []string{strict, ccStrict} {
		r := runIn(t, dir, "codesign", "-dvvv", prog)
		for _, l := range strings.Split(r.stdout+r.stderr, "\n") {
			if strings.HasPrefix(l, "CodeDirectory") {
				t.Logf("%s: %s", filepath.Base(prog), l)
			}
		}
		v := runIn(t, dir, "codesign", "--verify", "--verbose=4", prog)
		t.Logf("codesign --verify %s: status %d %s", filepath.Base(prog), v.status, strings.TrimSpace(v.stdout+v.stderr))
	}
	if got, want := runProgram(t, strict), "hello\nhello from gaston on macOS: 42 1.5 alone\n"; got != want {
		t.Errorf("held to its signature the program prints %q, want %q", got, want)
	}
	strictBad := changedCopy(t, strict, filepath.Join(dir, "strict-changed"), "hello from")
	same("held to its signature, with a byte changed", strictBad,
		changedCopy(t, ccStrict, filepath.Join(dir, "strict-changed-cc"), "hello from"))
	// This one is asked of every Mac: the system stops the program, so it
	// reads the digests that gaston's linker wrote.
	if ran, said := tries(strictBad); ran {
		t.Errorf("held to its signature, with a byte changed, the program %s", said)
	}

	// strip changes the file, and signs it again since the linker said
	// that the signature was its own.
	stripped := filepath.Join(dir, "stripped")
	if err := os.WriteFile(stripped, data, 0o777); err != nil {
		t.Fatal(err)
	}
	if r := runIn(t, dir, "strip", stripped); r.status != 0 {
		t.Fatalf("strip: status %d\n%s", r.status, r.stderr)
	} else if r.stderr != "" {
		t.Logf("strip says:\n%s", r.stderr)
	}
	if got := runProgram(t, stripped); !strings.HasPrefix(got, "hello\n") {
		t.Errorf("after strip the program prints %q", got)
	}

	// The options that leave something out.
	for _, opt := range []string{"-s", "-Wl,-x"} {
		prog := filepath.Join(dir, "hello"+strings.TrimLeft(opt, "-Wl,"))
		gastonLinks(t, prog, "testdata/mac/hello.c", opt)
		if got := runProgram(t, prog); !strings.HasPrefix(got, "hello\n") {
			t.Errorf("with %s the program prints %q", opt, got)
		}
		appleReads(t, prog)
	}
}

// strictSignature writes a copy of prog whose signature asks the system to
// hold the program to it: the flags hard, kill and enforcement in the code
// directory. It finds the directory by itself, so that it does the same to a
// program of Apple's linker.
func strictSignature(t *testing.T, prog, to string) string {
	t.Helper()
	data, err := os.ReadFile(prog)
	if err != nil {
		t.Fatal(err)
	}
	le, be := binary.LittleEndian, binary.BigEndian
	if len(data) < 32 || le.Uint32(data) != 0xfeedfacf {
		t.Fatalf("%s is not a Mach-O file of 64 bits", filepath.Base(prog))
	}
	sig := uint32(0)
	for at, n := uint32(32), le.Uint32(data[16:]); n > 0; n-- {
		if le.Uint32(data[at:]) == machoLCCodeSignature {
			sig = le.Uint32(data[at+8:])
		}
		at += le.Uint32(data[at+4:])
	}
	if sig == 0 || be.Uint32(data[sig:]) != machoSigSuperBlob {
		t.Fatalf("%s has no signature", filepath.Base(prog))
	}
	dir := uint32(0)
	for i := uint32(0); i < be.Uint32(data[sig+8:]); i++ {
		if be.Uint32(data[sig+12+8*i:]) == 0 {
			dir = sig + be.Uint32(data[sig+16+8*i:])
		}
	}
	if dir == 0 || be.Uint32(data[dir:]) != machoSigCodeDirectory {
		t.Fatalf("the signature of %s has no code directory", filepath.Base(prog))
	}
	const hard, kill, enforcement = 0x100, 0x200, 0x1000
	be.PutUint32(data[dir+12:], be.Uint32(data[dir+12:])|hard|kill|enforcement)
	if err := os.WriteFile(to, data, 0o777); err != nil {
		t.Fatal(err)
	}
	return to
}

// TestMacOSLinkStrictSignature: what strictSignature does to a program, read
// on any host: one field of the code directory changes, and nothing else.
func TestMacOSLinkStrictSignature(t *testing.T) {
	sdk, err := filepath.Abs(macLinkSDK)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	prog := filepath.Join(dir, "hello")
	gastonLinks(t, prog, "-nostdinc", "-isysroot", sdk, "testdata/mac/hello.c")
	before, err := os.ReadFile(prog)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(strictSignature(t, prog, filepath.Join(dir, "strict")))
	if err != nil {
		t.Fatal(err)
	}
	p := readMacProgram(t, before)
	at := int(p.edit[machoLCCodeSignature][0]) + 20 + 12
	if got, want := binary.BigEndian.Uint32(after[at:]), uint32(machoSigAdhoc|machoSigLinkerSigned|0x1300); got != want {
		t.Errorf("the flags of the signature are %#x, want %#x", got, want)
	}
	copy(after[at:], before[at:at+4])
	if !bytes.Equal(before, after) {
		t.Error("more than the flags of the signature changed")
	}
}

// TestMacOSLinkRunsFeatures: the program of testdata/mac/ld/link_main.c,
// which has one of each thing that a linker has to get right, compiled by
// the clang of the Mac and by gaston: linked by gaston it prints what it
// prints linked by the cc of the Mac, and that is the same for both
// compilers.
func TestMacOSLinkRunsFeatures(t *testing.T) {
	needMac(t)
	printed := map[string]string{}
	for _, opt := range []string{"-O0", "-O2", featuresByGaston} {
		t.Run(opt, func(t *testing.T) {
			dir := t.TempDir()
			files := featureObjects(t, dir, opt)
			ref, prog := filepath.Join(dir, "linked-by-cc"), filepath.Join(dir, "linked-by-gaston")
			if out, err := exec.Command("cc", append([]string{"-o", ref}, files...)...).CombinedOutput(); err != nil {
				t.Fatalf("cc: %v\n%s", err, out)
			}
			gastonLinks(t, prog, files...)
			want := runProgram(t, ref)
			got := runProgram(t, prog)
			printed[opt] = want
			t.Logf("linked by gaston, the program prints:\n%s", got)
			if got != want {
				t.Errorf("not what it prints linked by cc: %s", firstDifference(got, want))
			}
			for _, line := range []string{"constructed 42\n", "threads ", "at exit\n"} {
				if !strings.Contains(got, line) {
					t.Errorf("the program does not print %q", line)
				}
			}
			appleReads(t, prog)
			// The same from the layout: every reference checked.
			opts := macLinkOptions{output: prog, sysroot: macSDKOfHost(t)}
			im, data := linkForTest(t, opts, files...)
			checkMacProgram(t, im, data)
		})
	}
	for opt, got := range printed {
		if want := printed["-O0"]; got != want {
			t.Errorf("compiled with %s the program does not print what it prints with -O0: %s", opt, firstDifference(got, want))
		}
	}
}

// macSDKOfHost is the SDK of the Mac that the tests run on.
func macSDKOfHost(t *testing.T) string {
	t.Helper()
	sdk, err := findMacSDK("")
	if err != nil || sdk.dir == "" {
		t.Fatalf("no SDK: %v (looked at %v)", err, sdk.looked)
	}
	return sdk.dir
}

// TestMacOSLinkRunsInterop is TestMacOSRunInterop with gaston's linker: the
// programs of two files, for every pair of gaston, clang -O0 and clang -O2.
func TestMacOSLinkRunsInterop(t *testing.T) {
	needMac(t)
	ccs := []abiCC{abiClangMachO("-O0", "GASTON"), abiGastonMachO(t), abiClangMachO("-O2", "GASTON")}
	programs := append(macInteropPrograms(), []string{"testdata/mac/libc_caller.c", "testdata/mac/libc_callee.c"})
	for _, srcs := range programs {
		name := strings.TrimSuffix(filepath.Base(srcs[0]), "_caller.c")
		if name == "edge" {
			continue // see TestMacOSRunInterop
		}
		t.Run(name, func(t *testing.T) {
			pairsAgree(t, runOnMacLinked, ccs, srcs)
			// And the program prints the same whoever links it.
			both := []abiCC{ccs[1], ccs[1]}
			if got, want := runOnMacLinked(t, srcs, both), runOnMac(t, srcs, both); got != want {
				t.Errorf("linked by gaston, not what it prints linked by cc: %s", firstDifference(got, want))
			}
		})
	}
}

// TestMacOSLinkRunsRandom is TestMacOSRunRandom with gaston's linker.
func TestMacOSLinkRunsRandom(t *testing.T) {
	needMac(t)
	ccs := []abiCC{abiClangMachO("-O0"), abiGastonMachO(t), abiClangMachO("-O2")}
	checkCallPrograms(t, runOnMacLinked, ccs, callSeeds(12), 12, true)
}

// TestMacOSLinkRunsTypes is TestMacOSRunTypes with gaston's linker.
func TestMacOSLinkRunsTypes(t *testing.T) {
	needMac(t)
	srcs := []string{"testdata/mac/chars.c"}
	want := runOnMac(t, srcs, []abiCC{abiClangMachO("-O0")})
	if got := runOnMacLinked(t, srcs, []abiCC{abiGastonMachO(t)}); got != want {
		t.Errorf("not what clang prints: %s", firstDifference(got, want))
	}
}
