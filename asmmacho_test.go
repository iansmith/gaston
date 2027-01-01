package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
// is. Where a weak definition would begin its section and the file does not
// say .subsections_via_symbols, gaston's object has padding before that
// definition (#185); the comparison with clang allows that difference, and
// the digest of the table is still clang's. Where this host has no clang,
// gaston's digest of those padded objects is kept beside the table.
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
// same if one has a section more.
//
// Go's debug/macho reads the file. What it does not give is read from the
// load commands: the size of a stub, and the commands that it does not know.
func macAsmDump(obj []byte) (lines []string, err error) {
	f, err := macho.NewFile(bytes.NewReader(obj))
	if err != nil {
		return nil, fmt.Errorf("debug/macho does not read the object file: %v", err)
	}
	syms, err := machoSymtab(f, obj)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	say := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	name := func(s *macho.Section) string { return s.Seg + "," + s.Name }
	// place is an address as a section and a distance from its start.
	place := func(addr uint64) string {
		for _, s := range f.Sections {
			if addr >= s.Addr && addr < s.Addr+max(s.Size, 1) {
				return fmt.Sprintf("%s+%#x", name(s), addr-s.Addr)
			}
		}
		return fmt.Sprintf("%#x", addr)
	}
	// table is the bytes of a table that a command says the place and the
	// length of, in its first two words.
	table := func(body []byte) ([]byte, error) {
		off, n := uint64(le.Uint32(body)), uint64(le.Uint32(body[4:]))
		if off+n > uint64(len(obj)) {
			return nil, fmt.Errorf("a table of %d bytes at %d ends after the file does", n, off)
		}
		return obj[off : off+n], nil
	}
	say("header flags %#x", f.Flags)

	contents := make([][]byte, len(f.Sections))
	section := 0
	for _, l := range f.Loads {
		raw := l.Raw()
		cmd, body := le.Uint32(raw), raw[8:]
		switch cmd {
		case machoLCSegment64:
			for i := range int(le.Uint32(body[56:])) {
				s := f.Sections[section]
				section++
				holds := "nothing in the file"
				if kind := s.Flags & machoSecTypeMask; kind != machoSecZerofill && kind != machoSecTLVZerofill {
					if contents[section-1], err = s.Data(); err != nil {
						return nil, fmt.Errorf("section %s: %v", name(s), err)
					}
					holds = fmt.Sprintf("sha256 %x", sha256.Sum256(contents[section-1]))
				}
				stub := le.Uint32(body[64+80*i+72:]) // reserved2 of the section
				say("section %s flags %#x align 2^%d size %#x stub %d: %s", name(s), s.Flags, s.Align, s.Size, stub, holds)
			}
		case machoLCBuildVersion:
			platform, minOS, tools := le.Uint32(body), le.Uint32(body[4:]), le.Uint32(body[12:])
			say("build version: platform %d, the oldest system %d.%d.%d, %d tools", platform, minOS>>16, minOS>>8&0xFF, minOS&0xFF, tools)
		case machoLCSymtab, machoLCDysymtab:
		case machoLCDataInCode:
			regions, err := table(body)
			if err != nil {
				return nil, err
			}
			for ; len(regions) >= 8; regions = regions[8:] {
				say("data in code: %s, %d bytes, kind %d", place(uint64(le.Uint32(regions))), le.Uint16(regions[4:]), le.Uint16(regions[6:]))
			}
		case machoLCLinkerHint:
			// Kind, number of addresses, addresses, all in LEB128; zeros
			// fill the end.
			hints, err := table(body)
			if err != nil {
				return nil, err
			}
			leb := func() uint64 {
				v, n := binary.Uvarint(hints)
				hints = hints[max(n, 1):]
				return v
			}
			for len(hints) > 0 && hints[0] != 0 {
				kind := leb()
				var at []string
				for n := leb(); n > 0 && len(hints) > 0; n-- {
					at = append(at, place(leb()))
				}
				say("hint %d at %s", kind, strings.Join(at, ", "))
			}
		case machoLCLinkerOption:
			option := strings.Split(strings.TrimRight(string(body[4:]), "\x00"), "\x00")
			if n := int(le.Uint32(body)); n <= len(option) {
				option = option[:n]
			}
			say("linker option %q", option)
		default:
			say("load command %#x of %d bytes", cmd, len(raw))
		}
	}

	// The symbols.
	names := make([]string, len(syms))
	for i, s := range syms {
		names[i] = s.Name
		where := "undefined"
		switch typ := s.Type & machoNTypeMask; {
		case typ == machoNSect && s.Sect >= 1 && int(s.Sect) <= len(f.Sections):
			sec := f.Sections[s.Sect-1]
			where = fmt.Sprintf("in %s+%#x", name(sec), s.Value-sec.Addr)
			if macAsmTempLabel.MatchString(s.Name) {
				names[i] = "the label of " + name(sec)
			}
		case typ == machoNAbs:
			where = fmt.Sprintf("absolute %#x", s.Value)
		case s.Value != 0:
			where = fmt.Sprintf("undefined, value %#x", s.Value)
		}
		say("symbol %s type 0x%02x desc 0x%04x %s", names[i], s.Type, s.Desc, where)
	}

	// The relocations of each section.
	for i, sec := range f.Sections {
		for _, r := range sec.Relocs {
			to := fmt.Sprintf("the number %d", r.Value) // ARM64_RELOC_ADDEND
			switch {
			case r.Extern && int(r.Value) < len(names):
				to = names[r.Value]
			case !r.Extern && r.Type != machoRelAddend && r.Value >= 1 && int(r.Value) <= len(f.Sections):
				// The address is in the section, and not in the entry.
				to = "section " + name(f.Sections[r.Value-1])
				if r.Len == 3 && int(r.Addr)+8 <= len(contents[i]) {
					to = place(le.Uint64(contents[i][r.Addr:]))
				}
			}
			pcrel, extern := 0, 0
			if r.Pcrel {
				pcrel = 1
			}
			if r.Extern {
				extern = 1
			}
			say("relocation %s+%#x %s of 2^%d bytes, pcrel %d, extern %d: %s", name(sec), r.Addr,
				strings.TrimPrefix(machoRelName(r.Type), "ARM64_RELOC_"), r.Len, pcrel, extern, to)
		}
	}

	// The indirect symbols, by the sections that have them.
	if f.Dysymtab != nil {
		for i, n := range f.Dysymtab.IndirectSyms {
			name := fmt.Sprintf("%#x", n)
			if int(n) < len(names) {
				name = names[n]
			}
			say("indirect symbol %d: %s", i, name)
		}
	}
	return lines, nil
}

