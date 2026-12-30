package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// macld_test.go: what the linker for macOS reads (GAST-153).
//
// The files that it reads are made here, on Linux: by gaston, and by clang
// and LLVM's tools for Mach-O (apt-get install clang lld llvm), which make
// the object files, archives and libraries of macOS on any host. What the
// reader says of a file is compared with what LLVM's tools say of it, or
// with a list. The tests that need a Mac read what Apple's tools make, and
// the SDK.

// llvmTool finds a tool of LLVM, which Ubuntu installs with the version in
// the name. Without it the test is skipped, or fails where
// GASTON_REQUIRE_CLANG says that it is to be there.
func llvmTool(t *testing.T, name string) string {
	t.Helper()
	if path := llvmToolOrNone(name); path != "" {
		return path
	}
	if os.Getenv("GASTON_REQUIRE_CLANG") != "" {
		t.Fatalf("GASTON_REQUIRE_CLANG is set, and %s is not in PATH", name)
	}
	t.Skipf("needs %s", name)
	return ""
}

// llvmToolOrNone is the path of a tool of LLVM on this host, "" if it has
// none. Xcode has LLVM's nm and objdump under the plain names.
func llvmToolOrNone(name string) string {
	if apple, ok := map[string]string{"llvm-nm": "nm", "llvm-objdump": "objdump"}[name]; ok && checkMac() {
		name = apple
	}
	for _, suffix := range []string{"", "-20", "-19", "-18", "-17", "-16"} {
		if path, err := exec.LookPath(name + suffix); err == nil {
			return path
		}
	}
	return ""
}

// clangMachO compiles or assembles src for macOS with clang.
func clangMachO(t *testing.T, src, obj string, args ...string) {
	t.Helper()
	llvmTool(t, "clang")
	if err := clangRuns(append([]string{macTarget, "-c", "-w", "-o", obj, src}, args...)...); err != nil {
		t.Fatal(err)
	}
}

// symbolLines says of each symbol of obj what "llvm-nm -m -p" says of it,
// with the parts in one order.
func symbolLines(obj *macObject) []string {
	var lines []string
	for _, s := range obj.syms {
		if s.name == "" && s.kind == macAbsolute {
			continue
		}
		lines = append(lines, symbolLine(s))
	}
	return lines
}

func symbolLine(s *macSymbol) string {
	place, addr := "", fmt.Sprintf("%016x", s.value)
	switch s.kind {
	case macUndefined:
		place, addr = "undefined", ""
	case macCommon:
		place = fmt.Sprintf("common align %d", s.align)
	case macAbsolute:
		place = "absolute"
	case macDefined:
		place, addr = s.sect.String(), fmt.Sprintf("%016x", s.sect.addr+s.value)
	}
	line := fmt.Sprintf("%-16s (%s)", addr, place)
	if s.weakDef || s.weakRef {
		line += " weak"
	}
	switch {
	case s.privateExt:
		line += " private external"
	case s.ext:
		line += " external"
	default:
		line += " non-external"
	}
	if s.noDeadStrip {
		line += " [no dead strip]"
	}
	if s.altEntry {
		line += " [alt entry]"
	}
	return line + " " + s.name
}

// nmLines is what llvm-nm says of the symbols of a file, as symbolLines.
func nmLines(t *testing.T, path string) []string {
	t.Helper()
	out, err := exec.Command(llvmTool(t, "llvm-nm"), "-m", "-p", path).CombinedOutput()
	if err != nil {
		t.Fatalf("llvm-nm %s: %v\n%s", path, err, out)
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		addr, rest := strings.TrimSpace(line[:16]), strings.TrimSpace(line[16:])
		end := strings.Index(rest, ")")
		place, rest := rest[1:end], strings.TrimSpace(rest[end+1:])
		if place == "common" {
			// "(common) (alignment 2^2)"; an alignment of 1 is not said.
			var log uint
			if end = strings.Index(rest, ")"); strings.HasPrefix(rest, "(alignment") && end > 0 {
				fmt.Sscanf(rest[:end], "(alignment 2^%d", &log)
				rest = strings.TrimSpace(rest[end+1:])
			}
			place = fmt.Sprintf("common align %d", 1<<log)
		}
		words := strings.Fields(rest)
		if len(words) == 0 {
			t.Fatalf("llvm-nm %s: a line that is not understood: %q", path, line)
		}
		name := words[len(words)-1]
		rest = " " + strings.Join(words[:len(words)-1], " ") + " "
		l := fmt.Sprintf("%-16s (%s)", addr, place)
		if strings.Contains(rest, " weak ") {
			l += " weak"
		}
		switch {
		case strings.Contains(rest, " private external "):
			l += " private external"
		case strings.Contains(rest, " non-external "):
			l += " non-external"
		default:
			l += " external"
		}
		if strings.Contains(rest, "[no dead strip]") {
			l += " [no dead strip]"
		}
		if strings.Contains(rest, "[alt entry]") {
			l += " [alt entry]"
		}
		lines = append(lines, l+" "+name)
	}
	return lines
}

// relocLines says each reference of obj on a line: the section, where in
// it, the relocation, and what it is to. The addend of a pointer is the
// number in the data, which no tool prints: the lines have it apart, in
// brackets, and a comparison with a tool leaves it out.
func relocLines(obj *macObject, dataAddends bool) []string {
	var lines []string
	for _, sec := range obj.sections {
		for _, r := range sec.relocs {
			to := ""
			switch {
			case r.sym != nil:
				to = r.sym.name
			case r.sect != nil:
				to = r.sect.name
			}
			inData := r.kind == machoRelUnsigned || r.kind == machoRelPointerToGot
			if r.sect != nil && dataAddends {
				to += fmt.Sprintf("+%#x", r.addend)
			} else if r.addend != 0 && (!inData || dataAddends) {
				to += fmt.Sprintf("%+d", r.addend)
			}
			if r.minus != nil {
				to += " - " + r.minus.name
			}
			line := fmt.Sprintf("%s %08x %s %s", sec, r.offset, strings.TrimPrefix(machoRelName(r.kind), "ARM64_RELOC_"), to)
			if dataAddends {
				line += fmt.Sprintf(" (%d bytes", r.size)
				if r.pcrel {
					line += ", pcrel"
				}
				line += ")"
			}
			lines = append(lines, line)
		}
	}
	return lines
}

// objdumpRelocLines is what "llvm-objdump -r" says of the relocations of a
// file, as relocLines without the addends of data. The tool prints the
// relocations as the file has them: an addend, and the symbol that is
// subtracted, are lines of their own before the relocation they belong to.
func objdumpRelocLines(t *testing.T, path string, obj *macObject) []string {
	t.Helper()
	out, err := exec.Command(llvmTool(t, "llvm-objdump"), "-r", path).CombinedOutput()
	if err != nil {
		t.Fatalf("llvm-objdump -r %s: %v\n%s", path, err, out)
	}
	// The tool names a section without its segment, and the file can have
	// two of a name: they come in the order of the file.
	var withRelocs []*macSection
	for _, s := range obj.sections {
		if len(s.relocs) > 0 {
			withRelocs = append(withRelocs, s)
		}
	}
	var lines []string
	sec, addend, minus := "", "", ""
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		switch {
		case strings.HasPrefix(line, "RELOCATION RECORDS FOR ["):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "RELOCATION RECORDS FOR ["), "]:")
			if len(withRelocs) == 0 || withRelocs[0].name != name {
				t.Fatalf("%s: llvm-objdump has relocations for %s, and the reader has none there", path, name)
			}
			sec, withRelocs = withRelocs[0].String(), withRelocs[1:]
		case len(f) != 3 || !strings.HasPrefix(f[1], "ARM64_RELOC_"):
		case f[1] == "ARM64_RELOC_ADDEND":
			var n int64
			fmt.Sscanf(f[2], "0x%x", &n)
			if n >= 1<<23 {
				n -= 1 << 24
			}
			addend = fmt.Sprintf("%+d", n)
		case f[1] == "ARM64_RELOC_SUBTRACTOR":
			minus = " - " + f[2]
		default:
			var off uint64
			fmt.Sscanf(f[0], "%x", &off)
			lines = append(lines, fmt.Sprintf("%s %08x %s %s%s%s", sec, off, strings.TrimPrefix(f[1], "ARM64_RELOC_"), f[2], addend, minus))
			addend, minus = "", ""
		}
	}
	return lines
}

// sameLines compares two lists of lines as sets.
func sameLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	got, want = append([]string{}, got...), append([]string{}, want...)
	sort.Strings(got)
	sort.Strings(want)
	if d := diffLists(got, want); d != "" {
		t.Errorf("%s:\n%s", what, d)
	}
}

