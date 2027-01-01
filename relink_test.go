package main

// The relocatable link, -r (relink.go). The program of testdata/relink is
// built from objects of gaston and from objects of gcc with a section for
// each function and each object, as BusyBox's Makefile asks for them, and
//
//	TestRelocatableThenLink    its parts are linked into one object first,
//	                           and the program is the one of the direct link;
//	TestRelocatableInterop     GNU ld links what gaston's -r wrote, and
//	                           gaston what GNU ld's -r wrote;
//	TestRelocatableAgainstLd   the object is, section for section, symbol for
//	                           symbol and relocation for relocation, the one
//	                           that GNU ld writes from the same inputs.

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const relinkDir = "testdata/relink"

// relGccFlags are how gcc compiles the files: the sections of BusyBox's
// build, the strings in sections that a linker may merge (.rodata.str1.8, as
// with optimization), and code that needs nothing of a C library that was not
// named.
var relGccFlags = []string{"-c", "-O0", "-w", "-fcommon", "-fno-pic", "-fno-stack-protector",
	"-ffunction-sections", "-fdata-sections", "-fmerge-constants"}

// mustRun runs a command that has to succeed and returns what it printed.
func mustRun(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	got := runIn(t, dir, name, args...)
	if got.status != 0 {
		t.Fatalf("%s %s: status %d\n%s%s", filepath.Base(name), strings.Join(args, " "), got.status, got.stdout, got.stderr)
	}
	return got.stdout
}

// relObjects compiles the files of testdata/relink into a new directory, with
// gcc or with gaston, and puts member.o and unused.o into lib.a.
func relObjects(t *testing.T, gcc bool) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"main", "part1", "part2", "member", "unused"} {
		src, err := filepath.Abs(filepath.Join(relinkDir, name+".c"))
		if err != nil {
			t.Fatal(err)
		}
		if gcc {
			mustRun(t, dir, "gcc", append(append([]string{}, relGccFlags...), "-o", name+".o", src)...)
		} else {
			mustRun(t, dir, driverBin(t), "-fcommon", "-c", "-o", name+".o", src)
		}
	}
	mustRun(t, dir, driverBin(t), "-ar", "-o", "lib.a", "unused.o", "member.o")
	return dir
}

// relWant is what the program prints: the test of the host's linker
// (TestRelocatableInterop) holds the file to what gcc's own build prints.
func relWant(t *testing.T) string {
	t.Helper()
	want, err := os.ReadFile(filepath.Join(relinkDir, "want"))
	if err != nil {
		t.Fatal(err)
	}
	return string(want)
}

// relocate is gaston -r of inputs, in dir.
func relocate(t *testing.T, dir, out string, inputs ...string) {
	t.Helper()
	mustRun(t, dir, driverBin(t), append([]string{"-nostdlib", "-r", "-o", out}, inputs...)...)
}

// execSizes are the sizes of the sections of an executable.
func execSizes(t *testing.T, bin string) map[string]uint64 {
	t.Helper()
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sizes := map[string]uint64{}
	for _, s := range f.Sections {
		if s.Flags&elf.SHF_ALLOC != 0 {
			sizes[s.Name] = s.Size
		}
	}
	return sizes
}

// definedIn reports whether the object defines name, and whether it has the
// name at all.
func definedIn(t *testing.T, obj, name string) (defined, present bool) {
	t.Helper()
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range syms {
		if s.Name == name {
			return s.Section != elf.SHN_UNDEF, true
		}
	}
	return false, false
}