// macAsmOutline is what macAsmDump says of an object file without the sizes,
// the places and the contents, in order: which sections it has, which symbols
// with what the table says of each, and which relocations against what.
func macAsmOutline(t *testing.T, obj []byte) (outline []string) {
	t.Helper()
	lines, err := macAsmDump(obj)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range lines {
		switch f := strings.Fields(line); {
		case strings.HasPrefix(line, "section "):
			outline = append(outline, strings.Join(f[:4], " "))
		case strings.HasPrefix(line, "symbol "):
			outline = append(outline, strings.Join(f[:6], " "))
		case strings.HasPrefix(line, "relocation "):
			outline = append(outline, "relocation "+strings.Join(f[2:], " "))
		default:
			outline = append(outline, line)
		}
	}
	sort.Strings(outline)
	return outline
}

// macAsmWeakPadAgrees reports whether gaston's object is clang's with padding
// before a weak definition that began its section. A file that says
// .subsections_via_symbols is not padded, and neither is one whose first
// definition of the section is not weak (GAST-185). The version of the SDK
// is left out, as in every comparison of these files.
func macAsmWeakPadAgrees(got, want []byte) bool {
	got, want = macAsmNormal(got), macAsmNormal(want)
	gf, err1 := macho.NewFile(bytes.NewReader(got))
	wf, err2 := macho.NewFile(bytes.NewReader(want))
	if err1 != nil || err2 != nil {
		return false
	}
	if gf.Flags != wf.Flags || gf.Flags&machoSubsectionsViaSymbols != 0 {
		return false
	}
	if len(gf.Sections) != len(wf.Sections) || gf.Symtab == nil || wf.Symtab == nil {
		return false
	}
	off := func(f *macho.File, s macho.Symbol) (uint64, bool) {
		if s.Sect == 0 || int(s.Sect) > len(f.Sections) {
			return s.Value, false
		}
		sec := f.Sections[s.Sect-1]
		if s.Value < sec.Addr {
			return 0, false
		}
		return s.Value - sec.Addr, true
	}
	padOf := map[int]uint64{}
	padded := false
	for i, ws := range wf.Sections {
		gs := gf.Sections[i]
		if gs.Seg != ws.Seg || gs.Name != ws.Name || gs.Flags != ws.Flags {
			return false
		}
		weak0 := false
		for _, s := range wf.Symtab.Syms {
			if int(s.Sect) != i+1 || s.Desc&machoWeakDef == 0 {
				continue
			}
			if at, ok := off(wf, s); ok && at == 0 {
				weak0 = true
				break
			}
		}
		if !weak0 {
			if gs.Size != ws.Size {
				return false
			}
			continue
		}
		pad := machoWeakPad(1<<ws.Align, ws.Flags)
		if gs.Size != ws.Size+pad {
			return false
		}
		if ws.Flags&machoSecTypeMask != machoSecZerofill && ws.Flags&machoSecTypeMask != machoSecTLVZerofill {
			wd, err := ws.Data()
			gd, err2 := gs.Data()
			if err != nil || err2 != nil || uint64(len(gd)) < pad || !bytes.Equal(gd[pad:], wd) {
				return false
			}
		}
		padOf[i+1] = pad
		padded = true
	}
	if !padded {
		return false
	}
	type placed struct {
		name      string
		sect      uint8
		value     uint64
		typ, desc uint16
	}
	collect := func(f *macho.File, shift map[int]uint64) []placed {
		var out []placed
		for _, s := range f.Symtab.Syms {
			v := s.Value
			if s.Sect != 0 {
				at, ok := off(f, s)
				if !ok {
					return nil
				}
				if p := shift[int(s.Sect)]; p != 0 {
					if at < p {
						return nil
					}
					at -= p
				}
				v = at
			}
			out = append(out, placed{s.Name, s.Sect, v, uint16(s.Type), s.Desc})
		}
		slices.SortFunc(out, func(a, b placed) int {
			if c := strings.Compare(a.name, b.name); c != 0 {
				return c
			}
			return cmp.Compare(a.value, b.value)
		})
		return out
	}
	gsyms, wsyms := collect(gf, padOf), collect(wf, nil)
	if gsyms == nil || wsyms == nil || len(gsyms) != len(wsyms) {
		return false
	}
	for i := range gsyms {
		if gsyms[i] != wsyms[i] {
			return false
		}
	}
	for i, ws := range wf.Sections {
		gs := gf.Sections[i]
		if len(gs.Relocs) != len(ws.Relocs) {
			return false
		}
		shift := uint32(padOf[i+1])
		gr, wr := slices.Clone(gs.Relocs), slices.Clone(ws.Relocs)
		byAddr := func(a, b macho.Reloc) int { return cmp.Compare(a.Addr, b.Addr) }
		slices.SortFunc(gr, byAddr)
		slices.SortFunc(wr, byAddr)
		for j := range wr {
			if gr[j].Addr != wr[j].Addr+shift || gr[j].Value != wr[j].Value ||
				gr[j].Type != wr[j].Type || gr[j].Pcrel != wr[j].Pcrel ||
				gr[j].Len != wr[j].Len || gr[j].Extern != wr[j].Extern {
				return false
			}
		}
	}
	return true
}

