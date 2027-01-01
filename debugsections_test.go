package main

import (
	"debug/dwarf"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The debug sections in a link (debugsections.go): what gcc says of two files
// is in the program that gaston links of them, as GNU ld has it there.

// nearestSymbol returns a function that says where an address is: a symbol,
// and how far behind it.
func nearestSymbol(addrs map[string]uint64) func(uint64) string {
	type sym struct {
		name string
		addr uint64
	}
	var syms []sym
	for name, addr := range addrs {
		syms = append(syms, sym{name, addr})
	}
	slices.SortFunc(syms, func(a, b sym) int { return strings.Compare(a.name, b.name) })
	return func(at uint64) string {
		best := sym{"nothing", 0}
		for _, s := range syms {
			if s.addr <= at && (best.name == "nothing" || s.addr > best.addr) {
				best = s
			}
		}
		return fmt.Sprintf("%s+%d", best.name, at-best.addr)
	}
}

// dwarfLines says what debug information tells of a program: its units, their
// functions and variables with the places of them, and the line of every
// address that has one. where names an address.
func dwarfLines(t *testing.T, d *dwarf.Data, where func(uint64) string) []string {
	t.Helper()
	var out []string
	say := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	r := d.Reader()
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if e == nil {
			return out
		}
		name, _ := e.Val(dwarf.AttrName).(string)
		switch e.Tag {
		case dwarf.TagCompileUnit:
			say("unit %s", filepath.Base(name))
			lines, err := d.LineReader(e)
			if err != nil || lines == nil {
				t.Fatalf("unit %s: lines: %v, %v", name, lines, err)
			}
			for {
				var l dwarf.LineEntry
				if err := lines.Next(&l); err == io.EOF {
					break
				} else if err != nil {
					t.Fatalf("unit %s: %v", name, err)
				}
				if !l.EndSequence {
					say("  %s is %s:%d", where(l.Address), filepath.Base(l.File.Name), l.Line)
				}
			}
		case dwarf.TagSubprogram:
			low, ok := e.Val(dwarf.AttrLowpc).(uint64)
			if !ok {
				continue // a declaration
			}
			high, _ := e.Val(dwarf.AttrHighpc).(int64)
			say("  function %s at %s, %d bytes", name, where(low), high)
		case dwarf.TagVariable:
			loc, _ := e.Val(dwarf.AttrLocation).([]byte)
			if len(loc) == 9 && loc[0] == 3 && name != "" { // DW_OP_addr
				say("  variable %s at %s", name, where(binary.LittleEndian.Uint64(loc[1:])))
			}
		case dwarf.TagStructType:
			say("  struct %s", name)
		}
	}
}

// elfDebugLines is dwarfLines of an ELF program, and checks the sections.
func elfDebugLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var loaded uint64
	for _, p := range f.Progs {
		loaded = max(loaded, p.Off+p.Filesz)
	}
	for _, s := range f.Sections {
		if strings.HasPrefix(s.Name, ".debug_") && (s.Addr != 0 || s.Flags&elf.SHF_ALLOC != 0 || s.Offset < loaded || s.Flags&elf.SHF_COMPRESSED != 0) {
			t.Errorf("%s: %+v; the last segment ends at %#x", filepath.Base(path), s.SectionHeader, loaded)
		}
	}
	d, err := f.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	addrs := map[string]uint64{}
	for _, s := range syms {
		if s.Name != "" && s.Section != elf.SHN_ABS && (elf.ST_TYPE(s.Info) == elf.STT_FUNC || elf.ST_TYPE(s.Info) == elf.STT_OBJECT) {
			addrs[s.Name] = s.Value
		}
	}
	return dwarfLines(t, d, nearestSymbol(addrs))
}

// gccDebugObjects are the two files of testdata/debug, compiled by gcc.
func gccDebugObjects(t *testing.T, dir string, flags ...string) {
	t.Helper()
	requireInterop(t)
	for _, name := range []string{"one", "two"} {
		src, err := filepath.Abs("testdata/debug/" + name + ".c")
		if err != nil {
			t.Fatal(err)
		}
		mustRun(t, dir, "gcc", append(slices.Clone(flags), "-c", "-o", name+".o", src)...)
	}
}