// TestRelocatableThenLink: plan (a). The parts of the program are linked into
// one object and the program is linked with that; it prints what the program
// of the direct link prints and its sections have the same sizes (but for
// the padding between objects, see below), with both C libraries. The inputs are gaston's objects and gcc's, which have a
// section for each function, the same names in both parts (.text.helper,
// .text.init, .rodata.names, .bss.zeros), string sections that both parts
// refer into, and relocations against the symbol of a section that reach the
// second part's piece of it.
func TestRelocatableThenLink(t *testing.T) {
	requireProgRunner(t)
	want := relWant(t)
	for _, cc := range []string{"gaston", "gcc"} {
		t.Run(cc, func(t *testing.T) {
			if cc == "gcc" {
				requireInterop(t)
			}
			dir := relObjects(t, cc == "gcc")
			in := func(names ...string) []string {
				var paths []string
				for _, n := range names {
					paths = append(paths, filepath.Join(dir, n))
				}
				return paths
			}
			relocate(t, dir, "parts.o", "part1.o", "part2.o")
			relocate(t, dir, "parts-lib.o", "part1.o", "part2.o", "lib.a")
			relocate(t, dir, "all.o", "main.o", "part1.o", "part2.o", "lib.a")
			relocate(t, dir, "one.o", "part1.o")
			relocate(t, dir, "nested.o", "one.o", "part2.o")
			relocate(t, dir, "nested2.o", "nested.o", "lib.a")
			// What the archive gives: the member that part2.o needs, and not
			// the one that nothing needs.
			if defined, _ := definedIn(t, filepath.Join(dir, "parts-lib.o"), "from_member"); !defined {
				t.Errorf("parts-lib.o does not define from_member, of the archive's member.o")
			}
			if _, present := definedIn(t, filepath.Join(dir, "parts-lib.o"), "never_needed"); present {
				t.Errorf("parts-lib.o has never_needed, of a member that nothing needs")
			}
			if defined, present := definedIn(t, filepath.Join(dir, "parts.o"), "from_member"); defined || !present {
				t.Errorf("parts.o: from_member defined %v, present %v; it is to stay undefined", defined, present)
			}
			links := []struct {
				name   string
				inputs []string
				merged int // objects that the link has in one more than the direct link
			}{
				{"direct", in("main.o", "part1.o", "part2.o", "lib.a"), 0},
				{"two objects", in("main.o", "parts.o", "lib.a"), 1},
				{"with the archive", in("main.o", "parts-lib.o"), 2},
				{"all", in("all.o"), 3},
				{"nested", in("main.o", "nested.o", "lib.a"), 1},
				{"nested twice", in("main.o", "nested2.o"), 2},
			}
			runtimes := []struct {
				name string
				link func(t *testing.T, inputs []string) string
			}{
				{"picolibc", func(t *testing.T, inputs []string) string {
					bin := filepath.Join(t.TempDir(), "prog")
					mustRun(t, dir, driverBin(t), append([]string{"--sysroot=" + runtimeRoot(t), "-o", bin}, inputs...)...)
					return bin
				}},
				{"musl", func(t *testing.T, inputs []string) string { return linkMusl(t, inputs...) }},
			}
			for _, rt := range runtimes {
				t.Run(rt.name, func(t *testing.T) {
					var direct map[string]uint64
					for _, l := range links {
						bin := rt.link(t, l.inputs)
						if got := runOutput(t, bin); got != want {
							t.Errorf("%s: got\n%swant\n%s", l.name, got, want)
						}
						sizes := execSizes(t, bin)
						if l.name == "direct" {
							direct = sizes
							continue
						}
						if len(sizes) != len(direct) {
							t.Errorf("%s: sections %v, those of the direct link are %v", l.name, sizes, direct)
						}
						for name, size := range direct {
							// The program's linker puts the .rodata, .data
							// and .bss of each object at a multiple of 16,
							// and gaston's objects ask for 8: where -r put
							// two of them together, at what they ask for,
							// the program has up to 8 bytes less. gcc's
							// sections are placed one by one in both.
							slack := uint64(0)
							if cc == "gaston" && (name == ".rodata" || name == ".data" || name == ".bss") {
								slack = 8 * uint64(l.merged)
							}
							if got := sizes[name]; got > size || size-got > slack || (size-got)%8 != 0 {
								t.Errorf("%s: %s has %#x bytes, in the direct link %#x", l.name, name, got, size)
							}
						}
					}
				})
			}
		})
	}
}