// macAsmGastonWeakPad is the SHA-256 of gaston's object, with the version of
// the SDK cleared, for a line of objects.txt whose clang 18 digest differs
// because a weak definition that began its section is written after padding
// (#185). TestMacOSAsmObjects uses it where this host has no clang.
var macAsmGastonWeakPad = map[string]string{
	".weak_definition _w | _w: ret | .weak_def_can_be_hidden _h | .globl _h | _h: ret | .alt_entry _a | _a: ret | .desc _f, 0x10 | _f: ret | .symbol_resolver _s | .globl _s | _s: ret": "553d98011bb9860e727cca3cc49f17993ae9274bce3644a987d5b3784019d1ac",
	".globl _f | .weak_definition _f | _f: ret | .data | .globl _v | .weak_definition _v | _v: .long 1":                                                                                 "d882aa2e162579fb404272faceccc2daa144c624a11b10da29b14db235e4d4d0",
	".globl _w | .weak_definition _w | _w: ret | .globl _s | _s: ret | _l: ret | _g: bl _w | bl _s | bl _l | adr x0, _w | b.eq _w | cbz x0, _s | ldr x0, _s":                            "60caf1b674dfcd91a4050f70a3fba431239b430e01730b1f90dec4ea00fef54a",
}

// ── gaston and clang ────────────────────────────────────────────────────────

