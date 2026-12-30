package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
)

// asmmacho_test.go: the assembler for macOS (GAST-158, asmmacho.go).
//
// The reference is clang, which assembles for macOS on any host. Two kinds of
// clang are met: LLVM's clang 18 on Linux, whose object files gaston's are to
// equal byte for byte, and Apple's on a Mac, which is another version of the
// same assembler; there the object files are compared by what they say
// (macAsmDump), since two versions need not put a table of strings alike.
// What clang 18 makes of each line of the table is kept
// (testdata/mac/asm/objects.txt), so that the table is checked where no clang
// is.
//
// One field is left out of every comparison: the version of the SDK in
// LC_BUILD_VERSION. clang has none to say where there is no SDK, and gaston
// says the oldest system then (macho.go).

// ── reading an object file ──────────────────────────────────────────────────

// macAsmNormal is the object file with the version of the SDK cleared.
func macAsmNormal(obj []byte) []byte {
	out := bytes.Clone(obj)
	if len(out) < 32 || binary.LittleEndian.Uint32(out) != machoMagic64 {
		return out
	}
	off := 32
	for range binary.LittleEndian.Uint32(out[16:]) {
		if off+8 > len(out) {
			break
		}
		cmd, size := binary.LittleEndian.Uint32(out[off:]), int(binary.LittleEndian.Uint32(out[off+4:]))
		if cmd == machoLCBuildVersion && off+20 <= len(out) {
			binary.LittleEndian.PutUint32(out[off+16:], 0)
		}
		off += size
	}
	return out
}

var macAsmTempLabel = regexp.MustCompile(`^ltmp[0-9]+$`)

// macAsmDump says what an object file for macOS has, a line for each thing,
// in no order: the sections with what they hold, the relocations, the
// symbols, and the tables that only assembly asks for. Addresses are counted
// from the start of their sections, and the label that an assembler puts at
// the start of a section is named by the section, so that two files say the
// same if one has a section more. unwind is false to leave out the sections
// for the unwinder with all that belongs to them: gaston does not write them
// yet (GAST-160).
func macAsmDump(obj []byte, unwind bool) (lines []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			lines, err = nil, fmt.Errorf("the object file is cut short or wrong: %v", r)
		}
	}()
	le := binary.LittleEndian
	if le.Uint32(obj) != machoMagic64 {
		return nil, fmt.Errorf("no object file of macOS: it begins with %#x", le.Uint32(obj))
	}
	type section struct {
		name       string
		addr, size uint64
		drop       bool
	}
	var sections []section
	say := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	cstring := func(b []byte) string {
		if i := bytes.IndexByte(b, 0); i >= 0 {
			b = b[:i]
		}
		return string(b)
	}
	// place is an address as a section and a distance from its start.
	place := func(addr uint64) string {
		for _, s := range sections {
			if addr >= s.addr && addr < s.addr+max(s.size, 1) {
				return fmt.Sprintf("%s+%#x", s.name, addr-s.addr)
			}
		}
		return fmt.Sprintf("%#x", addr)
	}
	say("header flags %#x", le.Uint32(obj[24:]))

	type relocs struct {
		sec     int
		off, n  uint32
		content []byte
	}
	var allRelocs []relocs
	var symtab, dysymtab, regions, hints []uint32
	off := 32
	for range le.Uint32(obj[16:]) {
		cmd, size := le.Uint32(obj[off:]), int(le.Uint32(obj[off+4:]))
		body := obj[off+8 : off+size]
		words := func(n int) []uint32 {
			w := make([]uint32, n)
			for i := range w {
				w[i] = le.Uint32(body[4*i:])
			}
			return w
		}
		switch cmd {
		case machoLCSegment64:
			n := int(le.Uint32(body[56:]))
			for i := range n {
				s := body[64+80*i:]
				name := cstring(s[16:32]) + "," + cstring(s[:16])
				sec := section{name: name, addr: le.Uint64(s[32:]), size: le.Uint64(s[40:])}
				sec.drop = !unwind && (name == "__LD,__compact_unwind" || name == "__TEXT,__eh_frame")
				sections = append(sections, sec)
				if sec.drop {
					continue
				}
				fileOff, align, flags := le.Uint32(s[48:]), le.Uint32(s[52:]), le.Uint32(s[64:])
				var content []byte
				holds := "nothing in the file"
				if kind := flags & machoSecTypeMask; kind != machoSecZerofill && kind != machoSecTLVZerofill {
					content = obj[fileOff : uint64(fileOff)+sec.size]
					holds = fmt.Sprintf("sha256 %x", sha256.Sum256(content))
				}
				say("section %s flags %#x align 2^%d size %#x stub %d: %s", name, flags, align, sec.size, le.Uint32(s[72:]), holds)
				allRelocs = append(allRelocs, relocs{len(sections) - 1, le.Uint32(s[56:]), le.Uint32(s[60:]), content})
			}
		case machoLCBuildVersion:
			w := words(4)
			say("build version: platform %d, the oldest system %d.%d.%d, %d tools", w[0], w[1]>>16, w[1]>>8&0xFF, w[1]&0xFF, w[3])
		case machoLCSymtab:
			symtab = words(4)
		case machoLCDysymtab:
			dysymtab = words(18)
		case machoLCDataInCode:
			regions = words(2)
		case machoLCLinkerHint:
			hints = words(2)
		case machoLCLinkerOption:
			var option []string
			rest := body[4:]
			for range le.Uint32(body) {
				s := cstring(rest)
				option, rest = append(option, s), rest[len(s)+1:]
			}
			say("linker option %q", option)
		default:
			say("load command %#x of %d bytes", cmd, size)
		}
		off += size
	}

	// The symbols.
	type symbol struct {
		name string
		drop bool
	}
	var syms []symbol
	if symtab != nil {
		strs := obj[symtab[2] : symtab[2]+symtab[3]]
		for i := range symtab[1] {
			e := obj[symtab[0]+16*i:]
			name, typ, sect, desc, value := cstring(strs[le.Uint32(e):]), e[4], int(e[5]), le.Uint16(e[6:]), le.Uint64(e[8:])
			s := symbol{name: name}
			where := "undefined"
			switch {
			case typ&machoNTypeMask == machoNSect && sect >= 1 && sect <= len(sections):
				sec := sections[sect-1]
				where = fmt.Sprintf("in %s+%#x", sec.name, value-sec.addr)
				if s.drop = sec.drop; macAsmTempLabel.MatchString(name) {
					s.name = "the label of " + sec.name
				}
			case typ&machoNTypeMask == machoNAbs:
				where = fmt.Sprintf("absolute %#x", value)
			case value != 0:
				where = fmt.Sprintf("undefined, value %#x", value)
			}
			if syms = append(syms, s); !s.drop {
				say("symbol %s type 0x%02x desc 0x%04x %s", s.name, typ, desc, where)
			}
		}
	}

	// The relocations of each section.
	for _, r := range allRelocs {
		sec := sections[r.sec]
		for i := range r.n {
			e := obj[r.off+8*i:]
			addr, w := le.Uint32(e), le.Uint32(e[4:])
			num, pcrel, length, extern, typ := w&0xFFFFFF, w>>24&1, w>>25&3, w>>27&1, w>>28
			to := fmt.Sprintf("the number %d", num) // ARM64_RELOC_ADDEND
			switch {
			case extern == 1 && int(num) < len(syms):
				to = syms[num].name
			case extern == 0 && typ != machoRelAddend && num >= 1 && int(num) <= len(sections):
				// The address is in the section, and not in the entry.
				to = "section " + sections[num-1].name
				if length == 3 && int(addr)+8 <= len(r.content) {
					to = place(le.Uint64(r.content[addr:]))
				}
			}
			say("relocation %s+%#x %s of 2^%d bytes, pcrel %d, extern %d: %s", sec.name, addr,
				strings.TrimPrefix(machoRelName(uint8(typ)), "ARM64_RELOC_"), length, pcrel, extern, to)
		}
	}

	// The indirect symbols, by the sections that have them.
	if dysymtab != nil && dysymtab[13] > 0 {
		for i := range dysymtab[13] {
			n := le.Uint32(obj[dysymtab[12]+4*i:])
			name := fmt.Sprintf("%#x", n)
			if int(n) < len(syms) {
				name = syms[n].name
			}
			say("indirect symbol %d: %s", i, name)
		}
	}
	if regions != nil {
		for i := uint32(0); i < regions[1]; i += 8 {
			e := obj[regions[0]+i:]
			say("data in code: %s, %d bytes, kind %d", place(uint64(le.Uint32(e))), le.Uint16(e[4:]), le.Uint16(e[6:]))
		}
	}
	if hints != nil {
		// Kind, number of addresses, addresses, all in LEB128; zeros fill
		// the end.
		b := obj[hints[0] : hints[0]+hints[1]]
		leb := func() uint64 {
			v, n := binary.Uvarint(b)
			b = b[n:]
			return v
		}
		for len(b) > 0 && b[0] != 0 {
			kind := leb()
			var at []string
			for range leb() {
				at = append(at, place(leb()))
			}
			say("hint %d at %s", kind, strings.Join(at, ", "))
		}
	}
	return lines, nil
}