// TestRelocatableCommand: the ways to ask for the relocatable link give the
// same object, and what a build passes along with -r is taken or refused.
func TestRelocatableCommand(t *testing.T) {
	dir := relObjects(t, false)
	relocate(t, dir, "parts.o", "part1.o", "part2.o")
	want, err := os.ReadFile(filepath.Join(dir, "parts.o"))
	if err != nil {
		t.Fatal(err)
	}
	part1, err := filepath.Abs(filepath.Join(relinkDir, "part1.c"))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		// Determinism: the same command again.
		{"-nostdlib", "-r", "-o", "out.o", "part1.o", "part2.o"},
		// BusyBox's: LD is "$(CC) -nostdlib", and ld_flags has -nostdlib too.
		{"-nostdlib", "-nostdlib", "-r", "-o", "out.o", "part1.o", "part2.o"},
		// -r is -nostdlib by itself, as with gcc.
		{"-r", "-o", "out.o", "part1.o", "part2.o"},
		{"-Wl,-r", "-nostdlib", "-o", "out.o", "part1.o", "part2.o"},
		{"-Wl,--relocatable", "-nostdlib", "-o", "out.o", "part1.o", "part2.o"},
		{"-link", "-r", "-o", "out.o", "part1.o", "part2.o"},
		// A source among the objects is compiled on the way.
		{"-fcommon", "-r", "-o", "out.o", part1, "part2.o"},
		// What means nothing for an object, or says what holds anyway.
		{"-r", "-o", "out.o", "-Wl,--start-group", "part1.o", "part2.o", "-Wl,--end-group"},
		{"-r", "-static", "-o", "out.o", "part1.o", "part2.o"},
		{"-r", "-Wl,--build-id=none", "-Wl,-z,noexecstack", "-Wl,-EL", "-Wl,-m,aarch64linux", "-o", "out.o", "part1.o", "part2.o"},
		{"-r", "-Wl,--sort-section=alignment", "-Wl,--no-undefined", "-Wl,--warn-common", "-o", "out.o", "part1.o", "part2.o"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out := filepath.Join(dir, "out.o")
			os.Remove(out)
			got := runIn(t, dir, driverBin(t), args...)
			if got.status != 0 {
				t.Fatalf("status %d\n%s%s", got.status, got.stdout, got.stderr)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, want) {
				t.Errorf("the object is not the one of -nostdlib -r -o out.o part1.o part2.o (%d and %d bytes)", len(data), len(want))
			}
		})
	}
	// Without -o the object is a.out, as the program is.
	mustRun(t, dir, driverBin(t), "-r", "part1.o", "part2.o")
	if data, err := os.ReadFile(filepath.Join(dir, "a.out")); err != nil || !bytes.Equal(data, want) {
		t.Errorf("a.out: %v, the same %v", err, bytes.Equal(data, want))
	}
	// What would take from the object something the next link needs, or asks
	// for something of a program.
	for _, tt := range []struct {
		args []string
		says string
	}{
		{[]string{"-r", "-s", "-o", "bad.o", "part1.o"}, "-r with -s: not supported"},
		{[]string{"-r", "-Wl,--gc-sections", "-o", "bad.o", "part1.o"}, "-r with '--gc-sections': not supported"},
		{[]string{"-Wl,--gc-sections", "-r", "-o", "bad.o", "part1.o"}, "-r with '--gc-sections': not supported"},
		// Every member of an archive, needed or not: not what this link
		// does with an archive, so it is not taken as if it were.
		{[]string{"-r", "-o", "bad.o", "part1.o", "-Wl,--whole-archive", "lib.a", "-Wl,--no-whole-archive"}, "the linker does not implement '--whole-archive'"},
		{[]string{"-r", "-Wl,--strip-all", "-o", "bad.o", "part1.o"}, "-r with '--strip-all': not supported"},
		{[]string{"-Wl,-S", "-Wl,-r", "-o", "bad.o", "part1.o"}, "-r with -S: not supported"},
		{[]string{"-r", "-Wl,-Map,bad.map", "-o", "bad.o", "part1.o"}, "-r with -Map: not supported"},
		{[]string{"-r", "-Wl,-m,elf_x86_64", "-o", "bad.o", "part1.o"}, "the linker is for aarch64linux"},
		{[]string{"-r", "-o", "bad.o", "part1.o", "missing.o"}, "missing.o"},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			got := runIn(t, dir, driverBin(t), tt.args...)
			if got.status == 0 || !strings.Contains(got.stderr, tt.says) {
				t.Errorf("status %d, want an error with %q:\n%s", got.status, tt.says, got.stderr)
			}
			for _, left := range []string{"bad.o", "bad.map"} {
				if _, err := os.Stat(filepath.Join(dir, left)); err == nil {
					t.Errorf("%s was written", left)
				}
			}
		})
	}
}

// TestRelocatableSymbols: what a name is after the link, for each pair of
// what it is in two inputs, in both orders. It is what GNU ld's -r writes
// (TestRelocatableAgainstLd asks it): a definition is the name whatever
// refers to it, a strong one before a weak one, and a common symbol before a
// weak definition, at the larger size.
func TestRelocatableSymbols(t *testing.T) {
	dir := tree(t, relSymbolFiles)
	for name := range relSymbolFiles {
		mustRun(t, dir, driverBin(t), "-fcommon", "-c", name)
	}
	for _, tt := range relSymbolCases {
		for _, order := range [][2]string{{tt.a, tt.b}, {tt.b, tt.a}} {
			t.Run(order[0]+" "+order[1], func(t *testing.T) {
				relocate(t, dir, "out.o", order[0]+".o", order[1]+".o")
				if got := relSymbolLine(t, filepath.Join(dir, "out.o"), "v"); got != tt.want {
					t.Errorf("v is %q, want %q", got, tt.want)
				}
			})
		}
	}
	// Two definitions that are not weak.
	got := runIn(t, dir, driverBin(t), "-r", "-o", "bad.o", "strong.o", "strong2.o")
	if got.status == 0 || !strings.Contains(got.stderr, "multiple definition of 'v' (strong.o and strong2.o)") {
		t.Errorf("two definitions: status %d\n%s", got.status, got.stderr)
	}
}

var relSymbolFiles = map[string]string{
	"strong.c":    "int v[2] = {1, 2};\n",
	"strong2.c":   "int v[2] = {3, 4};\n",
	"weak.c":      "__attribute__((weak)) int v[2] = {5, 6};\n",
	"weak2.c":     "__attribute__((weak)) int v[2] = {7, 8};\nint other;\n",
	"common.c":    "int v[4];\n",
	"common2.c":   "long long v[3];\n",
	"undef.c":     "extern int v[]; int *use(void) { return v; }\n",
	"weakref.c":   "extern int v[] __attribute__((weak)); int *weak_use(void) { return v; }\n",
	"weakref2.c":  "extern int v[] __attribute__((weak)); int *weak_use2(void) { return v; }\n",
	"hidden.c":    "__attribute__((visibility(\"hidden\"))) int v[2] = {9, 9};\n",
	"protected.c": "extern int v[] __attribute__((visibility(\"protected\"))); int *prot_use(void) { return v; }\n",
}

