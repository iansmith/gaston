package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	for _, suffix := range []string{"", "-20", "-19", "-18", "-17", "-16"} {
		if path, err := exec.LookPath(name + suffix); err == nil {
			return path
		}
	}
	if os.Getenv("GASTON_REQUIRE_CLANG") != "" {
		t.Fatalf("GASTON_REQUIRE_CLANG is set, and %s is not in PATH", name)
	}
	t.Skipf("needs %s", name)
	return ""
}

// clangMachO compiles or assembles src for macOS with clang.
func clangMachO(t *testing.T, src, obj string, args ...string) {
	t.Helper()
	llvmTool(t, "clang")
	args = append([]string{"--target=arm64-apple-macos13", "-c", "-w", "-o", obj, src}, args...)
	if out, err := exec.Command("clang", args...).CombinedOutput(); err != nil {
		t.Fatalf("clang %s: %v\n%s", strings.Join(args, " "), err, out)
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
			// "(common) (alignment 2^2)"
			end = strings.Index(rest, ")")
			var log uint
			fmt.Sscanf(rest[:end], "(alignment 2^%d", &log)
			place, rest = fmt.Sprintf("common align %d", 1<<log), strings.TrimSpace(rest[end+1:])
		}
		words := strings.Fields(rest)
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

// archiveSources are the members of the archives of the tests, in order.
var archiveSources = []string{"ar_first", "ar_a_member_with_a_name_longer_than_any_header_takes", "ar_unused"}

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
	want := []string{
		"member ar_first.o", "member ar_a_member_with_a_name_longer_than_any_header_takes.o", "member ar_unused.o",
		"_from_first in ar_first.o", "_shared_counter in ar_first.o", "_weakly in ar_first.o", "_hidden_helper in ar_first.o",
		"_uses in ar_first.o", "_never_called in ar_unused.o", "_tentative_one in ar_first.o",
		"_a_member_with_a_name_longer_than_any_header_takes in ar_a_member_with_a_name_longer_than_any_header_takes.o",
	}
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