// ── gaston and clang ────────────────────────────────────────────────────────

// macAsmGaston assembles or compiles a file for macOS with gaston. obj is nil
// if gaston refuses it, and said is what it says.
func macAsmGaston(t *testing.T, file string, args ...string) (obj []byte, said string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "gaston.o")
	b, err := exec.Command(driverBin(t), append([]string{macTarget, "-c", "-o", out, file}, args...)...).CombinedOutput()
	if err != nil {
		return nil, string(b)
	}
	obj, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return obj, string(b)
}

// macAsmClangKind says which clang this host has: "" for none, "18" for
// LLVM's clang 18, whose object files are the kept ones, and "other" for any
// other, Apple's among them.
var macAsmClangKind = sync.OnceValue(func() string {
	out, err := exec.Command("clang", "--version").Output()
	switch first, _, _ := strings.Cut(string(out), "\n"); {
	case err != nil:
		return ""
	case strings.Contains(first, "clang version 18.") && !strings.Contains(first, "Apple"):
		return "18"
	}
	return "other"
})

// macAsmNeedClang skips a test that has nothing but clang to compare with.
// On a Mac clang is there.
func macAsmNeedClang(t *testing.T) {
	t.Helper()
	if macAsmClangKind() != "" {
		return
	}
	if os.Getenv("GASTON_REQUIRE_CLANG") != "" || os.Getenv("GASTON_REQUIRE_MAC") != "" {
		t.Fatal("clang is required, and is not in PATH")
	}
	t.Skip("needs clang")
}

// macAsmClang assembles a file for macOS with clang. obj is nil if clang
// refuses it.
func macAsmClang(t *testing.T, file string, args ...string) (obj []byte, said string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "clang.o")
	b, err := exec.Command("clang", append([]string{macTarget, "-c", "-o", out, file}, args...)...).CombinedOutput()
	if err != nil {
		return nil, string(b)
	}
	obj, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return obj, string(b)
}