var relSymbolCases = []struct{ a, b, want string }{
	{"strong", "undef", "OBJECT GLOBAL DEFAULT .data 8"},
	{"strong", "weak", "OBJECT GLOBAL DEFAULT .data 8"},
	{"strong", "weakref", "OBJECT GLOBAL DEFAULT .data 8"},
	{"strong", "common", "OBJECT GLOBAL DEFAULT .data 8"},
	{"weak", "undef", "OBJECT WEAK DEFAULT .data 8"},
	{"weak", "weakref", "OBJECT WEAK DEFAULT .data 8"},
	{"weak", "common", "OBJECT GLOBAL DEFAULT COMMON 16 align 4"},
	{"common", "common2", "OBJECT GLOBAL DEFAULT COMMON 24 align 8"},
	{"common", "undef", "OBJECT GLOBAL DEFAULT COMMON 16 align 4"},
	{"undef", "weakref", "NOTYPE GLOBAL DEFAULT UNDEF 0"},
	{"weakref", "weakref2", "NOTYPE WEAK DEFAULT UNDEF 0"},
	// The visibility is the most restrictive that any input gives the name,
	// and the binding stays: a hidden symbol is a local one in the program,
	// not in an object.
	{"hidden", "undef", "OBJECT GLOBAL HIDDEN .data 8"},
	{"strong", "protected", "OBJECT GLOBAL PROTECTED .data 8"},
	{"hidden", "protected", "OBJECT GLOBAL HIDDEN .data 8"},
}

// relSymbolLine says what the symbol name is in an object.
func relSymbolLine(t *testing.T, obj, name string) string {
	t.Helper()
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, s := range syms {
		if s.Name == name {
			lines = append(lines, relSymbolText(f, s, false))
		}
	}
	return strings.Join(lines, "; ")
}

// relSymbolText is a symbol without its name: type, binding, visibility,
// where it is and its size; with its value if where says so.
func relSymbolText(f *elf.File, s elf.Symbol, where bool) string {
	typ := strings.TrimPrefix(elf.ST_TYPE(s.Info).String(), "STT_")
	bind := strings.TrimPrefix(elf.ST_BIND(s.Info).String(), "STB_")
	vis := strings.TrimPrefix(elf.ST_VISIBILITY(s.Other).String(), "STV_")
	var sec string
	switch {
	case s.Section == elf.SHN_UNDEF:
		sec = "UNDEF"
	case s.Section == elf.SHN_COMMON:
		return fmt.Sprintf("%s %s %s COMMON %d align %d", typ, bind, vis, s.Size, s.Value)
	case s.Section == elf.SHN_ABS:
		sec = "ABS"
	case int(s.Section) < len(f.Sections):
		sec = f.Sections[s.Section].Name
	default:
		sec = fmt.Sprintf("section %d", s.Section)
	}
	if where {
		return fmt.Sprintf("%s %s %s %s+%#x %d", typ, bind, vis, sec, s.Value, s.Size)
	}
	return fmt.Sprintf("%s %s %s %s %d", typ, bind, vis, sec, s.Size)
}