// macAsmGaston assembles or compiles a file for macOS with gaston. obj is nil
// if gaston refuses it, and said is what it says.
func macAsmGaston(t *testing.T, file string, args ...string) (obj []byte, said string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "gaston.o")
	r := runIn(t, "", driverBin(t), append([]string{macTarget, "-c", "-o", out, file}, args...)...)
	if r.status != 0 {
		return nil, r.stderr
	}
	obj, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return obj, r.stderr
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

// macAsmClang assembles a file for macOS with clang. obj is nil if clang
// refuses it, and said is what it says then.
func macAsmClang(t *testing.T, file string, args ...string) (obj []byte, said string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "clang.o")
	if err := clangRuns(append([]string{macTarget, "-c", "-o", out, file}, args...)...); err != nil {
		return nil, err.Error()
	}
	obj, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return obj, ""
}

// macAsmFile writes a file of assembly with that text.
func macAsmFile(t *testing.T, text string) string {
	t.Helper()
	return filepath.Join(tree(t, map[string]string{"t.s": text + "\n"}), "t.s")
}

// macAsmBoth assembles the file with gaston and with clang, and compares.
func macAsmBoth(t *testing.T, file string, args ...string) {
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
	macAsmSame(t, filepath.Base(file), got, want)
}

// macAsmSame compares gaston's object file with clang's: the bytes, if clang
// is the one whose bytes gaston's are to be, and what the files say
// otherwise.
func macAsmSame(t *testing.T, what string, got, want []byte) {
	t.Helper()
	if bytes.Equal(macAsmNormal(got), macAsmNormal(want)) {
		return
	}
	if macAsmWeakPadAgrees(got, want) {
		return
	}
	g, err := macAsmDump(got)
	if err != nil {
		t.Errorf("%s: gaston's: %v", what, err)
		return
	}
	w, err := macAsmDump(want)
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
	case macAsmClangKind() == "18":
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

func (c macAsmCase) source() string { return strings.ReplaceAll(c.text, " | ", "\n") }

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
// is compared everywhere. clang is run where it has something to add: another
// clang than 18 assembles each line, and clang 18 one that does not have the
// digest of the table, to say what differs.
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
				file := macAsmFile(t, c.source())
				got, said := macAsmGaston(t, file)
				var want []byte
				if update || clang == "other" {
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
						if clang == "18" {
							want, _ = macAsmClang(t, file)
							if want != nil {
								macAsmSame(t, "the object file", got, want)
							}
							if want == nil || !macAsmWeakPadAgrees(got, want) {
								t.Errorf("the object file is not the one of clang 18: its SHA-256 is %s, want %s", sum, c.result)
							}
						} else if macAsmGastonWeakPad[c.text] != sum {
							t.Errorf("the object file is not the one of clang 18, with padding of #185 if a weak definition began a section: its SHA-256 is %s, want %s", sum, c.result)
						}
					}
				}
				// Another clang, Apple's among them: what it makes now.
				if clang == "other" && got != nil {
					if want == nil {
						t.Logf("the clang of this host refuses this, and clang 18 takes it")
					} else {
						macAsmSame(t, "the object file", got, want)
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
		{"_f: ret\nLp: ret\n.data\n.long Lp@GOT - .", "'@GOT' is of a symbol that a linker sees, with nothing added: 'Lp' is 4 bytes after '_f'"},
		{"_f: .cfi_startproc\n.cfi_personality 155, Lp\n.cfi_def_cfa_register w19\nret\n.cfi_endproc\nLp: ret",
			"'@GOT' is of a symbol that a linker sees, with nothing added: 'Lp' is 4 bytes after '_f'"},
		{"_f: .cfi_startproc\n.cfi_lsda 0x1b, Lt\n.cfi_def_cfa_register w19\nret\n.cfi_endproc\n.data\nLt: .quad 0",
			"the encoding 0x1b has the table of handlers in 4 bytes: the entry of a function for the unwinder of macOS has its address in 8"},
		{"_f: .cfi_startproc\n.cfi_personality 0, _mine\n.cfi_def_cfa_register w19\nret\n.cfi_endproc",
			"the encoding 0x0 has the routine in 8 bytes: for macOS it is found through the table of addresses, by a distance of 4 bytes"},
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
		stricter := stricter
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()
			file := macAsmFile(t, tt.text)
			if got, said := macAsmGaston(t, file); got != nil || !strings.Contains(said, "error: ") || !strings.Contains(said, tt.want) {
				t.Errorf("gaston says\n%s\nwant an error with %q", said, tt.want)
			}
			if macAsmClangKind() == "18" {
				if got, said := macAsmClang(t, file); (got != nil) != stricter {
					t.Errorf("clang takes this: %v, want %v\n%s", got != nil, stricter, said)
				}
			}
		})
	}
}