// macAsmSame compares gaston's object file with clang's: the bytes, if clang
// is the one whose bytes gaston's are to be and the unwinder's sections are
// not left out, and what the files say otherwise.
func macAsmSame(t *testing.T, what string, got, want []byte, unwind bool) {
	t.Helper()
	if unwind && bytes.Equal(macAsmNormal(got), macAsmNormal(want)) {
		return
	}
	g, err := macAsmDump(got, unwind)
	if err != nil {
		t.Errorf("%s: gaston's: %v", what, err)
		return
	}
	w, err := macAsmDump(want, unwind)
	if err != nil {
		t.Errorf("%s: clang's: %v", what, err)
		return
	}
	sort.Strings(g)
	sort.Strings(w)
	d := strings.ReplaceAll(diffLists(g, w), "the reader only:", "gaston only:    ")
	switch {
	case d != "":
		t.Errorf("%s: gaston's object file and clang's say:\n%s", what, strings.ReplaceAll(d, "wanted:         ", "clang only:     "))
	case unwind && macAsmClangKind() == "18":
		t.Errorf("%s: gaston's object file and clang's say the same, and their bytes are not the same (%d and %d bytes)",
			what, len(got), len(want))
	}
}

// ── the table ───────────────────────────────────────────────────────────────

const macAsmObjects = "testdata/mac/asm/objects.txt"

// macAsmCase is a line of the table: assembly with " | " for the ends of
// its lines, and what clang 18 makes of it: the SHA-256 of the object file
// with the version of the SDK cleared, or "refused".
type macAsmCase struct{ result, text string }

func (c macAsmCase) source() string { return strings.ReplaceAll(c.text, " | ", "\n") + "\n" }

func macAsmTable(t *testing.T) (header []string, cases []macAsmCase) {
	data, err := os.ReadFile(macAsmObjects)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "#") || line == "" {
			header = append(header, line)
			continue
		}
		result, text, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("%s: the line %q has no result before the text", macAsmObjects, line)
		}
		cases = append(cases, macAsmCase{result, text})
	}
	return header, cases
}