// TestDebugSectionsSameAsLd links what gcc compiled with debug information, in
// each of its versions, with gaston and with GNU ld, and compares what the two
// programs say of their functions, variables and lines.
func TestDebugSectionsSameAsLd(t *testing.T) {
	for _, flags := range []string{"-g", "-gdwarf-4", "-g -O2 -ffunction-sections", "-g3", "-g -gz"} {
		t.Run(flags, func(t *testing.T) {
			dir := t.TempDir()
			gccDebugObjects(t, dir, append(strings.Fields(flags), "-fno-pie", "-ffreestanding")...)
			start := "void _start(void) { extern int main(void); register long x0 __asm(\"x0\") = main(); " +
				"register long x8 __asm(\"x8\") = 93; __asm volatile(\"svc 0\" : : \"r\"(x0), \"r\"(x8)); }\n"
			if err := os.WriteFile(filepath.Join(dir, "start.c"), []byte(start), 0o666); err != nil {
				t.Fatal(err)
			}
			mustRun(t, dir, "gcc", "-c", "-ffreestanding", "-fno-pie", "start.c")
			inputs := []string{"start.o", "one.o", "two.o"}
			mustRun(t, dir, "gcc", append([]string{"-nostdlib", "-static", "-no-pie", "-o", "ld"}, inputs...)...)
			want := elfDebugLines(t, filepath.Join(dir, "ld"))
			if !slices.Contains(want, "unit two.c") || !slices.ContainsFunc(want, func(s string) bool { return strings.HasPrefix(s, "  function other at other+0,") }) {
				t.Fatalf("what GNU ld links has no such unit:\n%s", strings.Join(want, "\n"))
			}
			for _, kind := range []string{"", "-no-pie", "-pie"} {
				if kind == "-pie" && !strings.Contains(flags, "-O2") {
					continue // the code is not for one; one try of it is enough
				}
				args := append([]string{"-nostdlib", "-o", "gaston"}, inputs...)
				switch kind {
				case "":
					args = append([]string{"-musl", "-static"}, args...)
				case "-pie":
					gccDebugObjects(t, dir, append(strings.Fields(flags), "-fPIE", "-ffreestanding")...)
					mustRun(t, dir, "gcc", "-nostdlib", "-static-pie", "-o", "ld", "start.o", "one.o", "two.o")
					want = elfDebugLines(t, filepath.Join(dir, "ld"))
					args = append([]string{"-musl", "-static-pie"}, args...)
				default:
					args = append([]string{"-musl", kind, "-Wl,-dynamic-linker,/lib/ld-linux-aarch64.so.1"}, args...)
				}
				mustRun(t, dir, driverBin(t), args...)
				sameLines(t, "the debug information of "+kind, elfDebugLines(t, filepath.Join(dir, "gaston")), want)
			}
		})
	}
}

// TestDebugSectionsLeftOut: -s and -Wl,-S leave the sections out, and the
// program is otherwise what it is with them: each loaded byte is the same.
func TestDebugSectionsLeftOut(t *testing.T) {
	dir := t.TempDir()
	gccDebugObjects(t, dir, "-g", "-fno-pie", "-ffreestanding")
	gaston := driverBin(t)
	link := func(out string, flags ...string) (string, []string) {
		mustRun(t, dir, gaston, append(append([]string{"-o", out}, flags...), "one.o", "two.o")...)
		path := filepath.Join(dir, out)
		f, err := elf.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		var debug []string
		for _, s := range f.Sections {
			if strings.HasPrefix(s.Name, ".debug_") {
				debug = append(debug, s.Name)
			}
		}
		return path, debug
	}
	full, debug := link("full")
	if !slices.Contains(debug, ".debug_info") || !slices.Contains(debug, ".debug_line") {
		t.Fatalf("the program has the debug sections %q", debug)
	}
	requireProgRunner(t)
	runOutput(t, full) // the status is 0
	for _, flag := range []string{"-s", "-Wl,-S", "-Wl,--strip-debug", "-Wl,-s"} {
		path, debug := link("less", flag)
		if len(debug) != 0 {
			t.Errorf("%s: the program has the debug sections %q", flag, debug)
		}
		if hasSection(t, path, ".symtab") != strings.HasSuffix(flag, "S") && flag != "-Wl,--strip-debug" {
			t.Errorf("%s: a symbol table: %v", flag, hasSection(t, path, ".symtab"))
		}
		samePrograms(t, full, path)
	}
	// -r makes an object that has them all, and the link of that is the same.
	mustRun(t, dir, gaston, "-r", "-o", "both.o", "one.o", "two.o")
	mustRun(t, dir, gaston, "-o", "again", "both.o")
	sameLines(t, "the debug information after -r", elfDebugLines(t, filepath.Join(dir, "again")), elfDebugLines(t, full))
}

// gdbOrSkip is the gdb of this machine.
func gdbOrSkip(t *testing.T) string {
	t.Helper()
	requireProgRunner(t)
	gdb, err := exec.LookPath("gdb")
	if err != nil {
		t.Skip("no gdb (apt-get install gdb)")
	}
	return gdb
}

// gdbSays runs the commands in gdb on a program and returns what it prints.
func gdbSays(t *testing.T, prog string, commands ...string) string {
	t.Helper()
	args := []string{"-batch", "-nx", "-iex", "set debuginfod enabled off"}
	for _, c := range commands {
		args = append(args, "-ex", c)
	}
	r := runIn(t, filepath.Dir(prog), gdbOrSkip(t), append(args, prog)...)
	return r.stdout + r.stderr
}

// TestDebugSectionsGDB: gdb stops at a line of a program that gaston linked
// from gcc's objects, and prints a variable and the caller's.
func TestDebugSectionsGDB(t *testing.T) {
	gdbOrSkip(t)
	dir := t.TempDir()
	gccDebugObjects(t, dir, "-g", "-fno-pie", "-ffreestanding")
	mustRun(t, dir, driverBin(t), "-o", "prog", "one.o", "two.o")
	got := gdbSays(t, filepath.Join(dir, "prog"), "break two.c:10", "run", "print sum", "print *p", "print origin.y", "up", "print r")
	for _, want := range []string{"$1 = 26", `$2 = {x = 3, y = 4, name = `, "$3 = 2", "$4 = 25", "one.c:17"} {
		if !strings.Contains(got, want) {
			t.Errorf("gdb does not say %q:\n%s", want, got)
		}
	}
}
