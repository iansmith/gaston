package main

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"debug/macho"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The debug information that gaston writes (debugline.go, dwarf5.go): it
// changes nothing else, every reader takes it, and a debugger stops where a
// person expects it to.

// contentLines says what an object file has for the program, a line for each
// section, symbol and relocation, and not where in the file it is.
func contentLines(t *testing.T, data []byte) []string {
	t.Helper()
	var out []string
	say := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if f, err := macho.NewFile(bytes.NewReader(data)); err == nil {
		for _, s := range f.Sections {
			if s.Seg == machoDwarfSegment {
				continue
			}
			body := []byte(nil)
			if s.Flags&machoSecTypeMask != machoSecZerofill && s.Name != "__compact_unwind" && s.Name != "__eh_frame" {
				body, _ = s.Data() // the two have addresses in them
			}
			say("section %s %d %d %#x %x", s.Name, s.Size, s.Align, s.Flags, body)
			for _, r := range s.Relocs {
				to := ""
				if r.Extern {
					to = f.Symtab.Syms[r.Value].Name
				}
				say("relocation %s %#x %d %d %v %q", s.Name, r.Addr, r.Type, r.Len, r.Pcrel, to)
			}
		}
		for _, s := range f.Symtab.Syms {
			if s.Sect > 0 {
				in := f.Sections[s.Sect-1]
				say("symbol %s %s+%d %#x %#x", s.Name, in.Name, s.Value-in.Addr, s.Type, s.Desc)
				continue
			}
			say("symbol %s %d %#x %#x", s.Name, s.Value, s.Type, s.Desc)
		}
		return out
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	syms, _ := f.Symbols()
	for _, s := range f.Sections {
		name := strings.TrimPrefix(s.Name, ".rela")
		if strings.HasPrefix(name, ".debug_") || s.Type == elf.SHT_SYMTAB || s.Type == elf.SHT_STRTAB {
			continue
		}
		body, _ := s.Data()
		if s.Type != elf.SHT_RELA {
			say("section %s %d %d %v %x", s.Name, s.Size, s.Addralign, s.Flags, body)
			continue
		}
		relas, err := readRelas(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range relas {
			sym := syms[r.symIdx-1]
			say("relocation %s %#x %d %s %d %d", s.Name, r.offset, r.rtype, sym.Name, sym.Section, r.addend)
		}
	}
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) != elf.STT_SECTION {
			say("symbol %+v", s)
		}
	}
	return out
}

// TestDebugSameCode compiles the files of testdata with -g and without, for
// each target: what the program has of them is the same. Every entry and line
// can be read, and llvm-dwarfdump finds nothing wrong.
func TestDebugSameCode(t *testing.T) {
	sources, err := filepath.Glob("testdata/*.c")
	if err != nil || len(sources) < 100 {
		t.Fatalf("%d sources, %v", len(sources), err)
	}
	gaston := driverBin(t)
	for _, target := range [][]string{{"--target=aarch64-linux"}, {macTarget, "-nostdinc"}} {
		t.Run(fmt.Sprint(target), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			plain, debug := filepath.Join(dir, "plain.o"), filepath.Join(dir, "debug.o")
			compiled := 0
			for _, src := range sources {
				args := append(slices.Clone(target), "-w", "-c", src, "-o")
				if runIn(t, ".", gaston, append(args, plain)...).status != 0 {
					continue
				}
				compiled++
				if r := runIn(t, ".", gaston, append(args, debug, "-g")...); r.status != 0 {
					t.Errorf("%s: with -g: status %d\n%s", src, r.status, r.stderr)
					continue
				}
				a, err := os.ReadFile(plain)
				if err != nil {
					t.Fatal(err)
				}
				b, err := os.ReadFile(debug)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(a, []byte("debug_info")) {
					t.Errorf("%s: without -g: debug information", src)
				}
				sameLines(t, src, contentLines(t, b), contentLines(t, a))
				checkDebugLines(t, src, b)
			}
			if compiled < 100 {
				t.Errorf("%d files compile", compiled)
			}
		})
	}
}