// TestMacOSAsmSaid: what the assembler takes for macOS and says something
// of, and what it takes and makes another object file of than clang.
func TestMacOSAsmSaid(t *testing.T) {
	for _, tt := range []struct {
		text, want string
		has        []string // the undefined symbols and the relocations in the outline of the object file
	}{
		// The first declaration of a section counts, with clang too, which
		// says nothing.
		{".section __DATA,__mine,regular,no_dead_strip\n.section __DATA,__mine,regular\n.long 1",
			"warning: section __DATA,__mine keeps the type and the attributes that it began with", nil},
		// Read and checked, and nothing comes of them: the lines for a
		// debugger, and a table for one where the text asks for that in the
		// place of the table for the unwinder.
		{"_f: .cfi_sections .debug_frame\n .cfi_startproc\n .cfi_def_cfa_offset 16\n ret\n .cfi_endproc", "", nil},
		{".file 1 \"a.c\"\n.loc 1 2 3\n nop", "", nil},
		{".ident \"x\"\n.file \"a.c\"", "", nil},
		// A symbol that is set to one that the file does not define: clang
		// writes an indirect symbol of the first name, which no other file
		// sees, and the second one undefined. gaston writes the second, so
		// that a linker looks for it.
		{".set _a, _f", "", []string{"symbol _f type 0x01 desc 0x0000"}},
		{".set La, _f + 8", "", []string{"symbol _f type 0x01 desc 0x0000"}},
		{"_a = _b\n_b = _f\n bl _a", "", []string{"symbol _f type 0x01 desc 0x0000", "relocation BRANCH26 of 2^2 bytes, pcrel 1, extern 1: _f"}},
		// The difference of a symbol that is set to a label and another one
		// in what the same symbol begins: clang 18 writes the two relocations
		// of a difference, and gaston does. The clang of Xcode 16.4 takes the
		// number, so that this is no line of the table, where every clang
		// is asked. What a linker makes of the two is the same.
		{"_f: ret\n.set _a, _f\n.alt_entry _g\n_g: ret\n.data\n.quad _a - _g", "", []string{
			"relocation SUBTRACTOR of 2^3 bytes, pcrel 0, extern 1: _g", "relocation UNSIGNED of 2^3 bytes, pcrel 0, extern 1: _a"}},
		// One value that is loaded in 4 bytes and in 8 has an entry of each
		// size in the pool. clang 18 has one, of the size of the first
		// load, and loads 8 bytes of an entry of 4.
		{"_f: ldr w0, =_g\n ldr x1, =_g\n ldr w2, =_g\n ldr x3, =_g", "", []string{"symbol _g type 0x01 desc 0x0000",
			"relocation UNSIGNED of 2^2 bytes, pcrel 0, extern 1: _g", "relocation UNSIGNED of 2^3 bytes, pcrel 0, extern 1: _g"}},
	} {
		got, said := macAsmGaston(t, macAsmFile(t, tt.text))
		if got == nil || tt.want == "" && said != "" || !strings.Contains(said, tt.want) {
			t.Errorf("%q: gaston says\n%s\nwant an object file and %q", tt.text, said, tt.want)
			continue
		}
		outline := macAsmOutline(t, got)
		for _, line := range outline {
			if strings.Contains(line, "__eh_frame") || strings.Contains(line, "__compact_unwind") || strings.Contains(line, "__DWARF") {
				t.Errorf("%q: the object file has: %s", tt.text, line)
			}
		}
		var relocations, undefined []string
		for _, line := range outline {
			if strings.HasPrefix(line, "relocation ") {
				relocations = append(relocations, line)
			} else if strings.Contains(line, " type 0x01 ") {
				undefined = append(undefined, line)
			}
		}
		if tt.has != nil && !slices.Equal(slices.Concat(undefined, relocations), tt.has) {
			t.Errorf("%q: the object file has the undefined symbols and the relocations\n%s\n%s\nwant\n%s", tt.text,
				strings.Join(undefined, "\n"), strings.Join(relocations, "\n"), strings.Join(tt.has, "\n"))
		}
	}
}