// TestRelocatableArchives: an archive under the name of an object, as Kbuild
// leaves one for a directory without objects, and such an archive alone.
func TestRelocatableArchives(t *testing.T) {
	dir := relObjects(t, false)
	empty := []byte("!<arch>\n")
	for _, name := range []string{"built-in.o", "empty.a"} {
		if err := os.WriteFile(filepath.Join(dir, name), empty, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(filepath.Join(dir, "lib.a"), filepath.Join(dir, "lib.o")); err != nil {
		t.Fatal(err)
	}
	relocate(t, dir, "parts.o", "part1.o", "part2.o")
	// An empty archive among the objects changes nothing.
	relocate(t, dir, "with-empty.o", "built-in.o", "part1.o", "empty.a", "part2.o")
	want, _ := os.ReadFile(filepath.Join(dir, "parts.o"))
	if got, err := os.ReadFile(filepath.Join(dir, "with-empty.o")); err != nil || !bytes.Equal(got, want) {
		t.Errorf("with empty archives: %v, the same object %v", err, bytes.Equal(got, want))
	}
	// An archive that is named as an object gives its members as an archive
	// does: the one that is needed.
	relocate(t, dir, "with-lib.o", "part1.o", "part2.o", "lib.o")
	if defined, _ := definedIn(t, filepath.Join(dir, "with-lib.o"), "from_member"); !defined {
		t.Errorf("with-lib.o does not define from_member")
	}
	if _, present := definedIn(t, filepath.Join(dir, "with-lib.o"), "never_needed"); present {
		t.Errorf("with-lib.o has never_needed")
	}
	// Nothing but an empty archive: an object with the tables and no more,
	// which a later link takes as the nothing it is.
	relocate(t, dir, "nothing.o", "built-in.o")
	f, err := elf.Open(filepath.Join(dir, "nothing.o"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range f.Sections {
		names = append(names, s.Name)
	}
	syms, err := f.Symbols()
	f.Close()
	if got := strings.Join(names, " "); got != " .symtab .strtab .shstrtab" || f.Type != elf.ET_REL || len(syms) != 0 {
		t.Errorf("nothing.o: type %v, sections %q, %d symbols (%v)", f.Type, got, len(syms), err)
	}
	relocate(t, dir, "again.o", "nothing.o", "part1.o", "part2.o")
	if got, err := os.ReadFile(filepath.Join(dir, "again.o")); err != nil || !bytes.Equal(got, want) {
		t.Errorf("with the empty object: %v, the same object %v", err, bytes.Equal(got, want))
	}
	requireProgRunner(t)
	bin := filepath.Join(dir, "prog")
	mustRun(t, dir, driverBin(t), "--sysroot="+runtimeRoot(t), "-o", bin, "main.o", "nothing.o", "with-lib.o", "built-in.o")
	if got, want := runOutput(t, bin), relWant(t); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

// TestRelocatableRefuses: what the link does not carry is an error that names
// it, and no object.
func TestRelocatableRefuses(t *testing.T) {
	dir := relObjects(t, false)
	part1, err := os.ReadFile(filepath.Join(dir, "part1.o"))
	if err != nil {
		t.Fatal(err)
	}
	other := bytes.Clone(part1)
	binary.LittleEndian.PutUint16(other[18:], uint16(elf.EM_X86_64))
	program := bytes.Clone(part1)
	binary.LittleEndian.PutUint16(program[16:], uint16(elf.ET_EXEC))
	for _, tt := range []struct {
		name string
		data []byte
		says string
	}{
		{"x86.o", other, "x86.o is for another machine"},
		{"exec.o", program, "exec.o is not an ET_REL object file"},
		{"text.o", []byte("int x;\n"), "text.o"},
		{"short.o", part1[:100], "short.o"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, tt.name), tt.data, 0o644); err != nil {
				t.Fatal(err)
			}
			got := runIn(t, dir, driverBin(t), "-r", "-o", "bad.o", "part2.o", tt.name)
			if got.status == 0 || !strings.Contains(got.stderr, tt.says) {
				t.Errorf("status %d, want an error with %q:\n%s", got.status, tt.says, got.stderr)
			}
			if _, err := os.Stat(filepath.Join(dir, "bad.o")); err == nil {
				t.Errorf("bad.o was written")
			}
		})
	}
	// A section group, which is how a C++ compiler shares an inline function:
	// to carry it is to choose among the groups of a name.
	t.Run("group", func(t *testing.T) {
		requireInterop(t)
		asm := ".section .text.shared,\"axG\",%progbits,shared,comdat\n.weak shared\nshared:\n\tret\n"
		if err := os.WriteFile(filepath.Join(dir, "group.s"), []byte(asm), 0o644); err != nil {
			t.Fatal(err)
		}
		mustRun(t, dir, "gcc", "-c", "group.s")
		got := runIn(t, dir, driverBin(t), "-r", "-o", "bad.o", "part2.o", "group.o")
		if got.status == 0 || !strings.Contains(got.stderr, "group.o: -r does not carry section groups (.group): COMDAT") {
			t.Errorf("status %d\n%s", got.status, got.stderr)
		}
	})
}

// TestRelocatableInterop: plan (b). GNU ld links what gaston's -r wrote into
// a program of the host's C library, gaston links what GNU ld's -r wrote, and
// an object goes through both linkers in turn. The objects are gcc's and
// gaston's. What gcc's own build prints is what all of them are held to.
func TestRelocatableInterop(t *testing.T) {
	requireInterop(t)
	want := relWant(t)
	srcs := []string{"main.c", "part1.c", "part2.c", "member.c"}
	for i, s := range srcs {
		abs, err := filepath.Abs(filepath.Join(relinkDir, s))
		if err != nil {
			t.Fatal(err)
		}
		srcs[i] = abs
	}
	ref := filepath.Join(t.TempDir(), "ref")
	mustRun(t, "", "gcc", append([]string{"-w", "-fcommon", "-o", ref}, srcs...)...)
	if got := runOutput(t, ref); got != want {
		t.Fatalf("gcc's program prints\n%stestdata/relink/want has\n%s", got, want)
	}
	for _, cc := range []string{"gaston", "gcc"} {
		t.Run(cc, func(t *testing.T) {
			dir := relObjects(t, cc == "gcc")
			ld := func(out string, inputs ...string) {
				t.Helper()
				mustRun(t, dir, "ld", append([]string{"-r", "-o", out}, inputs...)...)
			}
			relocate(t, dir, "g.o", "part1.o", "part2.o")
			ld("ld.o", "part1.o", "part2.o")
			// Through both: each linker takes what the other wrote.
			relocate(t, dir, "g1.o", "part1.o")
			ld("g-ld.o", "g1.o", "part2.o")
			relocate(t, dir, "g-ld-g.o", "g-ld.o", "lib.a")
			ld("ld1.o", "part1.o")
			relocate(t, dir, "ld-g.o", "ld1.o", "part2.o")
			ld("ld-g-ld.o", "ld-g.o", "member.o")
			for _, l := range []struct {
				name   string
				inputs []string
			}{
				{"gaston -r", []string{"main.o", "g.o", "member.o"}},
				{"ld -r", []string{"main.o", "ld.o", "member.o"}},
				{"gaston, ld, gaston", []string{"main.o", "g-ld-g.o"}},
				{"ld, gaston, ld", []string{"main.o", "ld-g-ld.o"}},
			} {
				t.Run(l.name+", linked by ld", func(t *testing.T) {
					bin := filepath.Join(t.TempDir(), "prog")
					mustRun(t, dir, "gcc", append([]string{"-no-pie", "-o", bin}, l.inputs...)...)
					if got := runOutput(t, bin); got != want {
						t.Errorf("got\n%swant\n%s", got, want)
					}
				})
				t.Run(l.name+", linked by gaston", func(t *testing.T) {
					requireProgRunner(t)
					bin := filepath.Join(t.TempDir(), "prog")
					mustRun(t, dir, driverBin(t), append([]string{"--sysroot=" + runtimeRoot(t), "-o", bin}, l.inputs...)...)
					if got := runOutput(t, bin); got != want {
						t.Errorf("got\n%swant\n%s", got, want)
					}
				})
			}
		})
	}
}

// relShape is an object as TestRelocatableAgainstLd compares two: what does
// not depend on the order of the sections or of the symbols in their tables.
type relShape struct {
	order    []string          // the names of the sections that hold something of the inputs
	sections map[string]string // name → type, flags, size, alignment, entry size
	content  map[string][]byte
	symbols  []string            // sorted; without the symbols of sections
	relocs   map[string][]string // section → its relocations, by offset
	locals   int                 // sh_info of .symtab
	firstNot int                 // the index of the first symbol that is not local
	sectSyms map[string]int      // section → symbols of type STT_SECTION for it
}

func relShapeOf(t *testing.T, path string) *relShape {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sh := &relShape{sections: map[string]string{}, content: map[string][]byte{}, relocs: map[string][]string{}, sectSyms: map[string]int{}}
	syms, err := f.Symbols()
	if err != nil && err != elf.ErrNoSymbols {
		t.Fatal(err)
	}
	// name is how a relocation or the table names a symbol: a local one by
	// where it is too, since two files may each have a static of the name.
	name := func(s elf.Symbol) string {
		switch {
		case elf.ST_TYPE(s.Info) == elf.STT_SECTION:
			return "section " + f.Sections[s.Section].Name
		case elf.ST_BIND(s.Info) == elf.STB_LOCAL:
			return s.Name + " (" + relSymbolText(f, s, true) + ")"
		}
		return s.Name
	}
	sh.firstNot = len(syms) + 1
	for i, s := range syms {
		if elf.ST_BIND(s.Info) != elf.STB_LOCAL && i+1 < sh.firstNot {
			sh.firstNot = i + 1
		}
		if elf.ST_TYPE(s.Info) == elf.STT_SECTION {
			sh.sectSyms[f.Sections[s.Section].Name]++
			continue
		}
		sh.symbols = append(sh.symbols, s.Name+": "+relSymbolText(f, s, true))
	}
	sort.Strings(sh.symbols)
	for _, s := range f.Sections {
		switch s.Type {
		case elf.SHT_NULL, elf.SHT_STRTAB:
			continue
		case elf.SHT_SYMTAB:
			sh.locals = int(s.Info)
			continue
		case elf.SHT_RELA:
			data, err := s.Data()
			if err != nil {
				t.Fatal(err)
			}
			of := f.Sections[s.Info].Name
			if s.Name != ".rela"+of || f.Sections[s.Link].Type != elf.SHT_SYMTAB || s.Flags&elf.SHF_INFO_LINK == 0 || s.Entsize != 24 || s.Addralign != 8 {
				t.Errorf("%s: %s for %s, link %d, flags %v, entries of %d, alignment %d", path, s.Name, of, s.Link, s.Flags, s.Entsize, s.Addralign)
			}
			for ; len(data) >= 24; data = data[24:] {
				info := binary.LittleEndian.Uint64(data[8:])
				target := "nothing"
				if idx := int(info >> 32); idx > 0 && idx <= len(syms) {
					target = name(syms[idx-1])
				} else if idx != 0 {
					t.Errorf("%s: %s names symbol %d of %d", path, s.Name, idx, len(syms)+1)
				}
				sh.relocs[of] = append(sh.relocs[of], fmt.Sprintf("%#06x %v %s%+d",
					binary.LittleEndian.Uint64(data), elf.R_AARCH64(uint32(info)), target, int64(binary.LittleEndian.Uint64(data[16:]))))
			}
			sort.Strings(sh.relocs[of])
			continue
		}
		if _, twice := sh.sections[s.Name]; twice {
			t.Errorf("%s: two sections %s", path, s.Name)
		}
		sh.order = append(sh.order, s.Name)
		sh.sections[s.Name] = fmt.Sprintf("%v %v size %#x align %d entsize %d", s.Type, s.Flags, s.Size, s.Addralign, s.Entsize)
		if s.Type != elf.SHT_NOBITS {
			if sh.content[s.Name], err = s.Data(); err != nil {
				t.Fatal(err)
			}
		}
	}
	return sh
}

// TestRelocatableAgainstLd: plan (c). The object that gaston's -r writes
// against the one that GNU ld's -r writes from the same inputs, which are the
// two parts of the program compiled by gcc (a section for each function,
// .eh_frame with its relocations, .comment, .note.GNU-stack) and by gaston.
//
// The same in both: every section with its type, flags, size, alignment and
// contents; every symbol with its type, binding, visibility, section, value
// and size, the hidden and the protected ones as global as they were; every
// relocation, those of .eh_frame among them, with its offset, type, symbol
// and addend, where a relocation against the symbol of a section has the
// addend moved by where the input's piece of the section is.
//
// Different, and held here to be exactly this:
//   - the order of the sections: gaston's are in the order in which the
//     inputs first have them, each followed by its relocations; GNU ld's are
//     in the order of its script (code, read-only data, .eh_frame,
//     thread-local data, data, .bss, .comment), with the relocation sections
//     next to theirs in the table and at the end of the file;
//   - the symbols of sections: gaston writes one for every section, GNU ld
//     for the sections that a relocation needs one for; so the indices in the
//     tables differ, and nothing that they say;
//   - the order of the local symbols, for the same reason;
//   - .eh_frame, of which GNU ld reads the records and writes them again: its
//     last record has not the four bytes of padding that the assembler gave
//     it. gaston carries the section as it is, relocations and all;
//   - STT_FILE symbols: GNU ld makes one, of the input's name, for an input
//     that has local symbols and no such symbol, as gaston's objects are.
//     Those of gcc's objects are in both.
func TestRelocatableAgainstLd(t *testing.T) {
	requireInterop(t)
	if _, err := exec.LookPath("ld"); err != nil {
		t.Skip("no ld")
	}
	for _, cc := range []string{"gaston", "gcc"} {
		t.Run(cc, func(t *testing.T) {
			dir := relObjects(t, cc == "gcc")
			for _, inputs := range [][]string{{"part1.o", "part2.o"}, {"main.o", "part1.o", "part2.o", "lib.a"}, {"part2.o", "part1.o"}} {
				t.Run(strings.Join(inputs, " "), func(t *testing.T) {
					relocate(t, dir, "g.o", inputs...)
					mustRun(t, dir, "ld", append([]string{"-r", "-o", "ld.o"}, inputs...)...)
					g, ld := relShapeOf(t, filepath.Join(dir, "g.o")), relShapeOf(t, filepath.Join(dir, "ld.o"))
					for _, d := range relShapeDiff(g, ld) {
						// GNU ld gives an input that has local symbols and
						// no STT_FILE symbol one of the input's name;
						// gaston's objects have none, gcc's have their own.
						if file, ok := strings.CutPrefix(d, "symbols: only ld has "); ok && cc == "gaston" &&
							strings.HasSuffix(file, ".o: FILE LOCAL DEFAULT ABS+0x0 0") {
							continue
						}
						t.Error(d)
					}
					// The tables of each are in order: the local symbols
					// first, as many as .symtab says.
					for _, sh := range []*relShape{g, ld} {
						if sh.locals != sh.firstNot {
							t.Errorf(".symtab says %d local symbols, the first that is not local is %d", sh.locals, sh.firstNot)
						}
					}
					// gaston: a symbol for every section, and one. GNU ld:
					// for no section two.
					for _, s := range g.order {
						if g.sectSyms[s] != 1 {
							t.Errorf("gaston: %d symbols for section %s", g.sectSyms[s], s)
						}
						if ld.sectSyms[s] > 1 {
							t.Errorf("ld: %d symbols for section %s", ld.sectSyms[s], s)
						}
					}
					if cc == "gcc" {
						if len(g.relocs[".eh_frame"]) == 0 || g.sections[".comment"] == "" || g.sections[".note.GNU-stack"] == "" {
							t.Errorf(".eh_frame has %d relocations; .comment %q, .note.GNU-stack %q",
								len(g.relocs[".eh_frame"]), g.sections[".comment"], g.sections[".note.GNU-stack"])
						}
						// What the test is about is in the inputs: the same
						// section from both parts, and a relocation against
						// its symbol that reaches the second part's piece.
						if !strings.Contains(strings.Join(g.relocs[".text.part2_sum"], "\n"), "section .text.helper+") &&
							!strings.Contains(strings.Join(g.relocs[".text.part1_sum"], "\n"), "section .text.helper+") {
							t.Errorf("no relocation against the symbol of .text.helper with an addend:\n%s\n%s",
								strings.Join(g.relocs[".text.part1_sum"], "\n"), strings.Join(g.relocs[".text.part2_sum"], "\n"))
						}
						// And a section of strings to merge, which both
						// parts refer into: three names each.
						strs := 0
						for _, r := range g.relocs[".rodata.names"] {
							if strings.Contains(r, "R_AARCH64_ABS64 section .rodata.str1.8+") {
								strs++
							}
						}
						if !strings.Contains(g.sections[".rodata.str1.8"], "SHF_MERGE+SHF_STRINGS") || !strings.HasSuffix(g.sections[".rodata.str1.8"], "entsize 1") || strs != 6 {
							t.Errorf(".rodata.str1.8 is %q, and %d of the names are relocated against its symbol:\n%s",
								g.sections[".rodata.str1.8"], strs, strings.Join(g.relocs[".rodata.names"], "\n"))
						}
					}
				})
			}
		})
	}
}

// relShapeDiff lists what two objects do not have alike.
func relShapeDiff(g, ld *relShape) []string {
	var diffs []string
	names := map[string]bool{}
	for n := range g.sections {
		names[n] = true
	}
	for n := range ld.sections {
		names[n] = true
	}
	var sorted []string
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		switch gs, ls := g.sections[n], ld.sections[n]; {
		case n == ".eh_frame" && bytes.Equal(ehFrameTrimmed(g.content[n]), ld.content[n]):
			// The same records, the last without its padding.
		case gs != ls:
			diffs = append(diffs, fmt.Sprintf("section %s: gaston %q, ld %q", n, gs, ls))
		case !bytes.Equal(g.content[n], ld.content[n]):
			diffs = append(diffs, fmt.Sprintf("section %s: the contents differ", n))
		}
		diffs = append(diffs, relListDiff("relocations of "+n, g.relocs[n], ld.relocs[n])...)
	}
	return append(diffs, relListDiff("symbols", g.symbols, ld.symbols)...)
}

// ehFrameTrimmed is .eh_frame as GNU ld writes it, which reads the records
// and writes them again: the last one ends where its instructions do, and not
// at a multiple of 8 as the assembler left it. gaston carries the bytes.
func ehFrameTrimmed(data []byte) []byte {
	last := -1
	for at := 0; at+4 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[at:]))
		if n == 0 || n >= 0xfffffff0 || at+4+n > len(data) {
			return data
		}
		last, at = at, at+4+n
	}
	if last < 0 || len(data)%8 != 0 || !bytes.Equal(data[len(data)-4:], make([]byte, 4)) {
		return data
	}
	out := bytes.Clone(data[:len(data)-4])
	binary.LittleEndian.PutUint32(out[last:], binary.LittleEndian.Uint32(out[last:])-4)
	return out
}