// objectDWARF is the debug information of an object file of either system.
func objectDWARF(t *testing.T, data []byte) *dwarf.Data {
	t.Helper()
	var d *dwarf.Data
	if f, err := macho.NewFile(bytes.NewReader(data)); err == nil {
		if d, err = f.DWARF(); err != nil {
			t.Fatal(err)
		}
		return d
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if d, err = f.DWARF(); err != nil {
		t.Fatal(err)
	}
	return d
}

// checkDebugLines reads the debug information of an object file: one unit,
// each function with the line of its definition at its first instruction, and
// no line outside of a function.
func checkDebugLines(t *testing.T, src string, data []byte) {
	t.Helper()
	d := objectDWARF(t, data)
	r := d.Reader()
	unit, err := r.Next()
	if err != nil || unit == nil || unit.Val(dwarf.AttrName) != src {
		t.Fatalf("%s: the unit is %v, %v", src, unit, err)
	}
	lines, err := d.LineReader(unit)
	if err != nil || lines == nil {
		t.Fatalf("%s: lines: %v, %v", src, lines, err)
	}
	type place struct {
		line int64
		file string
	}
	starts := map[uint64][]place{}
	bodies := 0
	for begin := true; ; {
		var l dwarf.LineEntry
		if err := lines.Next(&l); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("%s: lines: %v", src, err)
		}
		if begin {
			starts[l.Address] = append(starts[l.Address], place{int64(l.Line), l.File.Name})
		}
		if begin = l.EndSequence; l.PrologueEnd {
			bodies++
		}
	}
	functions := 0
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if e == nil {
			break
		}
		if low, ok := e.Val(dwarf.AttrLowpc).(uint64); ok && e.Tag == dwarf.TagSubprogram {
			functions++
			file := lines.Files()[e.Val(dwarf.AttrDeclFile).(int64)].Name
			if want := (place{e.Val(dwarf.AttrDeclLine).(int64), file}); !slices.Contains(starts[low], want) {
				t.Errorf("%s: function %v is at %v, and its code begins with %v", src, e.Val(dwarf.AttrName), want, starts[low])
			}
		}
	}
	if functions != bodies {
		t.Errorf("%s: %d functions, and %d lines where one has its first statement", src, functions, bodies)
	}
}

// TestDebugVerify: LLVM's checker takes the objects, of one section of code and
// of several, with assembly in them, and after gaston -r.
func TestDebugVerify(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "many.c")
	text := `#line 7 "other/name.h"
int first(void) { return 1; }
#line 3 "many.c"
__attribute__((section("SECTION"))) int second(void) { return 2; }
__attribute__((section("SECTION"))) int third(void) { __asm__("nop\n\tnop"); return 3; }
__asm__(".globl fourth\nfourth: ret");
int fifth(void) { __asm__(".if 1\nnop\nnop\n.endif"); return first() + second(); }
`
	gaston := driverBin(t)
	for _, tt := range []struct{ name, section, target string }{{"linux", ".text.cold", "-g"}, {"macos", "__TEXT,__cold", macTarget}} {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(src, []byte(strings.ReplaceAll(text, "SECTION", tt.section)), 0o666); err != nil {
				t.Fatal(err)
			}
			obj := filepath.Join(dir, tt.name+".o")
			mustRun(t, dir, gaston, tt.target, "-g", "-c", "many.c", "-o", obj)
			objs := []string{obj}
			if tt.name == "linux" {
				mustRun(t, dir, gaston, "-r", "-o", "again.o", obj)
				objs = append(objs, filepath.Join(dir, "again.o"))
			}
			for _, obj := range objs {
				data, err := os.ReadFile(obj)
				if err != nil {
					t.Fatal(err)
				}
				checkDebugLines(t, "many.c", data)
				d := objectDWARF(t, data)
				unit, err := d.Reader().Next()
				if err != nil {
					t.Fatal(err)
				}
				if ranges, err := d.Ranges(unit); err != nil || len(ranges) != 2 && tt.name == "linux" {
					t.Errorf("%s: the ranges of the unit: %v, %v", obj, ranges, err)
				}
				if _, ok := unit.Val(dwarf.AttrRanges).(int64); !ok {
					t.Errorf("%s: the unit has no list of ranges: %v", obj, unit)
				}
			}
			for _, obj := range objs {
				llvmReads(t, obj, []string{"llvm-dwarfdump", "--verify"})
			}
		})
	}
}