// TestMacOSAsmDirectiveList: the directives that mean the same for both
// systems are listed by name for macOS (asmmacho.go), so that one that is
// added for ELF is not one of macOS before somebody has asked clang. Each
// name of the list is a directive that the assembler has.
func TestMacOSAsmDirectiveList(t *testing.T) {
	for name, d := range asmMacDirectives {
		if d == nil {
			t.Errorf("%s is a directive for macOS, and the assembler has none of that name", name)
		}
	}
	for name := range asmELFOnly {
		if asmMacDirectives[name] != nil {
			t.Errorf("%s is a directive for macOS, and is refused as one of ELF", name)
		}
	}
}

// TestMacOSAsmBareVectors: a vector register that is written without what it
// is a vector of is one where it is an operand by itself or one of a list in
// braces, and nowhere else: not in the name of a symbol, in an expression,
// before the operator of an address, behind "=", or where the instruction has
// a label. In the texts "^" is where one ends.
func TestMacOSAsmBareVectors(t *testing.T) {
	for _, tt := range []struct {
		text  string
		label int // the operand that is a label, -1 for none
	}{
		{"", -1}, {"v", -1}, {"v0^", -1}, {" v0^, v1^, #0", -1}, {"x8, v0^[1]", -1}, {"{ v0^, v1^ }, [x0]", -1},
		{"{v0^-v3^}, [x0], #64", -1}, {"{ v0^ }[3], [x0]", -1}, {"v0.2d, v1.2s, #0", -1}, {"v3^, v3.2d, V31^", -1},
		{"v32, v07, v100, v1x, xv1, _v1, v1_, v00", -1}, {"v31.b[0], w0", -1}, {"V5^ , v29^ [1]", -1}, {"v30^,v31^", -1},
		{"w0, v1.s[1]", -1}, {"x8, _f.v1@PAGE", -1}, {"x8, [x8, _x$v3@PAGEOFF]", -1}, {"x0, v2@PAGE", -1}, {"x0, =v2", -1},
		{"x0, = v2", -1}, {"x0, x0, #v2", -1}, {"x0, _a - v2", -1}, {"x0, v2 + 4", -1}, {"x0, (v2)", -1}, {"x0, [x1, v2]", -1},
		{"x0, -v2", -1}, {"v2", 0}, {"x0, v2", 1}, {"v1^, v2", 1}, {"x0, #1, v2", 2}, {"x0, [x1, #8], v2", 2}, {"{ v0^, v1^ }, v2", 1},
	} {
		var want []int
		text := tt.text
		for i := strings.IndexByte(text, '^'); i >= 0; i = strings.IndexByte(text, '^') {
			want, text = append(want, i), text[:i]+text[i+1:]
		}
		if got := bareVectors(text, func(operand int) bool { return operand == tt.label }); !slices.Equal(got, want) {
			t.Errorf("%q with the label at %d: the vectors end at %v, want %v", text, tt.label, got, want)
		}
	}
}