// TestMacOSAsmObjects: each directive, operator and relocation of assembly
// for macOS gives the object file that clang gives, and what clang refuses
// is refused. The table has one of each with what clang 18 made of it, which
// is compared everywhere; where a clang is, it assembles each line too.
//
// GASTON_UPDATE_MAC_ASM=1 writes into the table what the clang 18 of this host
// makes of each line: after a line is added, or for a look at what a newer
// clang would change.
func TestMacOSAsmObjects(t *testing.T) {
	header, cases := macAsmTable(t)
	clang := macAsmClangKind()
	update := os.Getenv("GASTON_UPDATE_MAC_ASM") != ""
	if update && clang != "18" {
		t.Fatal("GASTON_UPDATE_MAC_ASM is set, and the clang of this host is not clang 18")
	}
	var mu sync.Mutex
	t.Run("lines", func(t *testing.T) {
		for i, c := range cases {
			t.Run(c.text, func(t *testing.T) {
				t.Parallel()
				file := filepath.Join(tree(t, map[string]string{"t.s": c.source()}), "t.s")
				got, said := macAsmGaston(t, file)
				var want []byte
				if clang != "" {
					want, _ = macAsmClang(t, file)
				}
				if update {
					result := "refused"
					if want != nil {
						result = fmt.Sprintf("%x", sha256.Sum256(macAsmNormal(want)))
					}
					mu.Lock()
					cases[i].result = result
					mu.Unlock()
					c.result = result
				}
				switch {
				case c.result == "refused" && got != nil:
					t.Errorf("gaston takes this, and clang 18 refuses it")
				case c.result == "refused":
					if !strings.Contains(said, "error: ") {
						t.Errorf("gaston refuses this without an error:\n%s", said)
					}
				case got == nil:
					t.Errorf("gaston refuses this, and clang 18 takes it:\n%s", said)
				case said != "":
					t.Errorf("gaston says:\n%s", said)
				case clang == "" || clang == "18":
					if sum := fmt.Sprintf("%x", sha256.Sum256(macAsmNormal(got))); sum != c.result {
						if want != nil {
							macAsmSame(t, "the object file", got, want, true)
						}
						t.Errorf("the object file is not the one of clang 18: its SHA-256 is %s, want %s", sum, c.result)
					}
				}
				// Another clang, Apple's among them: what it makes now.
				if clang == "other" && got != nil {
					if want == nil {
						t.Logf("the clang of this host refuses this, and clang 18 takes it")
					} else {
						macAsmSame(t, "the object file", got, want, true)
					}
				}
			})
		}
	})
	if update {
		var b strings.Builder
		for _, line := range header {
			b.WriteString(line + "\n")
		}
		for _, c := range cases {
			b.WriteString(c.result + " " + c.text + "\n")
		}
		if err := os.WriteFile(macAsmObjects, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestMacOSAsmRefused: what the assembler refuses for macOS, and that it says
// why. The first lines are what the ticket names: the ways of ELF to take an
// address and to say the type, the size and the visibility of a symbol, which
// clang refuses too. Below "stricter" is what clang takes: there gaston says
// what it does not write, or that the object file would be one no linker can
// use.
func TestMacOSAsmRefused(t *testing.T) {
	stricter := false
	for _, tt := range []struct{ text, want string }{
		{"add x0, x0, :lo12:_g", "':lo12:' is how ELF takes an address; for macOS it is written name@PAGEOFF"},
		{"adrp x0, :got:_g", "':got:' is how ELF takes an address; for macOS it is written name@GOTPAGE"},
		{"ldr x0, [x0, :got_lo12:_g]", "for macOS it is written name@GOTPAGEOFF"},
		{"adrp x0, _g", "the page of '_g' is written _g@PAGE for macOS, or _g@GOTPAGE"},
		{".type _f, @function", "'.type' is a directive for ELF: a symbol of macOS has no type"},
		{".size _f, 4", "'.size' is a directive for ELF: a symbol of macOS has no size"},
		{".hidden _f", "'.hidden' is a directive for ELF: for macOS a symbol that only the files of one program see is declared with .private_extern"},
		{".weak _f", "for macOS a weak symbol is declared with .weak_definition where it is defined and with .weak_reference where it is used"},
		{".local _f", "for macOS a symbol is local unless .globl names it"},
		{".section .rodata", "a section of macOS is named by its segment and its own name"},
		{".section __DATA,__x,bogus", "mach-o section specifier uses an unknown section type"},
		{".bogus", "unknown directive '.bogus'"},
		{"adrp x0, _g@GOTPAGE+8", "'@GOTPAGE' is of a symbol that a linker sees, with nothing added"},
		{"add w0, w0, _g@PAGEOFF", "'@PAGEOFF' is added to a 64-bit register, without a shift"},
		{"add x0, x0, _g@GOTPAGEOFF", "'@GOTPAGEOFF' cannot stand here"},
		{"adrp x0, _g@BOGUS", "unknown operator '@BOGUS'"},
		{"b.eq _g", "a conditional branch to '_g': it reaches a label that the assembler places itself"},
		{"adr x0, _g", "its address is taken with adrp and _g@PAGE, then _g@PAGEOFF"},
		{"b Lnone", "the label 'Lnone' is not defined: a name that begins with 'L' is of this file only"},
		{".data_region\n.long 1", "this .data_region has no .end_data_region"},
		{".end_data_region", ".end_data_region without a .data_region"},
		{".loh AdrpAdd L1", "expected comma: this .loh has 2 labels"},
		{".indirect_symbol _g", "the indirect symbol '_g' is not in a section of pointers"},
		{"", ""}, // what follows, clang takes
		{".build_version ios, 16, 0", "the platform 'ios': gaston makes object files for macos only"},
		{".macosx_version_min 13, 0", "gaston writes LC_BUILD_VERSION and not the older LC_VERSION_MIN_MACOSX: write .build_version macos, 13, 0"},
		{".globl _x\n_x = _und", "an object file of macOS says that with an indirect symbol, which gaston does not write"},
		{".data\n.long _g@GOT", "'@GOT' in data is the address of the entry in 8 bytes, or its distance from the place in 4: name@GOT - ."},
		{".data\n.quad _g@GOT - .", "'@GOT' in data is the address of the entry in 8 bytes"},
		{".data\n.quad _g@GOT + 8", "'@GOT' is of a symbol that a linker sees, with nothing added"},
		{".data\n.long _g@PAGE", "'@PAGE' cannot stand here"},
		{"bl _g@PLT", "unknown operator '@PLT'"},
		{"adrp x0, Ls@GOTPAGE\n.data\n_d: .quad 1\nLs: .long 2", "'@GOTPAGE' is of a symbol that a linker sees, with nothing added: 'Ls' is 8 bytes after '_d'"},
		{".lazy_symbol_pointer", "the lazy pointers and the stubs of a program for arm64 are the linker's to make"},
		{".symbol_stub", "the lazy pointers and the stubs of a program for arm64 are the linker's to make"},
	} {
		if tt.text == "" {
			stricter = true
			continue
		}
		file := filepath.Join(tree(t, map[string]string{"t.s": tt.text + "\n"}), "t.s")
		if got, said := macAsmGaston(t, file); got != nil || !strings.Contains(said, "error: ") || !strings.Contains(said, tt.want) {
			t.Errorf("%q: gaston says\n%s\nwant an error with %q", tt.text, said, tt.want)
		}
		if macAsmClangKind() == "18" {
			if got, said := macAsmClang(t, file); (got != nil) != stricter {
				t.Errorf("%q: clang takes this: %v, want %v\n%s", tt.text, got != nil, stricter, said)
			}
		}
	}
}

// TestMacOSAsmSaid: what the assembler takes for macOS and says something
// of, and what it takes that clang makes more of.
func TestMacOSAsmSaid(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		// The first declaration of a section counts, with clang too, which
		// says nothing.
		{".section __DATA,__mine,regular,no_dead_strip\n.section __DATA,__mine,regular\n.long 1",
			"warning: section __DATA,__mine keeps the type and the attributes that it began with"},
		// Read and checked, and nothing comes of them: the tables for the
		// unwinder (GAST-160) and the lines for a debugger.
		{"_f: .cfi_startproc\n stp x29, x30, [sp, #-16]!\n .cfi_def_cfa_offset 16\n .cfi_offset w30, -8\n ret\n .cfi_endproc", ""},
		{".file 1 \"a.c\"\n.loc 1 2 3\n nop", ""},
		{".ident \"x\"\n.file \"a.c\"", ""},
	} {
		file := filepath.Join(tree(t, map[string]string{"t.s": tt.text + "\n"}), "t.s")
		got, said := macAsmGaston(t, file)
		if got == nil || tt.want == "" && said != "" || !strings.Contains(said, tt.want) {
			t.Errorf("%q: gaston says\n%s\nwant an object file and %q", tt.text, said, tt.want)
			continue
		}
		lines, err := macAsmDump(got, true)
		if err != nil {
			t.Errorf("%q: %v", tt.text, err)
		}
		for _, line := range lines {
			if strings.Contains(line, "__eh_frame") || strings.Contains(line, "__compact_unwind") || strings.Contains(line, "__DWARF") {
				t.Errorf("%q: the object file has: %s", tt.text, line)
			}
		}
	}
}

// ── what a compiler writes ──────────────────────────────────────────────────

// TestMacOSAsmOfCompiler: gaston assembles what clang writes for macOS, at
// three levels of optimization, to the object file that clang assembles it to.
// That is the assembly of a compiler as it comes: the sections and symbols
// of a C file, .loh, .subsections_via_symbols, .build_version, instructions on
// vectors as Apple writes them. With the tables for the unwinder, which clang
// writes unless it is told not to, the rest of the object files is compared
// (GAST-160).
func TestMacOSAsmOfCompiler(t *testing.T) {
	macAsmNeedClang(t)
	src, err := filepath.Abs("testdata/mac/asm/compiled.c")
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range []string{"-O0", "-O2", "-Os"} {
		for _, unwind := range []bool{true, false} {
			name := level + " with the tables for the unwinder"
			args := []string{macTarget, "-S", "-w", level, src}
			if unwind {
				// The comparison of the whole file: no tables.
				name = level
				args = append(args, "-fno-asynchronous-unwind-tables", "-fno-unwind-tables")
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				file := filepath.Join(t.TempDir(), "compiled.s")
				if err := clangRuns(append(args, "-o", file)...); err != nil {
					t.Fatal(err)
				}
				want, said := macAsmClang(t, file)
				if want == nil {
					t.Fatalf("clang does not assemble what it wrote:\n%s", said)
				}
				got, said := macAsmGaston(t, file)
				if got == nil || said != "" {
					t.Fatalf("gaston says:\n%s", said)
				}
				macAsmSame(t, "compiled.s", got, want, unwind)
			})
		}
	}
}

// ── a file that is preprocessed, and the command ────────────────────────────

// TestMacOSAsmCommand: a .S file is preprocessed with the macros of the
// target, the options for the assembler are taken or refused, and -S is what
// it is for Linux.
func TestMacOSAsmCommand(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"a.S": `#if defined(__APPLE__) && defined(__MACH__) && defined(__arm64__) && defined(__aarch64__) && defined(__ASSEMBLER__)
#if !defined(__linux__) && !defined(__ELF__) && __LP64__ && __LITTLE_ENDIAN__
#define ENTRY(x) .globl _##x %% _##x:
ENTRY(target) ; what follows a semicolon is a comment, don't mind it
	mov x0, #VALUE // and so is this
	ret
	.long __ENVIRONMENT_MAC_OS_X_VERSION_MIN_REQUIRED__, twice
#endif
#endif
`,
		"a.c": "int main(void) { return 0; }\n",
	})
	want := filepath.Join(dir, "want.s")
	if err := os.WriteFile(want, []byte("twice = 14\n.globl _target\n_target:\n mov x0, #7\n ret\n .long 130000, 14\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		args   string
		status int
		stderr string
	}{
		{"-c -DVALUE=7 -Wa,--defsym,twice=14 a.S -o a.o", 0, ""},
		{"-c want.s -o want.o", 0, ""},
		{"-c -DVALUE=7 -Wa,--defsym,twice=14 -Wa,--noexecstack a.S -o b.o", 0, ""},
		{"-c -DVALUE=7 -Wa,--defsym,twice=14 -Wa,--execstack a.S -o c.o", 1, "the stack of a program for macOS is never executable"},
		// -S with the output thrown away is a probe of the options, as for
		// Linux, and with any other output it is refused, as for Linux.
		{"-S -o " + os.DevNull + " a.c", 0, ""},
		{"-S a.c", 1, "-S: not supported: gaston writes object files"},
	} {
		r := runIn(t, dir, bin, append([]string{macTarget}, strings.Fields(tt.args)...)...)
		if r.status != tt.status || tt.stderr == "" && tt.status == 0 && r.stderr != "" || !strings.Contains(r.stderr, tt.stderr) {
			t.Errorf("%s: exit %d, want %d\n%s\nwant %q", tt.args, r.status, tt.status, r.stderr, tt.stderr)
		}
	}
	a, err := os.ReadFile(filepath.Join(dir, "a.o"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"want.o", "b.o"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("a.o and %s are not the same", name)
		}
	}
}