// TestDebugPaths: the names of files are those of the command, and the options
// that map them make two builds in two directories the same.
func TestDebugPaths(t *testing.T) {
	gaston := driverBin(t)
	build := func(flags ...string) ([]byte, string) {
		dir := t.TempDir()
		for name, text := range map[string]string{
			"src/a.c":     "#include \"b.h\"\nconst char *file = __FILE__;\nint main(void) { return b(); }\n",
			"include/b.h": "static int b(void) { return 0; }\n",
		} {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
				t.Fatal(err)
			}
		}
		args := []string{"-g", "-c", "-I" + dir + "/include", "-o", "a.o"}
		for _, f := range flags {
			args = append(args, strings.ReplaceAll(f, "DIR", dir))
		}
		mustRun(t, dir, gaston, append(args, dir+"/src/a.c")...)
		data, err := os.ReadFile(filepath.Join(dir, "a.o"))
		if err != nil {
			t.Fatal(err)
		}
		return data, dir
	}
	said := func(data []byte) []string {
		d := objectDWARF(t, data)
		unit, err := d.Reader().Next()
		if err != nil {
			t.Fatal(err)
		}
		lines, err := d.LineReader(unit)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{unit.Val(dwarf.AttrCompDir).(string), unit.Val(dwarf.AttrName).(string)}
		for _, f := range lines.Files() {
			out = append(out, f.Name)
		}
		return out
	}
	data, dir := build()
	if got, want := said(data), []string{dir, dir + "/src/a.c", dir + "/src/a.c", dir + "/src/a.c", dir + "/include/b.h"}; !slices.Equal(got, want) {
		t.Errorf("the names are %q, want %q", got, want)
	}
	for _, tt := range []struct {
		flags []string
		file  string // __FILE__, if it does not depend on the directory
	}{
		{[]string{"-fdebug-prefix-map=DIR=/src", "-fmacro-prefix-map=DIR=/m"}, "/m/src/a.c"},
		{[]string{"-ffile-prefix-map=DIR=/src"}, "/src/src/a.c"},
		{[]string{"-ffile-prefix-map=DIR=/other", "-ffile-prefix-map=DIR=/src"}, "/src/src/a.c"},
	} {
		one, _ := build(tt.flags...)
		two, _ := build(tt.flags...)
		if !bytes.Equal(one, two) {
			t.Errorf("%q: two directories give two objects", tt.flags)
		}
		if got, want := said(one), []string{"/src", "/src/src/a.c", "/src/src/a.c", "/src/src/a.c", "/src/include/b.h"}; !slices.Equal(got, want) {
			t.Errorf("%q: the names are %q, want %q", tt.flags, got, want)
		}
		if !bytes.Contains(one, []byte("\x00"+tt.file+"\x00")) && !bytes.Contains(one, []byte(tt.file+"\x00")) {
			t.Errorf("%q: __FILE__ is not %s", tt.flags, tt.file)
		}
	}
	if r := runIn(t, dir, gaston, "-ffile-prefix-map=x", "-c", "src/a.c"); r.status == 0 || !strings.Contains(r.stderr, "invalid argument 'x' to '-ffile-prefix-map'") {
		t.Errorf("a map without '=': status %d\n%s", r.status, r.stderr)
	}
}