// TestMacOSAsmOwnText: the text that the compiler assembles for itself
// (quadasm.go) is in the dialect of ELF whatever the target is: labels that
// begin with ".L", and ";" between two statements, where assembly for macOS
// has a comment.
func TestMacOSAsmOwnText(t *testing.T) {
	const text = ".Lagain: subs x0, x0, #1; b.ne .Lagain\n add v0.4s, v1.4s, v2.4s; ret\n"
	want := assemble(text).words
	if len(want) != 4 {
		t.Fatalf("for Linux the text has %d instructions, want 4", len(want))
	}
	var got []uint32
	if err := asSystem(macosSystem, func() error {
		got = assemble(text).words
		for _, p := range quadRoutines() {
			assemble(quadText(p.text)) // which panics if the text is not taken
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("with macOS as the target the text is %#x, want %#x", got, want)
	}
}

// ── what a compiler writes ──────────────────────────────────────────────────

// TestMacOSAsmOfCompiler: gaston assembles what clang writes for macOS, at
// three levels of optimization, to the object file that clang assembles it to.
// That is the assembly of a compiler as it comes: the sections and symbols
// of a C file, .loh, .subsections_via_symbols, .build_version, instructions on
// vectors as Apple writes them, and the directives for the unwinder
// (GAST-160), with which clang describes each of its frames; and the same
// without those, as clang writes it when it is told to.
func TestMacOSAsmOfCompiler(t *testing.T) {
	llvmTool(t, "clang")
	src, err := filepath.Abs("testdata/mac/asm/compiled.c")
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range []string{"-O0", "-O2", "-Os"} {
		for _, unwind := range []bool{true, false} {
			name := level
			args := []string{macTarget, "-S", "-w", level, src}
			if !unwind {
				name = level + " without the tables for the unwinder"
				args = append(args, "-fno-asynchronous-unwind-tables", "-fno-unwind-tables")
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				file := filepath.Join(t.TempDir(), "compiled.s")
				if err := clangRuns(append(args, "-o", file)...); err != nil {
					t.Fatal(err)
				}
				macAsmBoth(t, file)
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
	have := macAsmOutline(t, got)
	want, err := os.ReadFile("testdata/mac/asm/unit.want")
	if err != nil {
		t.Fatal(err)
	}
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
	gastonLinks(t, filepath.Join(t.TempDir(), "prog"), "-nostdlib", "testdata/mac/asm/unit.c", "testdata/mac/asm/unit_more.s")
}

// TestMacOSAsmUnitStrings: the string literals of a C file are in the section
// of strings, and the object writer's mark of where they end is no symbol,
// also where the file has assembly and its object file is the assembler's:
// with a statement of assembly at file scope it has the sections and the
// symbols that it has without, and those of the statement.
func TestMacOSAsmUnitStrings(t *testing.T) {
	const c = "int puts(const char *);\nstatic const int k[2] = {1, 2};\nint f(void) { puts(\"abc\"); return k[1]; }\n"
	outline := func(text string) (kept []string) {
		obj, said := macAsmGaston(t, filepath.Join(tree(t, map[string]string{"a.c": text}), "a.c"))
		if obj == nil || said != "" {
			t.Fatalf("gaston says:\n%s", said)
		}
		for _, line := range macAsmOutline(t, obj) {
			if strings.HasPrefix(line, "section ") || strings.HasPrefix(line, "symbol ") {
				kept = append(kept, line)
			}
		}
		return kept
	}
	without := outline(c)
	if !slices.Contains(without, "section __TEXT,__cstring flags 0x2") {
		t.Errorf("the C file alone has no section of strings:\n%s", strings.Join(without, "\n"))
	}
	with := outline(c + `__asm__(".data\n_q: .long 1\n.text");` + "\n")
	want := append(slices.Clone(without), "section __DATA,__data flags 0x0", "symbol _q type 0x0e desc 0x0000")
	sort.Strings(want)
	if !slices.Equal(with, want) {
		t.Errorf("with assembly the object file has\n%s\nwant\n%s", strings.Join(with, "\n"), strings.Join(want, "\n"))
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
		t.Run(tt.body, func(t *testing.T) {
			t.Parallel()
			dir := tree(t, map[string]string{"a.c": "long g = 5;\nlong f(long x) { " + tt.body + " }\n"})
			r := runIn(t, dir, driverBin(t), macTarget, "-c", "a.c")
			if (r.status == 0) != tt.ok || tt.want == "" && r.stderr != "" || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("exit %d\n%s\nwant %q", r.status, r.stderr, tt.want)
			}
		})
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
// libffi's has directives for the unwinder (GAST-160).
//
// The sources are not in the repository: the test wants them where
// third-party/programs/fetch.sh puts them, or under $GASTON_ASM_SOURCES, and
// is skipped without them; on a Mac the workflow fetches them.
func TestMacOSAsmPackages(t *testing.T) {
	llvmTool(t, "clang")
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
			t.Run(f.out, func(t *testing.T) {
				t.Parallel()
				cmd := exec.Command("perl", filepath.Join(src, "crypto", f.script), "ios64", f.out)
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("perl %s: %v\n%s", f.script, err, out)
				}
				macAsmBoth(t, filepath.Join(dir, f.out), "-I"+filepath.Join(src, "crypto"), "-I"+filepath.Join(src, "include"))
			})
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
				t.Run(op, func(t *testing.T) {
					t.Parallel()
					r := runIn(t, filepath.Join(dir, "mpn"), "m4", "-DHAVE_CONFIG_H", "-D__GMP_WITHIN_GMP", "-DOPERATION_"+op, "-DPIC",
						filepath.Join(src, "mpn/arm64", f.file+".asm"))
					if r.status != 0 {
						t.Fatalf("m4 %s for %s: exit %d\n%s", f.file, op, r.status, r.stderr)
					}
					file := filepath.Join(dir, "mpn", op+".s")
					if err := os.WriteFile(file, []byte(r.stdout), 0o644); err != nil {
						t.Fatal(err)
					}
					macAsmBoth(t, file)
				})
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
		macAsmBoth(t, filepath.Join(src, "src/aarch64/sysv.S"),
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
	f := checkMacProgram(t, im, data).file

	// run_main.c has a weak weak_pick and run_asm.s the one that counts. The
	// call in C and the call in assembly both reach that one: it is the
	// one that loads 2, and two calls of the program go to it.
	text := f.Section("__text")
	if text == nil || f.Symtab == nil {
		t.Fatal("the program has no __text or no table of symbols")
	}
	code, err := text.Data()
	if err != nil {
		t.Fatal(err)
	}
	picked := uint64(0)
	for _, sym := range f.Symtab.Syms {
		if sym.Name == "_weak_pick" {
			picked = sym.Value
		}
	}
	if at := picked - text.Addr; picked < text.Addr || at+4 > uint64(len(code)) || binary.LittleEndian.Uint32(code[at:]) != 0xD2800040 {
		t.Fatalf("_weak_pick is at %#x, which is not the definition of run_asm.s (mov x0, #2)", picked)
	}
	calls := 0
	for at := 0; at+4 <= len(code); at += 4 {
		word := binary.LittleEndian.Uint32(code[at:])
		if to := text.Addr + uint64(at) + uint64(int64(int32(word<<6))>>4); word>>26 == 0x25 && to == picked {
			calls++
		}
	}
	if calls != 2 {
		t.Errorf("%d calls go to the _weak_pick of run_asm.s, want 2: the one of the C code and the one of its assembly", calls)
	}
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
