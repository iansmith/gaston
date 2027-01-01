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
			check := func(flags ...string) {
				t.Helper()
				mustRun(t, dir, driverBin(t), slices.Concat([]string{"-musl", "-nostdlib", "-o", "gaston"}, flags, inputs)...)
				sameLines(t, fmt.Sprintf("the debug information with %q", flags), elfDebugLines(t, filepath.Join(dir, "gaston")), want)
			}
			check("-static")
			check("-no-pie", "-Wl,-dynamic-linker,"+hostLoader)
			if strings.Contains(flags, "-O2") { // one try of it is enough
				gccDebugObjects(t, dir, append(strings.Fields(flags), "-fPIE", "-ffreestanding")...)
				mustRun(t, dir, "gcc", append([]string{"-nostdlib", "-static-pie", "-o", "ld"}, inputs...)...)
				want = elfDebugLines(t, filepath.Join(dir, "ld"))
				check("-static-pie")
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
	for _, tt := range []struct {
		flag   string
		symtab bool
	}{{"-s", false}, {"-Wl,-s", false}, {"-Wl,-S", true}, {"-Wl,--strip-debug", true}} {
		path, debug := link("less", tt.flag)
		if len(debug) != 0 {
			t.Errorf("%s: the program has the debug sections %q", tt.flag, debug)
		}
		if got := hasSection(t, path, ".symtab"); got != tt.symtab {
			t.Errorf("%s: a symbol table: %v", tt.flag, got)
		}
		samePrograms(t, full, path)
	}
	// -r makes an object that has them all, and the link of that is the same.
	mustRun(t, dir, gaston, "-r", "-o", "both.o", "one.o", "two.o")
	mustRun(t, dir, gaston, "-o", "again", "both.o")
	sameLines(t, "the debug information after -r", elfDebugLines(t, filepath.Join(dir, "again")), elfDebugLines(t, full))
}

// TestDebugSectionsUnread: an object whose debug sections the linker cannot
// read is linked without them, and the other keeps its own.
func TestDebugSectionsUnread(t *testing.T) {
	requireProgRunner(t)
	dir := t.TempDir()
	gccDebugObjects(t, dir, "-g", "-fno-pie", "-ffreestanding")
	path := filepath.Join(dir, "two.o")
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	rela := f.Section(".rela.debug_info")
	f.Close()
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		at     uint64 // in the first relocation
		value  uint32
		reason string
	}{
		{"an offset", 0, 1 << 30, "which has"},
		{"a type", 8, uint32(elf.R_AARCH64_CALL26), "unsupported relocation type R_AARCH64_CALL26"},
		{"a symbol", 12, 1 << 20, "against symbol 1048576"},
		{"an alignment", 0, 0, "the alignment 1099511627776"},
		{"a section of relocations", 0, 0, "without addends"},
	} {
		data := slices.Clone(whole)
		header := func(i int) []byte { return data[binary.LittleEndian.Uint64(data[0x28:])+uint64(i)*64:] }
		switch tt.name {
		case "an alignment":
			binary.LittleEndian.PutUint64(header(int(rela.Info))[48:], 1<<40)
		case "a section of relocations":
			binary.LittleEndian.PutUint32(header(slices.Index(f.Sections, rela))[4:], uint32(elf.SHT_REL))
		default:
			binary.LittleEndian.PutUint32(data[rela.Offset+tt.at:], tt.value)
		}
		if err := os.WriteFile(path, data, 0o666); err != nil {
			t.Fatal(err)
		}
		r := runIn(t, dir, driverBin(t), "-o", "prog", "one.o", "two.o")
		if r.status != 0 || !strings.Contains(r.stderr, "two.o: its debug information is left out: ") || !strings.Contains(r.stderr, tt.reason) {
			t.Errorf("%s: status %d\n%s", tt.name, r.status, r.stderr)
			continue
		}
		prog := filepath.Join(dir, "prog")
		runOutput(t, prog) // the status is 0
		if got := elfDebugLines(t, prog); !slices.Contains(got, "unit one.c") || slices.Contains(got, "unit two.c") {
			t.Errorf("%s: the debug information is\n%s", tt.name, strings.Join(got, "\n"))
		}
		if r := runIn(t, dir, driverBin(t), "-s", "-o", "prog", "one.o", "two.o"); r.status != 0 || r.stderr != "" {
			t.Errorf("%s, with -s: status %d\n%s", tt.name, r.status, r.stderr)
		}
	}
}

// TestDebugSectionsOther: a section that no linker takes stays out, and a value
// that does not fit does not stop the link.
func TestDebugSectionsOther(t *testing.T) {
	requireInterop(t)
	requireProgRunner(t)
	dir := t.TempDir()
	for name, src := range map[string]string{
		"a.s": ".globl main\nmain: mov w0, #0\nret\n.section .debug_info.dwo,\"e\",%progbits\n.word 1\n" +
			".section .debug_other,\"\",%progbits\n.word big\n.word 7\n.xword tls2\n" +
			".section .tdata,\"awT\",%progbits\n.word 1\ntls2: .word 2\n",
		"b.s": ".globl big\n.set big, 0x100000000000\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
		mustRun(t, dir, "gcc", "-c", name)
	}
	// The assembler here has no way to write the relocation for a
	// thread-local variable: the second one becomes it.
	obj := filepath.Join(dir, "a.o")
	data, err := os.ReadFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	binary.LittleEndian.PutUint32(data[f.Section(".rela.debug_other").Offset+24+8:], rAArch64TLSDTPRel64)
	if err := os.WriteFile(obj, data, 0o666); err != nil {
		t.Fatal(err)
	}
	r := runIn(t, dir, driverBin(t), "-o", "prog", "a.o", "b.o")
	if r.status != 0 || !strings.Contains(r.stderr, "a.o: its debug information is not complete: 'big' in .debug_other is out of range (0x100000000000)") {
		t.Errorf("status %d\n%s", r.status, r.stderr)
	}
	prog := filepath.Join(dir, "prog")
	runOutput(t, prog)
	if hasSection(t, prog, ".debug_info.dwo") {
		t.Error("the program has .debug_info.dwo")
	}
	if f, err = elf.Open(prog); err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if data, err := f.Section(".debug_other").Data(); err != nil || !slices.Equal(data, []byte{0, 0, 0, 0, 7, 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0}) {
		t.Errorf(".debug_other has % x, %v", data, err)
	}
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
	wantSaid(t, got, "$1 = 26", `$2 = {x = 3, y = 4, name = `, "$3 = 2", "$4 = 25", "one.c:17")
}