// relListDiff lists the lines that one of two sorted lists has and the other
// has not.
func relListDiff(what string, g, ld []string) []string {
	count := map[string]int{}
	for _, l := range g {
		count[l]++
	}
	for _, l := range ld {
		count[l]--
	}
	var lines []string
	for l, n := range count {
		switch {
		case n > 0:
			lines = append(lines, fmt.Sprintf("%s: only gaston has %s", what, l))
		case n < 0:
			lines = append(lines, fmt.Sprintf("%s: only ld has %s", what, l))
		}
	}
	sort.Strings(lines)
	return lines
}

// TestRelocatableSame: the same inputs give the same bytes, in one process
// and in two.
func TestRelocatableSame(t *testing.T) {
	dir := relObjects(t, false)
	inputs := []relInput{{name: filepath.Join(dir, "main.o")}, {name: filepath.Join(dir, "part1.o")},
		{name: filepath.Join(dir, "part2.o")}, {name: filepath.Join(dir, "lib.a")}}
	first, err := relocatableBytes(inputs)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		again, err := relocatableBytes(inputs)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, again) {
			t.Fatalf("link %d of the same inputs gave another object", i+2)
		}
	}
	relocate(t, dir, "all.o", "main.o", "part1.o", "part2.o", "lib.a")
	if file, err := os.ReadFile(filepath.Join(dir, "all.o")); err != nil || !bytes.Equal(first, file) {
		t.Errorf("the command: %v, the same object %v", err, bytes.Equal(first, file))
	}
}