// TestDebugLevels: the last -g option counts.
func TestDebugLevels(t *testing.T) {
	dir := t.TempDir()
	src, err := filepath.Abs("testdata/debug/two.c")
	if err != nil {
		t.Fatal(err)
	}
	for flags, want := range map[string]bool{
		"": false, "-g": true, "-g0": false, "-g -g0": false, "-g0 -g": true, "-g3 -O2": true, "-ggdb": true, "-ggdb0": false, "-gdwarf-5": true,
		"-gz": false, "-gstrict-dwarf": false, "-g -gno-column-info": true, "-g1": true,
	} {
		mustRun(t, dir, driverBin(t), append(strings.Fields(flags), "-c", "-o", "two.o", src)...)
		if got := hasSection(t, filepath.Join(dir, "two.o"), ".debug_info"); got != want {
			t.Errorf("%q: debug information: %v", flags, got)
		}
	}
}

// stepsWanted are the lines that a debugger stops at, from a breakpoint on main
// of testdata/debug/steps.c with "next" up to the end of main.
var stepsWanted = []int{25, 27, 28, 29, 27, 28, 29, 27, 28, 29, 27, 31, 32, 35, 36, 31, 32, 33, 36, 31, 32, 35, 36, 31, 38, 39, 41, 42, 46, 47}

// TestDebugGDBSteps: gdb goes through a program line by line, stops at the
// lines it is told to, and knows a line of a header.
func TestDebugGDBSteps(t *testing.T) {
	gdbOrSkip(t)
	dir := t.TempDir()
	src, err := filepath.Abs("testdata/debug/steps.c")
	if err != nil {
		t.Fatal(err)
	}
	mustRun(t, dir, driverBin(t), "-g", "-o", "prog", src)
	prog := filepath.Join(dir, "prog")
	commands := []string{"break main", "run"}
	for range stepsWanted {
		commands = append(commands, "next")
	}
	got := gdbSays(t, prog, commands...)
	var lines []int
	for _, m := range regexp.MustCompile(`(?m)^(\d+)\t`).FindAllStringSubmatch(got, -1) {
		var n int
		fmt.Sscan(m[1], &n)
		lines = append(lines, n)
	}
	if !slices.Equal(lines, stepsWanted) {
		t.Errorf("gdb stops at\n%v, want\n%v:\n%s", lines, stepsWanted, got)
	}
	got = gdbSays(t, prog, "break steps.c:21", "break steps.h:3", "break push", "run", "backtrace", "delete 3", "continue", "info line steps.c:34")
	wantSaid(t, got, "steps.c, line 21.", "steps.h, line 3.", "steps.c, line 13.", "push () at ", "#1 ", "in main () at ", "steps.c:28",
		"nothing () at ", "but contains no code")
}

// TestMacOSRunDebugSteps: lldb does the same on a Mac, with a program linked by
// gaston and by Apple's linker.
func TestMacOSRunDebugSteps(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	gastonLinks(t, filepath.Join(dir, "gaston"), "-g", "testdata/debug/steps.c")
	gastonLinks(t, filepath.Join(dir, "steps.o"), "-g", "-c", "testdata/debug/steps.c")
	mustRun(t, dir, "cc", "-o", "apple", "steps.o")
	for _, name := range []string{"gaston", "apple"} {
		t.Run(name, func(t *testing.T) {
			commands := []string{"breakpoint set --name main", "run"}
			for range stepsWanted[1:] {
				commands = append(commands, "next")
			}
			r := lldbSays(t, filepath.Join(dir, name), commands...)
			var lines []int
			for _, m := range regexp.MustCompile(`(?m) at steps\.c:(\d+)`).FindAllStringSubmatch(r.stdout, -1) {
				var n int
				fmt.Sscan(m[1], &n)
				lines = append(lines, n)
			}
			if !slices.Equal(lines, stepsWanted) {
				t.Errorf("lldb stops at\n%v, want\n%v:\n%s", lines, stepsWanted, r.stdout)
			}
			r = lldbSays(t, filepath.Join(dir, name), "breakpoint set --file steps.c --line 21", "breakpoint set --file steps.h --line 3", "breakpoint set --name push", "run", "thread backtrace")
			wantSaid(t, r.stdout+r.stderr, "nothing at steps.c:21", "half", "steps.h:3", "push at steps.c:13", "main at steps.c:28")
		})
	}
}