// diffLists is the lines that only one of two sorted lists has.
func diffLists(got, want []string) string {
	var b strings.Builder
	i, j := 0, 0
	for i < len(got) || j < len(want) {
		switch {
		case j == len(want) || i < len(got) && got[i] < want[j]:
			fmt.Fprintf(&b, "  the reader only: %s\n", got[i])
			i++
		case i == len(got) || want[j] < got[i]:
			fmt.Fprintf(&b, "  wanted:          %s\n", want[j])
			j++
		default:
			i++
			j++
		}
	}
	return b.String()
}

// TestMacOSReadAssembly: the reader, on a file that has each thing which a
// file can say and a compiler of C does not write.
func TestMacOSReadAssembly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reader.o")
	clangMachO(t, "testdata/mac/ld/reader.s", path)
	obj, err := loadMacObject(path)
	if err != nil {
		t.Fatal(err)
	}
	sameLines(t, "the symbols, and what llvm-nm says", symbolLines(obj), nmLines(t, path))
	// Each line is what reader.s says, read by hand. The label without a
	// name of its own, Lunnamed, is 16 bytes after _data_b.
	sameLines(t, "the relocations", relocLines(obj, true), []string{
		"__TEXT,__text 00000000 PAGE21 _data_b (4 bytes, pcrel)",
		"__TEXT,__text 00000004 PAGEOFF12 _data_b (4 bytes)",
		"__TEXT,__text 00000008 PAGE21 _data_b+4660 (4 bytes, pcrel)",
		"__TEXT,__text 0000000c PAGEOFF12 _data_b+4660 (4 bytes)",
		"__TEXT,__text 00000010 BRANCH26 _far+16 (4 bytes, pcrel)",
		"__TEXT,__text 00000014 GOT_LOAD_PAGE21 _got_one (4 bytes, pcrel)",
		"__TEXT,__text 00000018 GOT_LOAD_PAGEOFF12 _got_one (4 bytes)",
		"__TEXT,__text 0000001c TLVP_LOAD_PAGE21 _tlv (4 bytes, pcrel)",
		"__TEXT,__text 00000020 TLVP_LOAD_PAGEOFF12 _tlv (4 bytes)",
		"__DATA,__data 00000000 UNSIGNED _data_b - _data_a (8 bytes)",
		"__DATA,__data 00000008 UNSIGNED _data_b+24 - _data_a (8 bytes)",
		"__DATA,__data 00000010 UNSIGNED _data_a - _data_b (4 bytes)",
		"__DATA,__data 00000014 POINTER_TO_GOT _got_one (4 bytes, pcrel)",
		"__DATA,__data 00000018 POINTER_TO_GOT _got_one (8 bytes)",
		"__DATA,__data 00000020 UNSIGNED _far-5 (8 bytes)",
		"__DATA,__data 00000028 UNSIGNED _data_b+16 (8 bytes)",
		"__DATA,__data 00000030 UNSIGNED _data_b+19 (8 bytes)",
		"__DATA,__data 00000058 UNSIGNED _maybe (8 bytes)",
	})
	var sections []string
	for _, s := range obj.sections {
		sections = append(sections, fmt.Sprintf("%s %d bytes, aligned %d, zeros %v", s, s.size, s.align, s.zerofill()))
	}
	sameLines(t, "the sections", sections, []string{
		"__TEXT,__text 44 bytes, aligned 4, zeros false",
		"__DATA,__data 96 bytes, aligned 8, zeros false",
		"__DATA,__mine 8 bytes, aligned 1, zeros false",
		"__DATA,__bss 64 bytes, aligned 16, zeros true",
	})
	if got := fmt.Sprint(obj.libraries); got != "[[-lz] [-framework CoreFoundation]]" {
		t.Errorf("the libraries that the file asks for are %s", got)
	}
	// An assembler says MH_SUBSECTIONS_VIA_SYMBOLS only where the source
	// does; a compiler always does.
	if obj.subsections || obj.minOS != 13<<16 || len(obj.unsupported) > 0 {
		t.Errorf("subsections %v, the oldest system %#x, unsupported %v", obj.subsections, obj.minOS, obj.unsupported)
	}
}