// ── assembly in a C file ────────────────────────────────────────────────────

// TestMacOSAsmUnitObject: the object file of a C file with assembly, at file
// scope and in statements: the sections that the assembly names beside those
// of the C code, the symbols with what the directives say of them, and the
// relocations, which name what clang's name.
func TestMacOSAsmUnitObject(t *testing.T) {
	got, said := macAsmGaston(t, "testdata/mac/asm/unit.c")
	if got == nil || said != "" {
		t.Fatalf("gaston says:\n%s", said)
	}
	lines, err := macAsmDump(got, true)
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	for _, line := range lines {
		// The sizes and the contents are the compiler's business; the rest
		// is the assembler's.
		switch f := strings.Fields(line); {
		case strings.HasPrefix(line, "section "):
			have = append(have, strings.Join(f[:4], " "))
		case strings.HasPrefix(line, "symbol "):
			have = append(have, strings.Join(f[:6], " "))
		case strings.HasPrefix(line, "relocation "):
			have = append(have, "relocation "+strings.Join(f[2:], " "))
		default:
			have = append(have, line)
		}
	}
	want, err := os.ReadFile("testdata/mac/asm/unit.want")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(have)
	if got := strings.Join(have, "\n") + "\n"; got != string(want) {
		if os.Getenv("GASTON_UPDATE_MAC_ASM") != "" {
			if err := os.WriteFile("testdata/mac/asm/unit.want", []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		t.Errorf("the object file says\n%swant\n%s", got, want)
	}
	// And gaston's linker takes it, with a file of assembly beside it.
	prog := filepath.Join(t.TempDir(), "prog")
	out, err := exec.Command(driverBin(t), macTarget, "-nostdlib", "-o", prog, "testdata/mac/asm/unit.c", "testdata/mac/asm/unit_more.s").CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Errorf("gaston links: %v\n%s", err, out)
	}
}

// TestMacOSAsmStatements: what an asm statement may not have for macOS, and
// what it is told about X18. clang takes X18 among the clobbers with a
// warning and as an operand without one; the ticket has both as errors, and
// gaston warns of both.
func TestMacOSAsmStatements(t *testing.T) {
	const x18 = "which macOS keeps for itself"
	for _, tt := range []struct {
		body string
		ok   bool
		want string
	}{
		{`long r; asm("add %0, %1, #1" : "=r"(r) : "r"(x)); return r;`, true, ""},
		{`long *p; asm("adrp %0, %c1@PAGE\n add %0, %0, %c1@PAGEOFF" : "=r"(p) : "s"(&g)); return *p;`, true, ""},
		{`long *p; asm("adrp %0, _g@GOTPAGE\n ldr %0, [%0, _g@GOTPAGEOFF]" : "=r"(p)); return *p;`, true, ""},
		{`asm goto("cbz %0, %l1" : : "r"(x) : : zero); return 1; zero: return 0;`, true, ""},
		{`asm("nop ; a comment, with words that are no instruction"); return x;`, true, ""},
		{`asm("nop" ::: "x18"); return x;`, true, "warning: asm clobbers 'x18', " + x18},
		{`register long k asm("x18") = x; asm("add %0, %0, #1" : "+r"(k)); return k;`, true, "warning: an asm operand is in 'x18', " + x18},
		{`long *p; asm("adrp %0, :got:g" : "=r"(p)); return *p;`, false, "':got:' is how ELF takes an address; for macOS it is written name@GOTPAGE"},
		{`asm(".type f, %%function"); return x;`, false, "'.type' is a directive for ELF"},
		{`asm(".pushsection .rodata\n.long 1\n.popsection"); return x;`, false, "a section of macOS is named by its segment and its own name"},
	} {
		dir := tree(t, map[string]string{"a.c": "long g = 5;\nlong f(long x) { " + tt.body + " }\n"})
		r := runIn(t, dir, driverBin(t), macTarget, "-c", "a.c")
		if (r.status == 0) != tt.ok || tt.want == "" && r.stderr != "" || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("%s: exit %d\n%s\nwant %q", tt.body, r.status, r.stderr, tt.want)
		}
	}
}

// ── the assembly of three packages ──────────────────────────────────────────

// macAsmSources is where the sources of a package are, "" if they are not on
// this host: under $GASTON_ASM_SOURCES, or where third-party/programs/fetch.sh
// puts them. They are not in the repository.
func macAsmSources(pkg string) string {
	for _, dir := range []string{os.Getenv("GASTON_ASM_SOURCES"), "third-party/programs/src"} {
		if dir == "" {
			continue
		}
		if path, err := filepath.Abs(filepath.Join(dir, pkg)); err == nil {
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	return ""
}

// macAsmGMPConfig is config.m4 as GMP's configure writes it for arm64 macOS,
// written by hand: the words of the assembler, and the macros of
// mpn/arm64/darwin.m4. A file of mpn that includes another reads it twice,
// hence the guard. %s is the directory of the sources.
const macAsmGMPConfig = "changequote(<,>)\n" +
	"ifdef(<__CONFIG_M4_INCLUDED__>,,<\n" +
	"define(<CONFIG_TOP_SRCDIR>,<`%s'>)\n" +
	"define(<WANT_ASSERT>,0)\ndefine(<WANT_PROFILING>,<`no'>)\ndefine(<M4WRAP_SPURIOUS>,<no>)\n" +
	"define(<TEXT>, <.text>)\ndefine(<DATA>, <.data>)\ndefine(<LABEL_SUFFIX>, <:>)\ndefine(<GLOBL>, <.globl>)\ndefine(<GLOBL_ATTR>, <>)\n" +
	"define(<GSYM_PREFIX>, <_>)\ndefine(<RODATA>, <\t.section\t__TEXT,__const>)\ndefine(<TYPE>, <>)\ndefine(<SIZE>, <>)\n" +
	"define(<LSYM_PREFIX>, <L>)\ndefine(<W32>, <.long>)\ndefine(<ALIGN_LOGARITHMIC>,<yes>)\ndefine(<SIZEOF_UNSIGNED>,<4>)\n" +
	"define(<GMP_LIMB_BITS>,64)\ndefine(<GMP_NAIL_BITS>,0)\ndefine(<GMP_NUMB_BITS>,eval(GMP_LIMB_BITS-GMP_NAIL_BITS))\n" +
	">)\nchangequote(`,')\n" +
	"ifdef(`__CONFIG_M4_INCLUDED__',,`\n" +
	"include(CONFIG_TOP_SRCDIR`/mpn/asm-defs.m4')\ninclude_mpn(`arm64/darwin.m4')\n" +
	"define_not_for_expansion(`HAVE_HOST_CPU_aarch64')\ndefine_not_for_expansion(`HAVE_ABI_64')\n" +
	"define_not_for_expansion(`HAVE_LIMB_LITTLE_ENDIAN')\ndefine_not_for_expansion(`HAVE_DOUBLE_IEEE_LITTLE_ENDIAN')\n" +
	"')\ndefine(`__CONFIG_M4_INCLUDED__')\n"

// macAsmFFIConfig is fficonfig.h as libffi's configure writes it for arm64
// macOS, written by hand: what src/aarch64/sysv.S asks of it. The table of
// trampolines is what a Mac has.
const macAsmFFIConfig = `#define HAVE_AS_CFI_PSEUDO_OP 1
#define FFI_EXEC_TRAMPOLINE_TABLE 1
#define SYMBOL_UNDERSCORE 1
#define STDC_HEADERS 1
#ifdef LIBFFI_ASM
#define FFI_HIDDEN(name) .private_extern name
#endif
`

// TestMacOSAsmPackages: the assembly that three packages have for arm64
// macOS, made from their sources as their builds make it, assembles to what
// clang assembles it to: OpenSSL's, which its perl scripts write for the
// flavour "ios64"; GMP's, which m4 makes of mpn/arm64 with the macros for
// Darwin; libffi's sysv.S, which the preprocessor makes of it for __APPLE__.
// libffi's has directives for the unwinder, so of its object file all but
// the unwinder's sections is compared (GAST-160).
//
// The sources are not in the repository: the test wants them where
// third-party/programs/fetch.sh puts them, or under $GASTON_ASM_SOURCES, and
// is skipped without them; on a Mac the workflow fetches them.
func TestMacOSAsmPackages(t *testing.T) {
	macAsmNeedClang(t)
	need := func(t *testing.T, pkg string, tools ...string) string {
		t.Helper()
		dir := macAsmSources(pkg)
		for _, tool := range tools {
			if _, err := exec.LookPath(tool); err != nil && dir != "" {
				dir = ""
				pkg = tool
			}
		}
		if dir == "" && os.Getenv("GASTON_REQUIRE_MAC") != "" {
			t.Fatalf("GASTON_REQUIRE_MAC is set, and %s is not on this host", pkg)
		}
		if dir == "" {
			t.Skipf("needs %s", pkg)
		}
		return dir
	}
	// both assembles the file with gaston and with clang and compares.
	both := func(t *testing.T, file string, unwind bool, args ...string) {
		t.Helper()
		want, said := macAsmClang(t, file, args...)
		if want == nil {
			t.Errorf("%s: clang says:\n%s", filepath.Base(file), said)
			return
		}
		got, said := macAsmGaston(t, file, args...)
		if got == nil || said != "" {
			t.Errorf("%s: gaston says:\n%s", filepath.Base(file), said)
			return
		}
		macAsmSame(t, filepath.Base(file), got, want, unwind)
	}

	t.Run("OpenSSL", func(t *testing.T) {
		t.Parallel()
		src := need(t, "openssl-3.0.15", "perl")
		dir := t.TempDir()
		for _, f := range []struct{ script, out string }{
			{"aes/asm/aesv8-armx.pl", "aesv8-armx.S"}, {"aes/asm/vpaes-armv8.pl", "vpaes-armv8.S"},
			{"bn/asm/armv8-mont.pl", "armv8-mont.S"}, {"chacha/asm/chacha-armv8.pl", "chacha-armv8.S"},
			{"ec/asm/ecp_nistz256-armv8.pl", "ecp_nistz256-armv8.S"}, {"modes/asm/ghashv8-armx.pl", "ghashv8-armx.S"},
			{"modes/asm/aes-gcm-armv8_64.pl", "aes-gcm-armv8_64.S"}, {"poly1305/asm/poly1305-armv8.pl", "poly1305-armv8.S"},
			{"sha/asm/sha1-armv8.pl", "sha1-armv8.S"}, {"sha/asm/sha512-armv8.pl", "sha256-armv8.S"},
			{"sha/asm/sha512-armv8.pl", "sha512-armv8.S"}, {"sha/asm/keccak1600-armv8.pl", "keccak1600-armv8.S"},
			{"arm64cpuid.pl", "arm64cpuid.S"},
		} {
			cmd := exec.Command("perl", filepath.Join(src, "crypto", f.script), "ios64", f.out)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("perl %s: %v\n%s", f.script, err, out)
				continue
			}
			both(t, filepath.Join(dir, f.out), true, "-I"+filepath.Join(src, "crypto"), "-I"+filepath.Join(src, "include"))
		}
	})

	t.Run("GMP", func(t *testing.T) {
		t.Parallel()
		src := need(t, "gmp-6.3.0", "m4")
		// The files of mpn/arm64 include ../config.m4.
		dir := tree(t, map[string]string{"config.m4": fmt.Sprintf(macAsmGMPConfig, src), "mpn/keep": ""})
		for _, f := range []struct{ file, operations string }{
			{"aors_n", "add_n sub_n"}, {"aorsmul_1", "addmul_1 submul_1"}, {"aorsorrlsh1_n", "addlsh1_n sublsh1_n rsblsh1_n"},
			{"aorsorrlsh2_n", "addlsh2_n"}, {"bdiv_dbm1c", "bdiv_dbm1c"}, {"bdiv_q_1", "bdiv_q_1"}, {"cnd_aors_n", "cnd_add_n cnd_sub_n"},
			{"com", "com"}, {"copyd", "copyd"}, {"copyi", "copyi"}, {"divrem_1", "divrem_1"}, {"gcd_11", "gcd_11"}, {"gcd_22", "gcd_22"},
			{"hamdist", "hamdist"}, {"invert_limb", "invert_limb"}, {"logops_n", "and_n xnor_n"}, {"lshift", "lshift"}, {"lshiftc", "lshiftc"},
			{"mod_34lsub1", "mod_34lsub1"}, {"mul_1", "mul_1"}, {"popcount", "popcount"}, {"rsh1aors_n", "rsh1add_n rsh1sub_n"},
			{"rshift", "rshift"}, {"sec_tabselect", "sec_tabselect"}, {"sqr_diag_addlsh1", "sqr_diag_addlsh1"},
		} {
			for _, op := range strings.Fields(f.operations) {
				cmd := exec.Command("m4", "-DHAVE_CONFIG_H", "-D__GMP_WITHIN_GMP", "-DOPERATION_"+op, "-DPIC",
					filepath.Join(src, "mpn/arm64", f.file+".asm"))
				cmd.Dir = filepath.Join(dir, "mpn")
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				text, err := cmd.Output()
				if err != nil {
					t.Errorf("m4 %s for %s: %v\n%s", f.file, op, err, stderr.String())
					continue
				}
				file := filepath.Join(dir, "mpn", op+".s")
				if err := os.WriteFile(file, text, 0o644); err != nil {
					t.Fatal(err)
				}
				both(t, file, true)
			}
		}
	})

	t.Run("libffi", func(t *testing.T) {
		t.Parallel()
		src := need(t, "libffi-3.8.3")
		in, err := os.ReadFile(filepath.Join(src, "include/ffi.h.in"))
		if err != nil {
			t.Fatal(err)
		}
		// ffi.h as configure makes it of ffi.h.in. sysv.S includes one
		// header of the system for the size of a page, which stands here
		// with the two numbers of arm64 macOS: the SDK's own stays where
		// it is.
		header := strings.NewReplacer("@VERSION@", "3.8.3", "@TARGET@", "AARCH64", "@HAVE_LONG_DOUBLE@", "1",
			"@FFI_VERSION_STRING@", "3.8.3", "@FFI_VERSION_NUMBER@", "30803", "@FFI_EXEC_TRAMPOLINE_TABLE@", "1").Replace(string(in))
		dir := tree(t, map[string]string{
			"ffi.h": header, "fficonfig.h": macAsmFFIConfig,
			"mach/machine/vm_param.h": "#define PAGE_MAX_SHIFT 14\n#define PAGE_MAX_SIZE (1 << PAGE_MAX_SHIFT)\n",
		})
		both(t, filepath.Join(src, "src/aarch64/sysv.S"), false,
			"-I"+dir, "-I"+filepath.Join(src, "include"), "-I"+filepath.Join(src, "src/aarch64"))
	})
}

// ── programs ────────────────────────────────────────────────────────────────

var macAsmRunSources = []string{"testdata/mac/asm/run_main.c", "testdata/mac/asm/run_asm.s", "testdata/mac/asm/run_cpp.S"}

// TestMacOSAsmLinks: the program of TestMacOSAsmRuns as far as it gets where
// no Mac is: gaston compiles and assembles its files, and its linker makes a
// program of them that is in order. The headers of the SDK are not there, so
// the one that the program includes is a stand-in with what it uses.
func TestMacOSAsmLinks(t *testing.T) {
	dir := tree(t, map[string]string{"include/stdio.h": "int printf(const char *, ...);\n"})
	var objs []string
	for i, src := range macAsmRunSources {
		obj := filepath.Join(dir, fmt.Sprintf("%d.o", i))
		args := []string{macTarget, "-c", "-nostdinc", "-I" + filepath.Join(dir, "include"), "-o", obj, src}
		if out, err := exec.Command(driverBin(t), args...).CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("gaston %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		objs = append(objs, obj)
	}
	im, data := linkForTest(t, macLinkOptions{}, objs...)
	checkMacProgram(t, im, data)
}

// ── on a Mac ────────────────────────────────────────────────────────────────

// TestMacOSAsmRuns: a program of a C file with assembly in it and a file of
// assembly, which gaston assembles, compiles and links, runs on a Mac and
// prints what it prints when the cc of the Mac makes it.
func TestMacOSAsmRuns(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	srcs := macAsmRunSources
	want, err := os.ReadFile("testdata/mac/asm/run.want")
	if err != nil {
		t.Fatal(err)
	}
	ours, ref := filepath.Join(dir, "ours"), filepath.Join(dir, "ref")
	gastonLinks(t, ours, srcs...)
	if got := runProgram(t, ours); got != string(want) {
		t.Errorf("gaston's program prints\n%swant\n%s", got, want)
	}
	if out, err := exec.Command("cc", append([]string{"-w", "-o", ref}, srcs...)...).CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	if got := runProgram(t, ref); got != string(want) {
		t.Errorf("cc's program prints\n%swant\n%s", got, want)
	}
	// And the two kinds of object files in one program, either way.
	for i, cc := range [][]string{{driverBin(t), macTarget}, {"cc", "-w"}} {
		obj := filepath.Join(dir, fmt.Sprintf("asm%d.o", i))
		if out, err := exec.Command(cc[0], append(cc[1:], "-c", "-o", obj, srcs[1])...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", cc[0], err, out)
		}
		other := [][]string{{"cc", "-w"}, {driverBin(t), macTarget}}[i]
		mixed := filepath.Join(dir, fmt.Sprintf("mixed%d", i))
		if out, err := exec.Command(other[0], append(other[1:], "-o", mixed, srcs[0], obj, srcs[2])...).CombinedOutput(); err != nil {
			t.Fatalf("%s links with the object file of %s: %v\n%s", other[0], cc[0], err, out)
		}
		if got := runProgram(t, mixed); got != string(want) {
			t.Errorf("with the assembly of %s the program prints\n%swant\n%s", cc[0], got, want)
		}
	}
}

// TestMacOSAsmPrograms: the programs of TestAsmPrograms that are not of Linux
// alone, as programs of macOS: they print what gcc's print on Linux
// (testdata/asm). Left out are regvars.c, which calls Linux by its numbers;
// platformreg.c, which is about X18; text.c and goto.c, which have directives
// of ELF or a function in a section that is named as ELF names one; and
// operands.c, which has ";" between two instructions, where assembly for
// macOS has a comment.
func TestMacOSAsmPrograms(t *testing.T) {
	needMac(t)
	for _, name := range []string{"packages", "empty", "fp", "system", "vectors"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, err := os.ReadFile(filepath.Join("testdata/asm", name+".out"))
			if err != nil {
				t.Fatal(err)
			}
			prog := filepath.Join(t.TempDir(), name)
			out, err := exec.Command(driverBin(t), macTarget, "-w", "-o", prog, filepath.Join("testdata/asm", name+".c")).CombinedOutput()
			if err != nil {
				t.Fatalf("gaston: %v\n%s", err, out)
			}
			if got := runProgram(t, prog); got != string(want) {
				t.Errorf("the program prints\n%swant\n%s", got, want)
			}
		})
	}
}