// TestMacOSReadObjects: the reader, on the object files that gaston and
// clang write for the programs of the other tests of macOS: the symbols are
// the ones that llvm-nm lists and the relocations the ones that llvm-objdump
// lists, with the addends of code where they belong.
func TestMacOSReadObjects(t *testing.T) {
	srcs := []string{"testdata/mac/ld/reader.c", "testdata/mac/object.c", "testdata/mac/chars.c", "testdata/mac/nested.c"}
	for _, pair := range macInteropPrograms() {
		srcs = append(srcs, pair...)
	}
	dir := t.TempDir()
	ccs := []abiCC{abiGastonMachO(t), abiClangMachO("-O0", "GASTON"), abiClangMachO("-O2", "GASTON")}
	llvmTool(t, "clang")
	symbols, relocs := 0, 0
	for i, src := range srcs {
		for _, cc := range ccs {
			if cc.name != "gaston" && strings.HasSuffix(src, "nested.c") {
				continue // nested functions are GCC's
			}
			path := filepath.Join(dir, fmt.Sprintf("%d-%s.o", i, cc.name))
			if err := cc.compile(src, path); err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			obj, err := loadMacObject(path)
			if err != nil {
				t.Errorf("%s by %s: %v", src, cc.name, err)
				continue
			}
			what := src + " by " + cc.name
			sameLines(t, what+": the symbols, and what llvm-nm says", symbolLines(obj), nmLines(t, path))
			sameLines(t, what+": the relocations, and what llvm-objdump says", relocLines(obj, false), objdumpRelocLines(t, path, obj))
			if obj.subsections != (cc.name != "gaston") || obj.minOS != 13<<16 || len(obj.unsupported) > 0 {
				t.Errorf("%s: subsections %v, the oldest system %#x, unsupported %v", what, obj.subsections, obj.minOS, obj.unsupported)
			}
			symbols += len(obj.syms)
			for _, s := range obj.sections {
				relocs += len(s.relocs)
			}
		}
	}
	t.Logf("%d files, %d symbols, %d relocations", len(srcs), symbols, relocs)

	// Tentative definitions, which clang writes with -fcommon: a size and
	// an alignment in place of an address.
	common := filepath.Join(dir, "common.c")
	if err := os.WriteFile(common, []byte("char one;\nint four;\ndouble eight[3];\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clangMachO(t, common, common+".o", "-fcommon")
	if obj, err := loadMacObject(common + ".o"); err != nil {
		t.Error(err)
	} else {
		sameLines(t, "tentative definitions, and what llvm-nm says", symbolLines(obj), nmLines(t, common+".o"))
		var sizes []string
		for _, s := range obj.syms {
			if s.kind == macCommon {
				sizes = append(sizes, fmt.Sprintf("%s %d bytes, aligned %d", s.name, s.value, s.align))
			}
		}
		sameLines(t, "tentative definitions", sizes, []string{"_one 1 bytes, aligned 1", "_four 4 bytes, aligned 4", "_eight 24 bytes, aligned 8"})
	}

	// The addends of data, which no tool prints, of reader.c.
	for _, cc := range ccs {
		path := filepath.Join(dir, "0-"+cc.name+".o")
		obj, err := loadMacObject(path)
		if err != nil {
			continue
		}
		var data []string
		for _, line := range relocLines(obj, true) {
			if f := strings.Fields(line); f[2] == "UNSIGNED" && strings.Contains(f[3], "_arr") {
				data = append(data, strings.Join(f[2:], " "))
			}
		}
		sameLines(t, "reader.c by "+cc.name+": the pointers into arr", data,
			[]string{"UNSIGNED _arr+12 (8 bytes)", "UNSIGNED _arr-8 (8 bytes)"})
	}
}

// TestMacOSReadNotAnObject: what is no object file of macOS, and why.
func TestMacOSReadNotAnObject(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": "int f(void) { return 1; }\n", "text.o": "not an object\n", "empty.o": ""})
	bin := driverBin(t)
	if r := runIn(t, dir, bin, "-c", "a.c", "-o", "elf.o"); r.status != 0 {
		t.Fatalf("gaston -c: %s", r.stderr)
	}
	if r := runIn(t, dir, bin, macTarget, "-c", "a.c", "-o", "mac.o"); r.status != 0 {
		t.Fatalf("gaston -c: %s", r.stderr)
	}
	mac, err := os.ReadFile(filepath.Join(dir, "mac.o"))
	if err != nil {
		t.Fatal(err)
	}
	// The same file for other machines and systems: the header's fields.
	variant := func(name string, change func(b []byte)) {
		b := append([]byte{}, mac...)
		change(b)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	variant("x86.o", func(b []byte) { b[4], b[7] = 7, 1 }) // CPU_TYPE_X86_64
	variant("arm64e.o", func(b []byte) { b[8] = 2 })       // CPU_SUBTYPE_ARM64E
	variant("dylib.o", func(b []byte) { b[12] = 6 })       // MH_DYLIB
	variant("cut.o", func(b []byte) { copy(b[len(b)/2:], make([]byte, len(b))) })
	for _, tt := range []struct{ file, want string }{
		{"elf.o", "is an ELF file, which is of Linux: compile it with --target=arm64-apple-macos"},
		{"text.o", "is not a Mach-O object file"},
		{"empty.o", "is not an object file"},
		{"x86.o", "is for CpuAmd64, not for arm64"},
		{"arm64e.o", "is for arm64e"},
		{"dylib.o", "is not an object file (its type is Dylib)"},
		{"nothere.o", "no such file"},
	} {
		_, err := loadMacObject(filepath.Join(dir, tt.file))
		if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), tt.file) {
			t.Errorf("%s: the error is %v, want %q in it and the name of the file", tt.file, err, tt.want)
		}
	}
	// One that is cut short is an error, of whatever kind, and no crash.
	for n := 0; n < len(mac); n += 7 {
		parseMacObject("cut.o", "", mac[:n])
	}
	if _, err := loadMacObject(filepath.Join(dir, "cut.o")); err == nil {
		t.Logf("a file with zeros for its second half is read")
	}
}

// TestMacOSReadTwoSystems: an object file that is for macOS and for another
// system at once, as those of Apple's own archives are (libclang_rt.osx.a is
// for macOS and Mac Catalyst), is one for macOS, whichever comes first; one
// for the other system alone is not.
func TestMacOSReadTwoSystems(t *testing.T) {
	llvmTool(t, "clang")
	const catalyst = "arm64-apple-ios15.0-macabi"
	dir := tree(t, map[string]string{"a.c": "int f(void) { return 1; }\n"})
	object := func(name string, args ...string) (*macObject, error) {
		obj := filepath.Join(dir, name)
		if err := clangRuns(append(args, "-c", "-o", obj, filepath.Join(dir, "a.c"))...); err != nil {
			t.Fatal(err)
		}
		return loadMacObject(obj)
	}
	for name, args := range map[string][]string{
		"macos-first.o":    {macTarget, "-darwin-target-variant", catalyst},
		"catalyst-first.o": {"--target=" + catalyst, "-darwin-target-variant", strings.TrimPrefix(macTarget, "--target=")},
	} {
		obj, err := object(name, args...)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if obj.minOS != machoVersion(osVersion{13, 0, 0}) {
			t.Errorf("%s: it is for macOS from %#x on, want 13.0", name, obj.minOS)
		}
	}
	if _, err := object("catalyst.o", "--target="+catalyst); err == nil || !strings.Contains(err.Error(), "was compiled for Mac Catalyst, not for macOS") {
		t.Errorf("an object file for Mac Catalyst alone: the error is %v", err)
	}

	// The same for a library, which LLVM's linker makes of them.
	ld := llvmToolOrNone("ld64.lld")
	if ld == "" {
		return
	}
	library := func(name, obj string, systems ...string) *macLibrary {
		args := []string{"-arch", "arm64", "-dylib", "-install_name", "/opt/test/" + name, "-o", filepath.Join(dir, name), filepath.Join(dir, obj)}
		for _, system := range systems {
			version := map[string]string{"macos": "13.0", "mac-catalyst": "15.0"}[system]
			args = append(args, "-platform_version", system, version, version)
		}
		if out, err := exec.Command(ld, args...).CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("ld64.lld %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		lib, err := loadMacDylib(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return lib
	}
	if !library("both.dylib", "macos-first.o", "macos", "mac-catalyst").forMacOS {
		t.Error("a library for macOS and Mac Catalyst is taken for one that is not for macOS")
	}
	if library("catalyst.dylib", "catalyst.o", "mac-catalyst").forMacOS {
		t.Error("a library for Mac Catalyst alone is taken for one of macOS")
	}
}

// archiveSources are the members of the archives of the tests, in order.
var archiveSources = []string{"ar_first", "ar_a_member_with_a_name_longer_than_any_header_takes", "ar_unused"}

// archiveWant is what an archive of archiveSources has: the members, and for
// each symbol the first member that defines it.
var archiveWant = []string{
	"member ar_first.o", "member ar_a_member_with_a_name_longer_than_any_header_takes.o", "member ar_unused.o",
	"_from_first in ar_first.o", "_shared_counter in ar_first.o", "_weakly in ar_first.o", "_hidden_helper in ar_first.o",
	"_uses in ar_first.o", "_never_called in ar_unused.o", "_tentative_one in ar_first.o",
	"_a_member_with_a_name_longer_than_any_header_takes in ar_a_member_with_a_name_longer_than_any_header_takes.o",
}

// archiveLines says what the reader found in an archive: each member, and
// for each symbol the member that is taken for it.
func archiveLines(ar *macArchive) []string {
	var lines []string
	for _, m := range ar.members {
		if m.obj == nil {
			lines = append(lines, "member "+m.name+": "+m.err.Error())
			continue
		}
		lines = append(lines, "member "+m.name)
	}
	for name, m := range ar.defs {
		lines = append(lines, name+" in "+m.name)
	}
	sort.Strings(lines)
	return lines
}

// TestMacOSArchives: the archives of macOS. gaston reads what each tool of
// LLVM writes, in each of its forms, and finds the same in all of them; what
// gaston writes, LLVM's tools read and its linker for macOS links.
func TestMacOSArchives(t *testing.T) {
	dir := t.TempDir()
	bin := driverBin(t)
	llvmAr, libtool, nm, ld := llvmTool(t, "llvm-ar"), llvmTool(t, "llvm-libtool-darwin"), llvmTool(t, "llvm-nm"), llvmTool(t, "ld64.lld")
	run := func(name string, args ...string) string {
		t.Helper()
		r := runIn(t, dir, name, args...)
		if r.status != 0 || r.stderr != "" {
			t.Fatalf("%s %s: status %d\n%s", filepath.Base(name), strings.Join(args, " "), r.status, r.stderr)
		}
		return r.stdout
	}
	want := archiveWant
	for _, cc := range []abiCC{abiGastonMachO(t), abiClangMachO("-O1")} {
		sub := filepath.Join(dir, cc.name)
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		var objs []string
		for _, name := range archiveSources {
			obj := filepath.Join(sub, name+".o")
			if err := cc.compile("testdata/mac/ld/"+name+".c", obj); err != nil {
				t.Fatal(err)
			}
			objs = append(objs, obj)
		}
		main := filepath.Join(sub, "ar_main.o")
		if err := cc.compile("testdata/mac/ld/ar_main.c", main); err != nil {
			t.Fatal(err)
		}
		archives := map[string]string{}
		for _, how := range []struct {
			name string
			make func(out string)
		}{
			{"gaston -ar", func(out string) { run(bin, append([]string{"-ar", "-o", out}, objs...)...) }},
			{"llvm-ar darwin", func(out string) { run(llvmAr, append([]string{"rcs", "--format=darwin", out}, objs...)...) }},
			{"llvm-ar bsd", func(out string) { run(llvmAr, append([]string{"rcs", "--format=bsd", out}, objs...)...) }},
			{"llvm-ar gnu", func(out string) { run(llvmAr, append([]string{"rcs", "--format=gnu", out}, objs...)...) }},
			{"llvm-ar without a table", func(out string) { run(llvmAr, append([]string{"rcS", "--format=darwin", out}, objs...)...) }},
			{"llvm-libtool-darwin", func(out string) { run(libtool, append([]string{"-static", "-o", out}, objs...)...) }},
		} {
			out := filepath.Join(sub, strings.ReplaceAll(how.name, " ", "_")+".a")
			how.make(out)
			archives[how.name] = out
			ar, err := loadMacArchive(out)
			if err != nil {
				t.Errorf("%s of %s: %v", how.name, cc.name, err)
				continue
			}
			sameLines(t, how.name+" of "+cc.name+"'s objects", archiveLines(ar), want)
			for _, m := range ar.members {
				if m.obj != nil && (m.obj.archive != out || m.obj.name() != out+"("+m.name+")") {
					t.Errorf("%s: the member %s is named %s", how.name, m.name, m.obj.name())
				}
			}
		}

		// What gaston wrote, read by LLVM: the members, the table, and a
		// link that takes two of the three members.
		mine := archives["gaston -ar"]
		if got, want := run(llvmAr, "t", mine), "ar_first.o\nar_a_member_with_a_name_longer_than_any_header_takes.o\nar_unused.o\n"; got != want {
			t.Errorf("llvm-ar t of gaston's archive of %s's objects:\n%s", cc.name, got)
		}
		table := run(nm, "--print-armap", mine)
		table, _, _ = strings.Cut(table, "\n\n")
		var listed []string
		listed = append(listed, strings.Split(table, "\n")[1:]...)
		// The table has each definition, also the second of a name; who
		// links takes the first.
		sameLines(t, "the table of gaston's archive of "+cc.name+"'s objects, as llvm-nm reads it", listed,
			append([]string{"_from_first in ar_unused.o"}, want[3:]...))
		prog := filepath.Join(sub, "prog")
		run(ld, "-arch", "arm64", "-platform_version", "macos", "13.0", "13.0", "-e", "_main", "-o", prog, main, mine)
		syms := run(nm, prog)
		for name, linked := range map[string]bool{"_from_first": true, "_shared_counter": true, "_never_called": false,
			"_a_member_with_a_name_longer_than_any_header_takes": true} {
			if strings.Contains(syms, " "+name+"\n") != linked {
				t.Errorf("%s's objects: the program linked from gaston's archive has %s: %v, want %v", cc.name, name, !linked, linked)
			}
		}
		// gaston writes the same bytes each time, with no date in them.
		again := filepath.Join(sub, "again.a")
		run(bin, append([]string{"-ar", "-o", again}, objs...)...)
		a, _ := os.ReadFile(mine)
		b, _ := os.ReadFile(again)
		if string(a) != string(b) || len(a) == 0 {
			t.Errorf("gaston -ar wrote two archives of the same files that differ")
		}
	}

	// What is no archive of object files of macOS.
	files := tree(t, map[string]string{"a.c": "int f(void) { return 1; }\n", "notes.txt": "a member that is no object file\n"})
	run2 := func(args ...string) ran { return runIn(t, files, bin, args...) }
	if r := run2("-c", "a.c", "-o", "elf.o"); r.status != 0 {
		t.Fatal(r.stderr)
	}
	if r := run2(macTarget, "-c", "a.c", "-o", "mac.o"); r.status != 0 {
		t.Fatal(r.stderr)
	}
	if r := run2("-ar", "-o", "mixed.a", "mac.o", "elf.o"); r.status != 1 || !strings.Contains(r.stderr, "object files of macOS and others in one archive") {
		t.Errorf("gaston -ar of an object file of macOS and one of Linux: status %d, %q", r.status, r.stderr)
	}
	// llvm-ar puts anything into an archive. The member that is no object
	// file defines nothing, and the reader keeps why.
	odd := filepath.Join(files, "odd.a")
	run(llvmAr, "rcs", "--format=darwin", odd, filepath.Join(files, "mac.o"), filepath.Join(files, "notes.txt"), filepath.Join(files, "elf.o"))
	ar, err := loadMacArchive(odd)
	if err != nil {
		t.Fatal(err)
	}
	sameLines(t, "an archive with members that are no object files of macOS", archiveLines(ar), []string{
		"member mac.o", "_f in mac.o",
		"member notes.txt: linker: " + odd + "(notes.txt): is not a Mach-O object file",
		"member elf.o: linker: " + odd + "(elf.o): is an ELF file, which is of Linux: compile it with --target=arm64-apple-macos",
	})
	if _, err := loadMacArchive(filepath.Join(files, "mac.o")); err == nil || !strings.Contains(err.Error(), "not an ar archive") {
		t.Errorf("an object file read as an archive: %v", err)
	}
}

// libraryLines says what the reader found of a library and of those that
// its file describes after it.
func libraryLines(lib *macLibrary) []string {
	var lines []string
	for _, l := range append([]*macLibrary{lib}, lib.inner...) {
		v := func(n uint32) string { return fmt.Sprintf("%d.%d.%d", n>>16, n>>8&0xff, n&0xff) }
		lines = append(lines, fmt.Sprintf("%s: version %s, compatible from %s, for macOS %v", l.installName, v(l.currentVersion), v(l.compatVersion), l.forMacOS))
		for _, r := range l.reexportNames {
			lines = append(lines, l.installName+": hands on "+r)
		}
		for name, e := range l.exports {
			line := l.installName + ": " + name
			if e&macExportWeak != 0 {
				line += " (weak)"
			}
			if e&macExportTLV != 0 {
				line += " (thread-local)"
			}
			lines = append(lines, line)
		}
	}
	sort.Strings(lines)
	return lines
}

const macTestSDK = "testdata/mac/ld/sdk"

// TestMacOSTBD: the text files that describe the libraries of the system,
// in both of their forms. The files are the tests' own, written as the SDK
// writes its own; LLVM's tool for them turns each into the other form, and
// the reader finds the same in both.
func TestMacOSTBD(t *testing.T) {
	system := "/usr/lib/libSystem.B.dylib"
	c, m, k, d := "/usr/lib/system/libsystem_c.dylib", "/usr/lib/system/libsystem_m.dylib", "/usr/lib/system/libsystem_kernel.dylib", "/usr/lib/system/libsystem_deeper.dylib"
	want := map[string][]string{
		"usr/lib/libSystem.tbd": {
			system + ": version 1351.0.2, compatible from 1.0.0, for macOS true",
			system + ": hands on " + c, system + ": hands on " + m, system + ": hands on " + k, system + ": hands on /usr/lib/libpublic.dylib",
			system + ": ___crashreporter_info__", system + ": _libSystem_init_after_boot_tasks_4launchd", system + ": _mach_init_routine",
			c + ": version 1698.100.8, compatible from 1.0.0, for macOS true",
			c + ": $ld$weak$os10.11$_basename_r", c + ": _printf", c + ": _puts", c + ": _fopen", c + ": _fopen$DARWIN_EXTSN", c + ": _malloc",
			c + ": _free", c + ": _exit", c + ": ___stdoutp", c + ": _environ", c + ": _strlen",
			c + ": _weak_in_libc (weak)", c + ": _tls_in_libc (thread-local)",
			m + ": version 3291.100.4, compatible from 1.0.0, for macOS true", m + ": _sin", m + ": _cos", m + ": _sqrt",
			k + ": version 1.0.0, compatible from 1.0.0, for macOS true", k + ": hands on " + d, k + ": _write", k + ": _read",
			d + ": version 1.0.0, compatible from 1.0.0, for macOS true", d + ": _deep_down",
			d + ": _OBJC_CLASS_$_Thing", d + ": _OBJC_METACLASS_$_Thing",
		},
		"usr/lib/libpublic.tbd": {
			"/usr/lib/libpublic.dylib: version 7.2.1, compatible from 1.5.0, for macOS true",
			"/usr/lib/libpublic.dylib: hands on /usr/lib/libpublic_inner.dylib",
			"/usr/lib/libpublic.dylib: _public_var", "/usr/lib/libpublic.dylib: _public_tls (thread-local)",
			"/usr/lib/libpublic.dylib: _public_fn", "/usr/lib/libpublic.dylib: _public_weak (weak)",
			"/usr/lib/libpublic.dylib: _handed_on_one_by_one",
			"/usr/lib/libpublic_inner.dylib: version 1.0.0, compatible from 1.0.0, for macOS true",
			"/usr/lib/libpublic_inner.dylib: _public_inner_fn",
			"/usr/lib/libpublic_inner.dylib: _OBJC_CLASS_$_Inner", "/usr/lib/libpublic_inner.dylib: _OBJC_METACLASS_$_Inner",
		},
		"System/Library/Frameworks/Tiny.framework/Tiny.tbd": {
			"/System/Library/Frameworks/Tiny.framework/Versions/A/Tiny: version 3.0.0, compatible from 2.0.0, for macOS true",
			"/System/Library/Frameworks/Tiny.framework/Versions/A/Tiny: _tiny_fn",
			"/System/Library/Frameworks/Tiny.framework/Versions/A/Tiny: _printf",
		},
		"usr/local/lib/libintel.tbd": {"/usr/local/lib/libintel.dylib: version 1.0.0, compatible from 1.0.0, for macOS false"},
	}
	dir := t.TempDir()
	for name, lines := range want {
		path := filepath.Join(macTestSDK, name)
		lib, err := loadMacTBD(path)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		sameLines(t, name, libraryLines(lib), lines)
		if !lib.forMacOS {
			continue // LLVM's tool has nothing to take out of it for arm64
		}
		// The same file in each form, as LLVM writes it.
		tapi := llvmTool(t, "llvm-readtapi")
		for _, form := range []string{"tbd-v4", "tbd-v5"} {
			out := filepath.Join(dir, form+"-"+filepath.Base(name))
			if b, err := exec.Command(tapi, "-extract", "--arch=arm64", path, "--filetype="+form, "-o", out).CombinedOutput(); err != nil {
				t.Fatalf("llvm-readtapi %s: %v\n%s", name, err, b)
			}
			lib, err := loadMacTBD(out)
			if err != nil {
				t.Errorf("%s as LLVM writes it in %s: %v", name, form, err)
				continue
			}
			sameLines(t, name+" as LLVM writes it in "+form, libraryLines(lib), lines)
		}
	}

	for _, tt := range []struct{ text, want string }{
		{"", "describes no library"},
		{"int main(void) { return 0; }\n", `does not begin with "--- !tapi-tbd"`},
		{"--- !tapi-tbd-v3\narchs: [ x86_64 ]\ninstall-name: /usr/lib/libold.dylib\n...\n", "version of the format before 4"},
		{"--- !tapi-tbd\ntbd-version: 6\ninstall-name: /usr/lib/libnew.dylib\n", `version "6" of the format`},
		{"--- !tapi-tbd\ntbd-version: 4\ntargets: [ arm64-macos ]\n", "a library without an install name"},
		{"--- !tapi-tbd\ntbd-version: 4\ntargets: [ arm64-macos,\n  x86_64-macos\n", "line 3: a list that is not closed"},
		{"--- !tapi-tbd\ntbd-version: 4\n   targets: [ arm64-macos ]\n", "line 3: indented by 3, where 0 is expected"},
		{"--- !tapi-tbd\ntbd-version: 4\nexports:\n  - targets: [ arm64-macos ]\n    just some words\n", "line 5: no key"},
		{`{"tapi_tbd_version": 5}`, "version 5 of the format in JSON: gaston reads version 5"},
		{`{"tapi_tbd_version": 6, "main_library": {}}`, "version 6 of the format in JSON"},
		{`{"tapi_tbd_version": 5, "main_library": {`, "is no .tbd file"},
		{`{"tapi_tbd_version": 5, "main_library": {"target_info": [{"target": "arm64-macos"}]}}`, "a library without an install name"},
	} {
		if _, err := parseMacTBD("x.tbd", []byte(tt.text)); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: the error is %v, want %q in it", tt.text, err, tt.want)
		}
	}
	// Quotes of both kinds, and a list over lines with a quote at a line's end.
	lib, err := parseMacTBD("q.tbd", []byte("--- !tapi-tbd\ntbd-version: 4\ntargets: [ arm64-macos ]\ninstall-name: \"/usr/lib/libq.dylib\"\n"+
		"exports:\n- targets: [ arm64-macos ]\n  symbols: [ 'it''s', \"a, b\", '_c$d',\n      _e,'_f' ]\n...\n"))
	if err != nil {
		t.Fatal(err)
	}
	sameLines(t, "words in quotes", libraryLines(lib), []string{
		"/usr/lib/libq.dylib: version 1.0.0, compatible from 1.0.0, for macOS true",
		"/usr/lib/libq.dylib: it's", "/usr/lib/libq.dylib: a, b", "/usr/lib/libq.dylib: _c$d", "/usr/lib/libq.dylib: _e", "/usr/lib/libq.dylib: _f",
	})
}

// macLD runs LLVM's linker for macOS.
func macLD(t *testing.T, args ...string) {
	t.Helper()
	args = append([]string{"-arch", "arm64", "-platform_version", "macos", "13.0", "13.0"}, args...)
	if out, err := exec.Command(llvmTool(t, "ld64.lld"), args...).CombinedOutput(); err != nil || len(out) > 0 {
		t.Fatalf("ld64.lld %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// testDylibs makes the two libraries of the tests in dir with LLVM's linker:
// libouter, which hands libinner on.
func testDylibs(t *testing.T, dir string, more ...string) (outer, inner string) {
	t.Helper()
	for _, name := range []string{"lib_outer", "lib_inner"} {
		clangMachO(t, "testdata/mac/ld/"+name+".c", filepath.Join(dir, name+".o"))
	}
	outer, inner = filepath.Join(dir, "libouter.dylib"), filepath.Join(dir, "libinner.dylib")
	macLD(t, "-dylib", "-install_name", "/opt/test/lib/libinner.dylib", "-o", inner, filepath.Join(dir, "lib_inner.o"))
	macLD(t, append([]string{"-dylib", "-install_name", "/opt/test/lib/libouter.1.dylib", "-current_version", "2.3.4",
		"-compatibility_version", "1.2", "-reexport_library", inner, "-undefined", "dynamic_lookup", // __tlv_bootstrap is libSystem's
		"-o", outer, filepath.Join(dir, "lib_outer.o")}, more...)...)
	return outer, inner
}

// dylibWant is what the two libraries of testDylibs say, by file.
var dylibWant = func() map[string][]string {
	o, i := "/opt/test/lib/libouter.1.dylib", "/opt/test/lib/libinner.dylib"
	return map[string][]string{
		"libouter.dylib": {
			o + ": version 2.3.4, compatible from 1.2.0, for macOS true", o + ": hands on " + i,
			o + ": _lib_fn", o + ": _lib_var", o + ": _lib_weak (weak)", o + ": _lib_tls (thread-local)", o + ": _lib_uses",
			o + ": _lib_a_name_that_shares_its_start", o + ": _lib_a_name_that_shares_more_of_it",
		},
		"libinner.dylib": {i + ": version 0.0.0, compatible from 0.0.0, for macOS true", i + ": _inner_fn", i + ": _inner_var"},
	}
}()

// TestMacOSDylib: a library that is a file, as a program's own build makes
// it. The reader finds in it what the .tbd file says that LLVM's tool makes
// of the same library.
func TestMacOSDylib(t *testing.T) {
	dir := t.TempDir()
	outer, inner := testDylibs(t, dir)
	want := map[string][]string{outer: dylibWant["libouter.dylib"], inner: dylibWant["libinner.dylib"]}
	for path, lines := range want {
		lib, err := loadMacDylib(path)
		if err != nil {
			t.Fatal(err)
		}
		sameLines(t, filepath.Base(path), libraryLines(lib), lines)
		// The same from the .tbd file of the library.
		tbd := path + ".tbd"
		if b, err := exec.Command(llvmTool(t, "llvm-readtapi"), "-stubify", path, "-o", tbd, "--filetype=tbd-v4").CombinedOutput(); err != nil {
			t.Fatalf("llvm-readtapi -stubify: %v\n%s", err, b)
		}
		fromText, err := loadMacTBD(tbd)
		if err != nil {
			t.Fatal(err)
		}
		sameLines(t, filepath.Base(tbd), libraryLines(fromText), lines)
	}

	// One file for two machines: the part for arm64 is the library.
	x86 := filepath.Join(dir, "x86.o")
	if out, err := exec.Command("clang", "--target=x86_64-apple-macos13", "-c", "testdata/mac/ld/lib_inner.c", "-o", x86).CombinedOutput(); err != nil {
		t.Fatalf("clang for x86_64: %v\n%s", err, out)
	}
	x86lib, fat := filepath.Join(dir, "libx86.dylib"), filepath.Join(dir, "libfat.dylib")
	if out, err := exec.Command(llvmTool(t, "ld64.lld"), "-arch", "x86_64", "-platform_version", "macos", "13.0", "13.0", "-dylib",
		"-install_name", "/opt/test/lib/libinner.dylib", "-o", x86lib, x86).CombinedOutput(); err != nil {
		t.Fatalf("ld64.lld for x86_64: %v\n%s", err, out)
	}
	if out, err := exec.Command(llvmTool(t, "llvm-lipo"), "-create", x86lib, inner, "-output", fat).CombinedOutput(); err != nil {
		t.Fatalf("llvm-lipo: %v\n%s", err, out)
	}
	lib, err := loadMacDylib(fat)
	if err != nil {
		t.Fatal(err)
	}
	sameLines(t, "the library for two machines", libraryLines(lib), want[inner])

	// What is no library that a program is linked with.
	bundle := filepath.Join(dir, "plugin.bundle")
	macLD(t, "-bundle", "-o", bundle, filepath.Join(dir, "lib_inner.o"))
	for _, tt := range []struct{ path, want string }{
		{x86lib, "is for CpuAmd64, not for arm64"},
		{filepath.Join(dir, "lib_inner.o"), "is not a library (its type is Obj)"},
		{bundle, "is a bundle, which a program loads when it runs"},
		{"testdata/mac/ld/lib_inner.c", "is not a Mach-O object file"},
	} {
		if _, err := loadMacDylib(tt.path); err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), tt.path) {
			t.Errorf("%s: the error is %v, want %q in it", tt.path, err, tt.want)
		}
	}
	// A library that is cut short, or whose list of exports is damaged, is
	// an error and no crash, and is never read without end.
	data, err := os.ReadFile(outer)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(data); n += 97 {
		parseMacDylib("cut.dylib", data[:n])
	}
	trie := bytes.Index(data, []byte("_lib_"))
	if trie < 0 {
		t.Fatal("the library has no list of exports to damage")
	}
	for _, b := range []byte{0x00, 0x7f, 0x80, 0xff} {
		for at := trie - 8; at < trie+120; at++ {
			damaged := append([]byte{}, data...)
			damaged[at] = b
			parseMacDylib("damaged.dylib", damaged)
		}
	}
}

// linkLines says what a link found: the object files of the program, the
// libraries that it names, and where each symbol is that files share.
func linkLines(l *macLink, dir string) []string {
	short := func(p string) string { return strings.TrimPrefix(strings.ReplaceAll(p, dir+"/", ""), dir) }
	var lines []string
	for i, o := range l.objects {
		lines = append(lines, fmt.Sprintf("object %d: %s", i+1, short(o.name())))
	}
	for i, lib := range l.libraries {
		lines = append(lines, fmt.Sprintf("library %d: %s", i+1, lib.installName))
	}
	for _, name := range l.names {
		g := l.globals[name]
		switch {
		case g.def != nil && g.def.kind == macCommon:
			lines = append(lines, fmt.Sprintf("%s: tentative, %d bytes, in %s", name, g.def.value, short(g.def.obj.name())))
		case g.def != nil:
			lines = append(lines, fmt.Sprintf("%s: in %s", name, short(g.def.obj.name())))
		case g.linker:
			lines = append(lines, name+": the linker's")
		}
	}
	for _, b := range l.bindings() {
		name, lib, _ := strings.Cut(b, " ")
		lines = append(lines, name+": "+lib)
	}
	return lines
}

// TestMacOSResolve: from the inputs of a link to where each symbol is. The
// SDK is the tests' own (testdata/mac/ld/sdk).
func TestMacOSResolve(t *testing.T) {
	dir := t.TempDir()
	gaston := abiGastonMachO(t)
	compile := func(cc abiCC, name string) string {
		t.Helper()
		obj := filepath.Join(dir, name+"-"+cc.name+".o")
		if err := cc.compile("testdata/mac/ld/"+name+".c", obj); err != nil {
			t.Fatal(err)
		}
		return obj
	}
	main := compile(gaston, "res_main")
	var members []string
	for _, name := range archiveSources {
		members = append(members, compile(gaston, name))
	}
	archive := filepath.Join(dir, "libmembers.a")
	if r := runIn(t, dir, driverBin(t), append([]string{"-ar", "-o", archive}, members...)...); r.status != 0 {
		t.Fatal(r.stderr)
	}
	sdk, err := filepath.Abs(macTestSDK)
	if err != nil {
		t.Fatal(err)
	}
	system, tiny := "/usr/lib/libSystem.B.dylib", "/System/Library/Frameworks/Tiny.framework/Versions/A/Tiny"
	first := "libmembers.a(ar_first-gaston.o)"

	// The program: one object file, a member of an archive, a framework,
	// and the C library without being asked for.
	base := macLinkOptions{sysroot: sdk, libDirs: []string{dir},
		inputs: []macInput{{file: main}, {lib: "members"}, {framework: "Tiny"}}}
	link, err := macResolve(base)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"object 1: res_main-gaston.o", "object 2: " + first,
		// Those that the command names, and then those that are handed
		// on, are in /usr/lib, and have a symbol of the program.
		"library 1: " + tiny, "library 2: " + system, "library 3: /usr/lib/libpublic.dylib", "library 4: /usr/lib/libpublic_inner.dylib",
		"_main: in res_main-gaston.o", "_defined_here: in res_main-gaston.o",
		"_from_first: in " + first, "_shared_counter: in " + first, "_weakly: in " + first, "_hidden_helper: in " + first,
		"_uses: in " + first, "_tentative_one: in " + first,
		"__mh_execute_header: the linker's",
		// Tiny has a printf too, and is before the C library.
		"_printf: " + tiny, "_tiny_fn: " + tiny,
		"_sin: " + system, "_deep_down: " + system, "_fopen$DARWIN_EXTSN: " + system, "_weak_in_libc: " + system + " (weak)",
		"_public_fn: /usr/lib/libpublic.dylib", "_public_inner_fn: /usr/lib/libpublic_inner.dylib",
	}
	sameLines(t, "the program", linkLines(link, dir), want)

	// The order of the command: with the C library named before the
	// framework, printf is the C library's.
	opts := base
	opts.inputs = []macInput{{file: main}, {file: archive}, {lib: "System"}, {framework: "Tiny"}}
	if link, err = macResolve(opts); err != nil {
		t.Fatal(err)
	}
	moved := slices.Clone(want)
	for i, line := range moved {
		switch line {
		case "_printf: " + tiny:
			moved[i] = "_printf: " + system
		case "library 1: " + tiny:
			moved[i] = "library 1: " + system
		case "library 2: " + system:
			moved[i] = "library 2: " + tiny
		}
	}
	sameLines(t, "the program, with the C library first", linkLines(link, dir), moved)

	// A library that is linked weakly: the program runs without each
	// symbol of it.
	opts = base
	opts.inputs = []macInput{{file: main}, {file: archive}, {framework: "Tiny", weak: true}}
	if link, err = macResolve(opts); err != nil {
		t.Fatal(err)
	}
	weak := slices.Clone(want)
	for i, line := range weak {
		if strings.HasSuffix(line, ": "+tiny) && strings.HasPrefix(line, "_") {
			weak[i] += " (weak)"
		}
	}
	sameLines(t, "the program, with the framework linked weakly", linkLines(link, dir), weak)

	// What a link fails of, and what it says.
	missing := filepath.Join(dir, "missing.o")
	clangMachO(t, "testdata/mac/ld/reader.s", missing)
	twice := compile(gaston, "ar_unused")
	for _, tt := range []struct {
		name   string
		change func(o *macLinkOptions)
		want   []string
	}{
		{"a symbol that nothing has", func(o *macLinkOptions) { o.inputs = append(o.inputs, macInput{file: missing}) },
			[]string{"linker: undefined symbols:", "'_far' (referenced by " + missing + ")", "'_got_one' (referenced by " + missing + ")",
				"'_maybe' (referenced by " + missing + ")", "'_tlv' (referenced by " + missing + ")"}},
		{"no C library", func(o *macLinkOptions) { o.noSystem = true },
			[]string{"linker: undefined symbols:", "'_sin' (referenced by " + main + ")", "'_deep_down' (referenced by " + main + ")"}},
		{"two definitions", func(o *macLinkOptions) {
			o.inputs = append(o.inputs, macInput{file: members[0]}, macInput{file: twice})
		},
			[]string{"linker: duplicate definition of '_from_first' (in " + members[0] + " and " + twice + ")"}},
		{"a library that no directory has", func(o *macLinkOptions) { o.inputs = append(o.inputs, macInput{lib: "nowhere"}) },
			[]string{"linker: library not found for -lnowhere (searched: " + dir + ", " + sdk + "/usr/lib, " + sdk + "/usr/local/lib)"}},
		{"a framework that no directory has", func(o *macLinkOptions) { o.inputs = append(o.inputs, macInput{framework: "Nowhere"}) },
			[]string{"linker: framework not found for -framework Nowhere (searched: " + sdk + "/Library/Frameworks, " + sdk + "/System/Library/Frameworks)"}},
		{"no SDK", func(o *macLinkOptions) { o.sysroot = "" },
			[]string{"linker: framework not found for -framework Tiny", "the libraries of macOS are in its SDK, and none was found", "-isysroot", "xcode-select --install"}},
		{"a library for another machine", func(o *macLinkOptions) { o.inputs = append(o.inputs, macInput{lib: "intel"}) },
			[]string{"linker: " + sdk + "/usr/local/lib/libintel.tbd: the library is not for macOS on arm64"}},
		{"a file that is not there", func(o *macLinkOptions) { o.inputs = append(o.inputs, macInput{file: filepath.Join(dir, "nothere.o")}) },
			[]string{"linker: open " + dir + "/nothere.o: no such file or directory"}},
		{"an object file of Linux", func(o *macLinkOptions) { o.inputs = append(o.inputs, macInput{file: "testdata/mac/ld/res_main.c"}) },
			[]string{"linker: testdata/mac/ld/res_main.c: is not a Mach-O object file"}},
	} {
		opts := base
		opts.inputs = slices.Clone(base.inputs)
		tt.change(&opts)
		_, err := macResolve(opts)
		for _, w := range tt.want {
			if err == nil || !strings.Contains(err.Error(), w) {
				t.Errorf("%s: the error is %v, want %q in it", tt.name, err, w)
			}
		}
	}

	// -undefined dynamic_lookup: what nothing has is looked for when the
	// program runs. And the libraries that an object file asks for itself
	// (reader.s: -lz and a framework) are passed over where they are not.
	opts = base
	opts.inputs, opts.dynamicLookup = append(slices.Clone(base.inputs), macInput{file: missing}), true
	if link, err = macResolve(opts); err != nil {
		t.Fatal(err)
	}
	var looked []string
	for _, b := range link.bindings() {
		if strings.Contains(b, "(any library)") {
			looked = append(looked, b)
		}
	}
	sameLines(t, "what is looked for when the program runs", looked,
		[]string{"_far (any library)", "_got_one (any library)", "_maybe (any library) (weak)", "_tlv (any library)"})
}

// TestMacOSResolveLibraries: a library that a program's build made, linked
// by its path and by -l; the library that it hands on is found beside it,
// and is not one that programs name. And tentative definitions.
func TestMacOSResolveLibraries(t *testing.T) {
	dir := t.TempDir()
	outer, inner := testDylibs(t, dir)
	src := filepath.Join(dir, "uses.c")
	text := "extern int lib_fn(int), inner_fn(void), lib_var;\nextern __thread int lib_tls;\nint lib_weak(void);\n" +
		"int shared[4];\nint only_here[2];\nint main(void) { return lib_fn(1) + inner_fn() + lib_var + lib_tls + lib_weak() + shared[0] + only_here[0]; }\n"
	other := filepath.Join(dir, "other.c")
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("int shared[16];\nint second(void) { return shared[1]; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(dir, "data.c")
	if err := os.WriteFile(data, []byte("int only_here[2] = {5, 6};\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code := filepath.Join(dir, "code.c")
	if err := os.WriteFile(code, []byte("int shared(void) { return 1; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// -fcommon: "int shared[4];" is a tentative definition, as C had it.
	objs := map[string]string{}
	for _, f := range []string{src, other, data, code} {
		objs[f] = strings.TrimSuffix(f, ".c") + ".o"
		clangMachO(t, f, objs[f], "-fcommon")
	}
	run := func(name string, args ...string) {
		t.Helper()
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	// The archive has a definition of only_here that is data, which is
	// taken for the tentative one, and one of "shared" that is code, which
	// is not.
	archive := filepath.Join(dir, "libdefs.a")
	run(llvmTool(t, "llvm-ar"), "rcs", "--format=darwin", archive, objs[data], objs[code])

	o, i := "/opt/test/lib/libouter.1.dylib", "/opt/test/lib/libinner.dylib"
	want := []string{
		"object 1: uses.o", "object 2: other.o", "object 3: libdefs.a(data.o)", "library 1: " + o,
		"_main: in uses.o", "_second: in other.o", "_shared: tentative, 64 bytes, in other.o", "_only_here: in libdefs.a(data.o)",
		// Thread-local variables are reached through a function of the
		// C library, which this link has not: with -undefined
		// dynamic_lookup it is looked for when the program runs.
		"_lib_fn: " + o, "_lib_var: " + o, "_lib_weak: " + o, "_lib_tls: " + o, "_inner_fn: " + o,
	}
	for _, inputs := range [][]macInput{
		{{file: objs[src]}, {file: objs[other]}, {file: archive}, {file: outer}},
		{{file: objs[src]}, {file: objs[other]}, {lib: "defs"}, {lib: "outer"}},
	} {
		link, err := macResolve(macLinkOptions{inputs: inputs, libDirs: []string{dir}, noSystem: true})
		if err != nil {
			t.Fatal(err)
		}
		sameLines(t, "a program with a library of its own", linkLines(link, dir), want)
		for _, name := range []string{"_lib_tls", "_lib_weak"} {
			g := link.globals[name]
			if tls, weak := g.export&macExportTLV != 0, g.export&macExportWeak != 0; tls != (name == "_lib_tls") || weak != (name == "_lib_weak") {
				t.Errorf("%s: thread-local %v, weak %v", name, tls, weak)
			}
		}
	}

	// In one directory the library is taken before the archive of the
	// same name; a directory before it is searched first.
	both, early := filepath.Join(dir, "both"), filepath.Join(dir, "early")
	for _, d := range []string{both, early} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run("cp", outer, filepath.Join(both, "libpick.dylib"))
	run("cp", inner, both)
	run("cp", archive, filepath.Join(both, "libpick.a"))
	run("cp", archive, filepath.Join(early, "libpick.a"))
	main := filepath.Join(dir, "pick.c")
	if err := os.WriteFile(main, []byte("int only_here[2];\nint main(void) { return only_here[0]; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clangMachO(t, main, filepath.Join(dir, "pick.o"), "-fcommon")
	for _, tt := range []struct {
		dirs []string
		want string
	}{
		{[]string{both}, "library 1: " + o},
		{[]string{early, both}, "object 2: early/libpick.a(data.o)"},
	} {
		link, err := macResolve(macLinkOptions{inputs: []macInput{{file: filepath.Join(dir, "pick.o")}, {lib: "pick"}}, libDirs: tt.dirs, noSystem: true})
		if err != nil {
			t.Fatal(err)
		}
		if lines := linkLines(link, dir); !slices.Contains(lines, tt.want) {
			t.Errorf("-lpick with -L %v: no %q in\n%s", tt.dirs, tt.want, strings.Join(lines, "\n"))
		}
	}

	// The library that is handed on has to be found.
	alone := filepath.Join(dir, "alone")
	if err := os.Mkdir(alone, 0o755); err != nil {
		t.Fatal(err)
	}
	run("cp", outer, filepath.Join(alone, "libouter.dylib"))
	_, err := macResolve(macLinkOptions{inputs: []macInput{{file: objs[src]}, {file: filepath.Join(alone, "libouter.dylib")}}, noSystem: true})
	if want := "libouter.dylib: the library " + i + ", which it hands on, is not found"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("a library without the one that it hands on: %v, want %q", err, want)
	}
}

// ── what Apple's tools make ──────────────────────────────────────────────────

// appleInputs is where the files are kept that Apple's tools made, for the
// hosts that have no such tools: testdata/mac/README.md says how they
// come there.
const appleInputs = "testdata/mac/ld/apple"

// makeAppleInputs makes, on a Mac and with its tools, the inputs of a link in
// dir: object files of clang, archives of ar and of libtool, and two
// libraries of ld.
func makeAppleInputs(t *testing.T, dir string) {
	t.Helper()
	run := func(name string, args ...string) {
		t.Helper()
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
	}
	for _, cc := range []abiCC{abiGastonMachO(t), abiClangMachO("-O1")} {
		sub := filepath.Join(dir, cc.name)
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		var objs []string
		for _, name := range append([]string{"ar_main"}, archiveSources...) {
			obj := filepath.Join(sub, name+".o")
			if err := cc.compile("testdata/mac/ld/"+name+".c", obj); err != nil {
				t.Fatal(err)
			}
			objs = append(objs, obj)
		}
		run("ar", append([]string{"rcs", filepath.Join(sub, "ar.a")}, objs[1:]...)...)
		run("libtool", append([]string{"-static", "-o", filepath.Join(sub, "libtool.a")}, objs[1:]...)...)

		// And what gaston writes, for Apple's tools: its archive is
		// listed by ar, and linked by ld into a program that runs.
		mine, prog := filepath.Join(sub, "gaston.a"), filepath.Join(sub, "prog")
		run(driverBin(t), append([]string{"-ar", "-o", mine}, objs[1:]...)...)
		// The ar of a Mac lists the table of symbols with the members,
		// of its own archives too.
		out, err := exec.Command("ar", "t", mine).CombinedOutput()
		apple, _ := exec.Command("ar", "t", filepath.Join(sub, "ar.a")).CombinedOutput()
		if err != nil || string(out) != string(apple) || !strings.HasSuffix(string(out), "ar_first.o\nar_a_member_with_a_name_longer_than_any_header_takes.o\nar_unused.o\n") {
			t.Errorf("ar t of gaston's archive of %s's objects: %v\n%s\nand of the archive of ar:\n%s", cc.name, err, out, apple)
		}
		run("cc", "-o", prog, objs[0], mine)
		if out, err := exec.Command(prog).CombinedOutput(); err != nil {
			t.Errorf("the program linked from gaston's archive of %s's objects: %v\n%s", cc.name, err, out)
		}
		out, _ = exec.Command("nm", prog).CombinedOutput()
		if strings.Contains(string(out), "_never_called") || !strings.Contains(string(out), "_from_first") {
			t.Errorf("the program linked from gaston's archive of %s's objects has the member that nothing needs, or lacks one:\n%s", cc.name, out)
		}
		os.Remove(prog)
		if cc.name == "gaston" {
			for _, obj := range objs {
				os.Remove(obj) // made anywhere
			}
		}
	}
	inner, outer := filepath.Join(dir, "libinner.dylib"), filepath.Join(dir, "libouter.dylib")
	for _, name := range []string{"lib_outer", "lib_inner"} {
		clangMachO(t, "testdata/mac/ld/"+name+".c", filepath.Join(dir, name+".o"))
	}
	run("cc", "-dynamiclib", "-install_name", "/opt/test/lib/libinner.dylib", "-o", inner, filepath.Join(dir, "lib_inner.o"))
	run("cc", "-dynamiclib", "-install_name", "/opt/test/lib/libouter.1.dylib", "-current_version", "2.3.4", "-compatibility_version", "1.2",
		"-Wl,-reexport_library,"+inner, "-o", outer, filepath.Join(dir, "lib_outer.o"))
}

// checkAppleInputs reads the files of makeAppleInputs with gaston's readers.
func checkAppleInputs(t *testing.T, dir string) {
	t.Helper()
	for _, sub := range []string{"gaston", "clang-O1"} {
		for _, name := range []string{"ar.a", "libtool.a", "gaston.a"} {
			ar, err := loadMacArchive(filepath.Join(dir, sub, name))
			if err != nil {
				t.Errorf("%v", err)
				continue
			}
			sameLines(t, sub+"/"+name, archiveLines(ar), archiveWant)
		}
	}
	// clang's object files, against what LLVM's tools say of them where
	// there are such tools.
	objs, err := filepath.Glob(filepath.Join(dir, "clang-O1", "*.o"))
	if err != nil || len(objs) != 4 {
		t.Fatalf("the object files of clang in %s: %v, %v", dir, objs, err)
	}
	tools := llvmToolOrNone("llvm-nm") != "" && llvmToolOrNone("llvm-objdump") != ""
	for _, path := range append(objs, filepath.Join(dir, "lib_outer.o"), filepath.Join(dir, "lib_inner.o")) {
		obj, err := loadMacObject(path)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		if !obj.subsections || len(obj.syms) == 0 || len(obj.unsupported) > 0 {
			t.Errorf("%s: subsections %v, %d symbols, unsupported %v", path, obj.subsections, len(obj.syms), obj.unsupported)
		}
		if tools {
			sameLines(t, path+": the symbols, and what nm says", symbolLines(obj), nmLines(t, path))
			sameLines(t, path+": the relocations, and what objdump says", relocLines(obj, false), objdumpRelocLines(t, path, obj))
		}
	}
	for name, want := range dylibWant {
		lib, err := loadMacDylib(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		sameLines(t, name, libraryLines(lib), want)
	}
}

// TestMacOSAppleInputs: on a Mac, the readers on what Apple's tools make,
// and Apple's tools on what gaston makes. GASTON_APPLE_INPUTS names a
// directory to make the files in, which the workflow keeps.
func TestMacOSAppleInputs(t *testing.T) {
	needMac(t)
	dir := os.Getenv("GASTON_APPLE_INPUTS")
	if dir == "" {
		dir = t.TempDir()
	}
	makeAppleInputs(t, dir)
	checkAppleInputs(t, dir)
}

// TestMacOSAppleInputsKept: on any host, the readers on files that Apple's
// tools made on a Mac some time ago.
func TestMacOSAppleInputsKept(t *testing.T) {
	if _, err := os.Stat(appleInputs); err != nil {
		t.Skipf("no %s", appleInputs)
	}
	checkAppleInputs(t, appleInputs)
}

// TestMacOSResolveSDK: on a Mac, a link with the SDK. The C library is
// found without being asked for, its symbols are those of libSystem whichever
// of its libraries has them, and what gaston finds for a program is what
// dyld is told by the program that the linker of the Mac makes of the same
// object files.
func TestMacOSResolveSDK(t *testing.T) {
	needMac(t)
	sdk := macSDKPath(t)
	dir := t.TempDir()
	gaston := abiGastonMachO(t)
	var objs []string
	for _, src := range []string{"testdata/mac/ld/sdk_uses.c", "testdata/mac/hello.c"} {
		obj := filepath.Join(dir, strings.TrimSuffix(filepath.Base(src), ".c")+".o")
		if err := gaston.compile(src, obj); err != nil {
			t.Fatal(err)
		}
		objs = append(objs, obj)
	}
	system := filepath.Join(sdk, "usr/lib/libSystem.tbd")
	if text, err := os.ReadFile(system); err == nil {
		lib, err := loadMacTBD(system)
		if err != nil {
			t.Fatal(err)
		}
		exports := len(lib.exports)
		for _, in := range lib.inner {
			exports += len(in.exports)
		}
		t.Logf("%s begins %q; it hands on %d libraries, describes %d, and they export %d symbols",
			system, strings.SplitN(string(text), "\n", 2)[0], len(lib.reexportNames), len(lib.inner), exports)
	}

	const libSystem = "/usr/lib/libSystem.B.dylib"
	for i, obj := range objs {
		link, err := macResolve(macLinkOptions{sysroot: sdk, inputs: []macInput{{file: obj}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(link.libraries) != 1 || link.libraries[0].installName != libSystem {
			t.Errorf("%s: the libraries of the program are %d, want %s alone", obj, len(link.libraries), libSystem)
		}
		if i == 0 {
			for _, name := range []string{"_printf", "_pthread_create", "_sin", "___divti3", "_strlcat"} {
				g := link.globals[name]
				if g == nil || g.lib == nil || g.lib.installName != libSystem || g.weakImport != (name == "_strlcat") {
					t.Errorf("%s is not found in %s as it should be: %+v", name, libSystem, g)
				}
			}
		}
		// What dyld is told: "dyld_info -fixups" lists each place that
		// is bound, with "library/symbol".
		prog := filepath.Join(dir, fmt.Sprintf("prog%d", i))
		if out, err := exec.Command("cc", "-o", prog, obj).CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("cc: %v\n%s", err, out)
		}
		out, err := exec.Command("dyld_info", "-fixups", prog).CombinedOutput()
		if err != nil {
			t.Fatalf("dyld_info: %v\n%s", err, out)
		}
		var bound []string
		for _, line := range strings.Split(string(out), "\n") {
			f := strings.Fields(line)
			for n, word := range f {
				if strings.HasSuffix(word, "bind") && n+1 < len(f) {
					target := f[n+1]
					if strings.Contains(line, "weak-import") || strings.Contains(line, "weak_import") {
						target += " (weak)"
					}
					bound = append(bound, target)
				}
			}
		}
		sort.Strings(bound)
		bound = slices.Compact(bound)
		var mine []string
		for _, b := range link.bindings() {
			name, lib, _ := strings.Cut(b, " ")
			lib, weak, _ := strings.Cut(lib, " ")
			// dyld_info names a library by its file up to the first dot.
			leaf, _, _ := strings.Cut(filepath.Base(lib), ".")
			mine = append(mine, leaf+"/"+name+strings.TrimSuffix(" "+weak, " "))
		}
		sort.Strings(mine)
		if d := diffLists(mine, bound); d != "" || len(bound) == 0 {
			t.Errorf("%s: what gaston resolves, and what dyld_info says of the program of cc:\n%s\ndyld_info -fixups:\n%s", obj, d, out)
		} else {
			t.Logf("%s: %d symbols, as dyld_info lists them: %s", filepath.Base(obj), len(mine), strings.Join(mine, " "))
		}
	}
}
